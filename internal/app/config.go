package app

import (
	"fmt"
	"net"
	"os"
	"slices"
	"strings"

	"github.com/sbgayhub/vray/internal/app/policy"
	"github.com/sbgayhub/vray/internal/app/prefs"
	"github.com/sbgayhub/vray/internal/app/profiles"
	"github.com/sbgayhub/vray/internal/app/telemetry"
	"github.com/sbgayhub/vray/internal/core/configgen"
	"github.com/sbgayhub/vray/internal/devnet"
	"github.com/sbgayhub/vray/internal/stealth"
	"github.com/sbgayhub/vray/internal/store"
)

// prepareConfig 设置 Xray 读取数据文件所需的环境。
//
// Xray 通过 `xray.location.asset` 环境变量查找 geoip.dat 与 geosite.dat，
// 因此必须在实例启动前指向数据目录。文件缺失时 geo 规则
// 只是加载失败，所以配置生成器只在文件存在时才输出这些规则。
func (s *Service) prepareConfig(cfg []byte) []byte {
	_ = os.Setenv(assetLocationEnv, s.paths.Root)
	return cfg
}

// assetLocationEnv 是 Xray 用于指定数据文件目录的环境变量。
const assetLocationEnv = "xray.location.asset"

// buildInputWithRules 组装当前节点、设置与路由规则。
//
// 规则只在这里进入生成器，因此屏幕上的规则就是配置里的规则，反之亦然。
func (s *Service) buildInputWithRules(
	active store.Profile,
	secret string,
	set store.Settings,
	rules []store.Rule,
) configgen.Input {
	return s.buildInputWithRulesWithPortAlloc(active, secret, set, rules, true)
}

// buildInputWithRulesWithPortAlloc 组装生成输入；allocatePorts 为 false 时不调用
// apiPortLocked 分配端口或产生套接字副作用（用于纯只读配置预览）。
func (s *Service) buildInputWithRulesWithPortAlloc(
	active store.Profile,
	secret string,
	set store.Settings,
	rules []store.Rule,
	allocatePorts bool,
) configgen.Input {
	compiledRules := policy.ConfigRules(rules)
	if sceneRules := policy.CompileSceneRules(set.SceneRoutes); len(sceneRules) > 0 {
		compiledRules = append(compiledRules, sceneRules...)
	}
	in := configgen.Input{
		Active: profiles.Outbound(active, secret),
		Mode:   configgen.Mode(set.Mode),
		Rules:  compiledRules,
		Settings: configgen.Settings{
			Mode:                 configgen.Mode(set.Mode),
			TunName:              defaultTunName(),
			TunGateway:           []string{"172.19.0.1/30", "fc00::1/126"},
			TunOutboundInterface: "auto",
			RoutingMode:          set.RoutingMode,
			MixedPort:            set.MixedPort,
			AllowLAN:             set.AllowLAN,
			LANAuth:              set.LANAuth,
			LANUser:              set.LANUser,
			LogLevel:             set.LogLevel,
			ProbeURL:             set.ProbeURL,
			// 只有 geo 数据文件存在时才生成 geo 规则；否则构建会报告
			// 警告并使用字面范围。
			GeoReady: s.paths.HasGeoData(),
		},
	}
	if set.LANPassRef != "" && s.secrets != nil {
		if raw, err := s.secrets.Get(set.LANPassRef); err == nil {
			in.Settings.LANPass = string(raw)
		}
	}
	in.Settings.DNSServers = defaultDNS()
	if set.Tun != nil {
		tun := set.EffectiveTun()
		in.Settings.TunMTU = tun.MTU
		in.Settings.TunOutboundInterface = tun.OutInterface
		in.Settings.TunAutoDNSToGateway = tun.AutoDNS
		switch tun.RouteTable {
		case "ipv4-only":
			in.Settings.TunRoutingTable = []string{"0.0.0.0/0"}
		case "custom":
			in.Settings.TunRoutingTable = []string{"off"}
		default:
			in.Settings.TunRoutingTable = nil
		}
		if tun.WFPBlockLeak {
			in.Settings.TunWFPBlockLeak = []string{"allexceptlan"}
		}
	}
	if set.Stealth != nil {
		applyStealthToConfiggen(set.EffectiveStealth(), &in.Settings)
	}
	if set.DNS != nil {
		dnsCfg := set.EffectiveDNS()
		in.Settings.DomainStrategy = dnsCfg.DomainStrategy
		in.Settings.DNSQueryStrategy = dnsCfg.QueryStrategy
		in.Settings.DNSEnableParallelQuery = dnsCfg.EnableParallelQuery
		in.Settings.DNSServeStale = dnsCfg.ServeStale
		in.Settings.DNSExpectCNIPs = dnsCfg.ExpectIPs
		in.Settings.FakeDNS = dnsCfg.Mode == "fakedns"
		if dnsCfg.Mode != "remote" {
			in.Settings.DomesticDNS = strings.TrimSpace(dnsCfg.DomesticDNS)
		}
		if remote := strings.TrimSpace(dnsCfg.RemoteDNS); remote != "" {
			var servers []string
			for _, part := range strings.Split(remote, ",") {
				if p := strings.TrimSpace(part); p != "" {
					servers = append(servers, p)
				}
			}
			if len(servers) > 0 {
				in.Settings.DNSServers = servers
			}
		}
		if len(dnsCfg.Hosts) > 0 {
			hosts := make(map[string]string, len(dnsCfg.Hosts))
			for _, h := range dnsCfg.Hosts {
				dom := strings.TrimSpace(h.Domain)
				ip := strings.TrimSpace(h.IP)
				if dom != "" && ip != "" {
					hosts[dom] = ip
				}
			}
			if len(hosts) > 0 {
				in.Settings.DNSHosts = hosts
			}
		}
		in.Settings.SniffRouteOnly = dnsCfg.RouteOnly
		if len(dnsCfg.SniffExcluded) > 0 {
			in.Settings.SniffExcluded = append([]string(nil), dnsCfg.SniffExcluded...)
		}
		in.Settings.BlockQUIC = dnsCfg.BlockQUIC
		if dnsCfg.MuxEnabled || dnsCfg.XUDPEnabled {
			mux := &configgen.Mux{Enabled: true}
			if dnsCfg.MuxEnabled {
				mux.Concurrency = dnsCfg.MuxConcurrency
			}
			if dnsCfg.XUDPEnabled {
				mux.XUDP = dnsCfg.XUDPConcurrency
				mux.UDP443 = dnsCfg.XUDPProxyUDP443
			}
			in.Settings.DefaultMux = mux
		}
		in.Settings.TCPFastOpen = dnsCfg.TCPFastOpen
		in.Settings.TCPMPTCP = dnsCfg.TCPMPTCP
		in.Settings.HappyEyeballs = dnsCfg.HappyEyeballs
	}
	// 同进程引擎支持直接从内存读取流量统计时，不再默认开启无鉴权的本地 API 监听与未使用的本地 DNS 端口。
	if s.apiPort > 0 {
		in.Settings.APIPort = s.apiPort
	} else if allocatePorts {
		if _, inProc := s.engine.(telemetry.StatsSource); !inProc {
			in.Settings.APIPort = s.apiPortLocked()
		}
	}
	if s.dnsPort > 0 {
		in.Settings.DNSPort = s.dnsPort
	}
	if set.DevNet != nil && set.DevNet.Enabled {
		customNICs := devnet.CustomInterfacesFromExtras(set.DevNet.Extras)
		plan := devnet.Compile(*set.DevNet, devnet.ProbeLocal(customNICs...))
		if len(plan.XrayDomains) > 0 || len(plan.XrayIPs) > 0 {
			splits := make([]configgen.DevNetSplitDNS, 0, len(plan.SplitDNS))
			for _, sp := range plan.SplitDNS {
				splits = append(splits, configgen.DevNetSplitDNS{Server: sp.Server, Domains: sp.Domains})
			}
			in.DevNet = &configgen.DevNetOverlay{
				Domains:  plan.XrayDomains,
				IPs:      plan.XrayIPs,
				LocalDNS: plan.LocalDNSDomain,
				SplitDNS: splits,
			}
		}
	}
	return in
}

func defaultTunName() string { return "utun7" }

// dnsPortLocked 为本地 DNS 入站返回一个空闲端口。
func (s *Service) dnsPortLocked() int {
	if s.dnsPort != 0 {
		return s.dnsPort
	}
	if p, err := freePortNumber(); err == nil {
		s.dnsPort = p
	}
	return s.dnsPort
}

// defaultDNS 是用户选择之前使用的上游列表。
func defaultDNS() []string {
	return []string{"https://1.1.1.1/dns-query", "https://8.8.8.8/dns-query"}
}

// SetAPIPort 固定 API 入站端口。应用启动时设置空闲端口；测试可设置自己的端口。
func (s *Service) SetAPIPort(port int) {
	s.mu.Lock()
	s.apiPort = port
	s.mu.Unlock()
}

// apiPortLocked 返回 API 端口，首次调用时选一个空闲端口。
func (s *Service) apiPortLocked() int {
	if s.apiPort != 0 {
		return s.apiPort
	}
	if p, err := freePortNumber(); err == nil {
		s.apiPort = p
	}
	return s.apiPort
}

// freePortNumber 向操作系统申请一个未使用的 TCP 端口。
func freePortNumber() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

// effectiveStealthConfig 返回当前生效的抗审查伪装配置。
func (s *Service) effectiveStealthConfig() store.StealthConfig {
	if s.store != nil {
		if d, err := s.store.Load(); err == nil {
			return d.Settings.EffectiveStealth()
		}
	}
	return store.DefaultStealthConfig()
}

// PreviewXrayConfig 基于当前活动节点、设置、规则与策略组实时生成 Xray JSON 配置预览。
// section 支持 all / dns / inbounds / outbounds / routing / observatory；
// 当 redact 为 true 时先对完整配置执行脱敏，再提取分段（fail-closed）。
func (s *Service) PreviewXrayConfig(section string, redact bool) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, err := s.store.Load()
	if err != nil {
		return "", fmt.Errorf("读取配置失败：%w", err)
	}
	if len(d.Profiles) == 0 {
		return "", fmt.Errorf("暂无可用节点，无法生成配置预览")
	}

	findProfile := func(id string) *store.Profile {
		if id == "" {
			return nil
		}
		for i := range d.Profiles {
			if d.Profiles[i].ID == id {
				return &d.Profiles[i]
			}
		}
		return nil
	}

	prof := findProfile(s.state.Snapshot().Active)
	if prof == nil {
		prof = findProfile(d.Settings.ActiveProfile)
	}
	if prof == nil {
		prof = &d.Profiles[0]
	}

	secret, err := s.secretOfForOutbound(*prof)
	if err != nil {
		return "", fmt.Errorf("无法读取节点凭据：%w", err)
	}

	in := s.buildInputWithRulesWithPortAlloc(*prof, secret, d.Settings, d.Rules, false)
	needsPolicyEngine := d.Settings.ActiveGroup != ""
	if !needsPolicyEngine {
		for _, r := range in.Rules {
			if strings.HasPrefix(r.Outbound, configgen.PolicyTargetPrefix) || strings.HasPrefix(r.Outbound, configgen.NodeTargetPrefix) {
				needsPolicyEngine = true
				break
			}
		}
	}
	if needsPolicyEngine && d.Settings.RoutingMode != "direct" {
		if err := s.populatePolicyInputForPreview(&in, d); err != nil {
			return "", fmt.Errorf("准备策略组配置失败：%w", err)
		}
	}

	// 预览构建不发起网络请求获取服务器证书指纹；对未钉扎证书的 AllowInsecure 节点
	// 仅在预览用内存副本上临时关闭该标记，不修改持久化存储。
	if in.Active.AllowInsecure && in.Active.PinnedPeerCertSHA256 == "" {
		in.Active.AllowInsecure = false
	}
	for i := range in.PolicyNodes {
		if in.PolicyNodes[i].Outbound.AllowInsecure && in.PolicyNodes[i].Outbound.PinnedPeerCertSHA256 == "" {
			in.PolicyNodes[i].Outbound.AllowInsecure = false
		}
	}

	raw, diags, err := configgen.Build(in)
	if err != nil {
		if len(diags) > 0 {
			return "", fmt.Errorf("生成配置失败：%s", diags[0].Message)
		}
		return "", fmt.Errorf("生成配置失败：%w", err)
	}

	payload := raw
	if redact {
		payload, err = configgen.RedactJSON(raw)
		if err != nil {
			return "", fmt.Errorf("脱敏配置失败：%w", err)
		}
	}
	out, err := configgen.ExtractSectionJSON(payload, section)
	if err != nil {
		return "", fmt.Errorf("提取配置分段失败：%w", err)
	}
	return string(out), nil
}

// populatePolicyInputForPreview 在不发起网络请求的情况下为配置预览组装策略组与节点列表。
func (s *Service) populatePolicyInputForPreview(in *configgen.Input, d store.Data) error {
	groups := make(map[string]store.PolicyGroup, len(d.Groups))
	for _, g := range d.Groups {
		if strings.TrimSpace(g.ExitCountry) != "" {
			g.Members = policy.FilterByExitCountry(g, d)
			if g.Selected != "" && !slices.Contains(g.Members, g.Selected) {
				g.Selected = ""
				if len(g.Members) > 0 {
					g.Selected = g.Members[0]
				}
			}
			if g.Pinned != "" && !slices.Contains(g.Members, g.Pinned) {
				g.Pinned = ""
			}
		}
		groups[g.ID] = g
		in.PolicyGroups = append(in.PolicyGroups, configgen.PolicyGroup{
			ID:       g.ID,
			Name:     g.Name,
			Type:     g.Type,
			Members:  g.Members,
			Selected: g.Selected,
			Pinned:   g.Pinned,
		})
	}
	nodes := make(map[string]store.Profile, len(d.Profiles))
	for _, p := range d.Profiles {
		nodes[p.ID] = p
	}
	needed := make(map[string]bool)
	visiting := make(map[string]bool)
	probeConfigured := false
	var collect func(string) error
	collect = func(id string) error {
		if id == "DIRECT" || id == "REJECT" || id == "REJECT-DROP" {
			return nil
		}
		if _, ok := nodes[id]; ok {
			needed[id] = true
			return nil
		}
		g, ok := groups[id]
		if !ok {
			return fmt.Errorf("策略组或成员已不存在")
		}
		if strings.TrimSpace(g.ExitCountry) != "" && len(g.Members) == 0 {
			return fmt.Errorf("未找到出口国家为 %q 的节点", g.ExitCountry)
		}
		if visiting[id] || len(visiting) > 64 {
			return fmt.Errorf("策略组存在循环引用")
		}
		visiting[id] = true
		defer delete(visiting, id)
		if g.Type == "select" || g.Type == "fixed" {
			member := g.Selected
			if member == "" && len(g.Members) > 0 {
				member = g.Members[0]
			}
			return collect(member)
		}
		if !probeConfigured {
			probeConfigured = true
			if prefs.IsHTTPURL(g.URL) {
				in.Settings.ProbeURL = g.URL
			}
			if in.Settings.ProbeURL == "" {
				in.Settings.ProbeURL = "https://www.gstatic.com/generate_204"
			}
			in.Settings.ProbeInterval = fmt.Sprintf("%ds", max(30, min(86400, g.Interval)))
		}
		for _, member := range g.Members {
			if err := collect(member); err != nil {
				return err
			}
		}
		return nil
	}

	if d.Settings.ActiveGroup != "" {
		if err := collect(d.Settings.ActiveGroup); err != nil {
			return err
		}
	}
	for i := range in.Rules {
		ob := in.Rules[i].Outbound
		switch {
		case strings.HasPrefix(ob, configgen.PolicyTargetPrefix):
			gid := strings.TrimPrefix(ob, configgen.PolicyTargetPrefix)
			if _, exists := groups[gid]; !exists {
				in.Rules[i].Outbound = configgen.TagProxy
				continue
			}
			if err := collect(gid); err != nil {
				return err
			}
		case strings.HasPrefix(ob, configgen.NodeTargetPrefix):
			nid := strings.TrimPrefix(ob, configgen.NodeTargetPrefix)
			if _, exists := nodes[nid]; !exists {
				in.Rules[i].Outbound = configgen.TagProxy
				continue
			}
			if err := collect(nid); err != nil {
				return err
			}
		}
	}

	prepared := make([]configgen.PolicyNode, 0, len(needed))
	for _, profile := range d.Profiles {
		if !needed[profile.ID] {
			continue
		}
		secret, err := s.secretOfForOutbound(profile)
		if err != nil {
			continue
		}
		prepared = append(prepared, configgen.PolicyNode{
			ID:       profile.ID,
			Outbound: profiles.Outbound(profile, secret),
		})
	}
	slices.SortFunc(prepared, func(a, b configgen.PolicyNode) int { return strings.Compare(a.ID, b.ID) })
	in.PolicyNodes = prepared
	in.ActivePolicy = d.Settings.ActiveGroup
	if d.Settings.ActiveGroup != "" && len(prepared) > 0 {
		in.Active = prepared[0].Outbound
	}
	return nil
}

// HeaderSnapshot 返回当前抗审查伪装配置生成的 HTTP/2 请求头与 TLS 伪装快照文本。
func (s *Service) HeaderSnapshot() string {
	return stealth.HeaderSnapshot(s.effectiveStealthConfig(), "")
}

// AuditStealthRisk 对当前抗审查伪装配置执行网关风控自检，返回是否安全及风险项说明。
func (s *Service) AuditStealthRisk() (bool, []string) {
	return stealth.AuditGatewayRisk(s.effectiveStealthConfig())
}
