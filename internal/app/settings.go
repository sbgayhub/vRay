package app

import (
	"fmt"
	"net"
	"net/url"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/sbgayhub/vray/internal/devnet"
	"github.com/sbgayhub/vray/internal/store"
)

const lanAuthPassSecretKey = "lan-auth-pass"

// SettingsView 是设置页的模型。
//
// 每次 Load 都从存储构建，页面自己从不读文件：视图不做 IO。
type SettingsView struct {
	ActiveGroup            string                `json:"activeGroup,omitempty"`
	Language               string                `json:"language"`
	LookupKeyConfigured    bool                  `json:"ipLookupConfigured,omitempty"`
	Accent                 string                `json:"accent"`
	Theme                  string                `json:"theme"`
	Material               string                `json:"material"`
	MaterialOpacity        int                   `json:"materialOpacity"`
	SceneRoutes            map[string]string     `json:"sceneRoutes,omitempty"`
	Mode                   string                `json:"mode"`
	RoutingMode            string                `json:"routingMode"`
	MixedPort              int                   `json:"mixedPort"`
	AllowLAN               bool                  `json:"allowLan,omitempty"`
	LANAuth                bool                  `json:"lanAuth,omitempty"`
	LANUser                string                `json:"lanUser,omitempty"`
	LANPassConfigured      bool                  `json:"lanPassConfigured,omitempty"`
	LogLevel               string                `json:"logLevel"`
	ProbeURL               string                `json:"probeUrl"`
	AutoLatencyTest        bool                  `json:"autoLatencyTest"`
	LatencyIntervalMinutes int                   `json:"latencyIntervalMinutes"`
	LatencyConcurrency     int                   `json:"latencyConcurrency"`
	LatencyTimeoutMS       int                   `json:"latencyTimeoutMs"`
	CloseToTray            bool                  `json:"closeToTray"`
	OpenAtLogin            bool                  `json:"openAtLogin"`
	AutoReconnect          bool                  `json:"autoReconnect"`
	AutoUpdateChecks       bool                  `json:"autoUpdateChecks"`
	TrackProcesses         bool                  `json:"trackProcesses"`
	DevNet                 devnet.Config         `json:"devNet"`
	Tun                    store.TunSettings     `json:"tun"`
	Stealth                store.StealthConfig   `json:"stealth"`
	DNS                    store.DNSKernelConfig `json:"dns"`
}

// CheckState 表示单项环境检查的结果。
type CheckState string

// 检查结果。warn 表示应用没有它也能工作，页面只提示、不阻塞任何操作。
const (
	CheckOK   CheckState = "ok"
	CheckWarn CheckState = "warn"
	CheckFail CheckState = "fail"
)

// Check 是环境自检中的一行。
type Check struct {
	Name   string     `json:"name"`
	State  CheckState `json:"state"`
	Detail string     `json:"detail,omitempty"`
}

// settingsViewOf 把已存储设置转换为页面模型。
func settingsViewOf(s store.Settings) SettingsView {
	dn := devnet.DefaultConfig()
	if s.DevNet != nil {
		dn = *s.DevNet
	}
	opacity := s.MaterialOpacity
	if opacity <= 0 {
		opacity = store.DefaultMaterialOpacity
	}
	var scenes map[string]string
	if len(s.SceneRoutes) > 0 {
		scenes = make(map[string]string, len(s.SceneRoutes))
		for k, v := range s.SceneRoutes {
			if v != "" && v != "follow" {
				scenes[k] = v
			}
		}
	}
	intervalMins := s.LatencyIntervalMinutes
	if intervalMins <= 0 {
		intervalMins = store.DefaultLatencyIntervalMinutes
	}
	return SettingsView{
		ActiveGroup:            s.ActiveGroup,
		Language:               s.Language,
		LookupKeyConfigured:    s.LookupKeyConfigured,
		Accent:                 s.Accent,
		Theme:                  s.Theme,
		Material:               s.Material,
		MaterialOpacity:        opacity,
		SceneRoutes:            scenes,
		Mode:                   s.Mode,
		RoutingMode:            s.RoutingMode,
		MixedPort:              s.MixedPort,
		AllowLAN:               s.AllowLAN,
		LANAuth:                s.LANAuth,
		LANUser:                s.LANUser,
		LANPassConfigured:      s.LANPassRef != "",
		LogLevel:               s.LogLevel,
		ProbeURL:               s.ProbeURL,
		AutoLatencyTest:        !s.AutoLatencyOff,
		LatencyIntervalMinutes: intervalMins,
		LatencyConcurrency:     s.LatencyConcurrency,
		LatencyTimeoutMS:       s.LatencyTimeoutMS,
		CloseToTray:            s.CloseToTray,
		OpenAtLogin:            s.OpenAtLogin,
		AutoReconnect:          s.AutoReconnect,
		AutoUpdateChecks:       s.AutoUpdateChecks,
		TrackProcesses:         s.TrackProcesses,
		DevNet:                 dn,
		Tun:                    s.EffectiveTun(),
		Stealth:                s.EffectiveStealth(),
		DNS:                    s.EffectiveDNS(),
	}
}

func cloneSettingsView(v SettingsView) SettingsView {
	if v.SceneRoutes != nil {
		cloned := make(map[string]string, len(v.SceneRoutes))
		for k, val := range v.SceneRoutes {
			cloned[k] = val
		}
		v.SceneRoutes = cloned
	}
	if v.DevNet.Extras != nil {
		v.DevNet.Extras = append([]string(nil), v.DevNet.Extras...)
	}
	v.Stealth = cloneStealthConfig(v.Stealth)
	v.DNS = cloneDNSConfig(v.DNS)
	return v
}

func cloneStealthConfig(c store.StealthConfig) store.StealthConfig {
	if c.Scopes != nil {
		cloned := make(map[string]bool, len(c.Scopes))
		for k, val := range c.Scopes {
			cloned[k] = val
		}
		c.Scopes = cloned
	}
	return c
}

func cloneDNSConfig(c store.DNSKernelConfig) store.DNSKernelConfig {
	if c.SniffExcluded != nil {
		c.SniffExcluded = append([]string(nil), c.SniffExcluded...)
	}
	if c.Hosts != nil {
		c.Hosts = append([]store.StaticHost(nil), c.Hosts...)
	}
	return c
}

func isZeroTun(t store.TunSettings) bool {
	return t == (store.TunSettings{})
}

func isZeroStealth(c store.StealthConfig) bool {
	return c.UAPreset == "" && c.CustomUA == "" && !c.AlignHeaders && c.Scopes == nil &&
		c.UTLS == "" && !c.SyncUTLS && !c.TLSFragment && c.FragMode == "" &&
		c.FragLen == "" && c.FragInterval == "" && !c.ECHEnabled && c.ECHDoH == "" &&
		!c.NoStdTLSProbe && !c.UDPNoise && c.NoiseType == "" && c.NoisePacket == ""
}

func stealthEqual(a, b store.StealthConfig) bool {
	if a.UAPreset != b.UAPreset || a.CustomUA != b.CustomUA || a.AlignHeaders != b.AlignHeaders ||
		a.UTLS != b.UTLS || a.SyncUTLS != b.SyncUTLS || a.TLSFragment != b.TLSFragment ||
		a.FragMode != b.FragMode || a.FragLen != b.FragLen || a.FragInterval != b.FragInterval ||
		a.ECHEnabled != b.ECHEnabled || a.ECHDoH != b.ECHDoH || a.NoStdTLSProbe != b.NoStdTLSProbe ||
		a.UDPNoise != b.UDPNoise || a.NoiseType != b.NoiseType || a.NoisePacket != b.NoisePacket {
		return false
	}
	if len(a.Scopes) != len(b.Scopes) {
		return false
	}
	for k, val := range a.Scopes {
		if bv, ok := b.Scopes[k]; !ok || bv != val {
			return false
		}
	}
	return true
}

func isZeroDNS(c store.DNSKernelConfig) bool {
	return c.Mode == "" && c.DomainStrategy == "" && c.QueryStrategy == "" &&
		!c.EnableParallelQuery && c.DomesticDNS == "" && c.RemoteDNS == "" &&
		!c.ExpectIPs && !c.ServeStale && !c.RouteOnly &&
		c.SniffExcluded == nil && c.Hosts == nil && !c.BlockQUIC &&
		!c.MuxEnabled && c.MuxConcurrency == 0 && !c.XUDPEnabled &&
		c.XUDPConcurrency == 0 && c.XUDPProxyUDP443 == "" &&
		!c.TCPFastOpen && !c.TCPMPTCP && !c.HappyEyeballs
}

func dnsEqual(a, b store.DNSKernelConfig) bool {
	if a.Mode != b.Mode || a.DomainStrategy != b.DomainStrategy || a.QueryStrategy != b.QueryStrategy ||
		a.EnableParallelQuery != b.EnableParallelQuery || a.DomesticDNS != b.DomesticDNS ||
		a.RemoteDNS != b.RemoteDNS || a.ExpectIPs != b.ExpectIPs || a.ServeStale != b.ServeStale ||
		a.RouteOnly != b.RouteOnly || a.BlockQUIC != b.BlockQUIC ||
		a.MuxEnabled != b.MuxEnabled || a.MuxConcurrency != b.MuxConcurrency ||
		a.XUDPEnabled != b.XUDPEnabled || a.XUDPConcurrency != b.XUDPConcurrency ||
		a.XUDPProxyUDP443 != b.XUDPProxyUDP443 || a.TCPFastOpen != b.TCPFastOpen ||
		a.TCPMPTCP != b.TCPMPTCP || a.HappyEyeballs != b.HappyEyeballs {
		return false
	}
	return slices.Equal(a.SniffExcluded, b.SniffExcluded) && slices.Equal(a.Hosts, b.Hosts)
}

func validateExtendedSettings(tun store.TunSettings, st store.StealthConfig, dnsCfg store.DNSKernelConfig) string {
	if tun.MTU != 0 && (tun.MTU < 576 || tun.MTU > 65535) {
		return "TUN MTU 需在 576–65535 之间"
	}
	switch tun.RouteTable {
	case "", "default", "ipv4-only", "custom":
	default:
		return fmt.Sprintf("不支持的 TUN 路由表模式 %q", tun.RouteTable)
	}
	switch st.UAPreset {
	case "", "chrome-win", "edge-win", "firefox-win", "safari-mac", "rotate", "custom":
	default:
		return fmt.Sprintf("不支持的浏览器伪装预设 %q", st.UAPreset)
	}
	if dnsCfg.MuxConcurrency < 0 || dnsCfg.XUDPConcurrency < 0 {
		return "Mux / XUDP 并发数不能为负数"
	}
	switch dnsCfg.Mode {
	case "", "smart", "fakedns", "remote":
	default:
		return fmt.Sprintf("不支持的 DNS 模式 %q", dnsCfg.Mode)
	}
	switch dnsCfg.DomainStrategy {
	case "", "AsIs", "IPIfNonMatch", "IPOnDemand":
	default:
		return fmt.Sprintf("不支持的域名解析策略 %q", dnsCfg.DomainStrategy)
	}
	switch dnsCfg.QueryStrategy {
	case "", "UseIP", "UseIPv4", "UseIPv6", "UseSystem":
	default:
		return fmt.Sprintf("不支持的 DNS 查询策略 %q", dnsCfg.QueryStrategy)
	}
	switch dnsCfg.XUDPProxyUDP443 {
	case "", "reject", "allow", "skip":
	default:
		return fmt.Sprintf("不支持的 XUDP UDP/443 策略 %q", dnsCfg.XUDPProxyUDP443)
	}
	return ""
}

func coreSettingsChanged(prev, next store.Settings) bool {
	if prev.Mode != next.Mode ||
		prev.MixedPort != next.MixedPort ||
		prev.AllowLAN != next.AllowLAN ||
		prev.LANAuth != next.LANAuth ||
		prev.LANUser != next.LANUser ||
		prev.LANPassRef != next.LANPassRef ||
		prev.LogLevel != next.LogLevel ||
		prev.ProbeURL != next.ProbeURL {
		return true
	}
	if !reflect.DeepEqual(prev.DevNet, next.DevNet) {
		return true
	}
	if prev.EffectiveTun() != next.EffectiveTun() {
		return true
	}
	if !stealthEqual(prev.EffectiveStealth(), next.EffectiveStealth()) {
		return true
	}
	if !dnsEqual(prev.EffectiveDNS(), next.EffectiveDNS()) {
		return true
	}
	return false
}

// SaveSettings 写入可编辑设置并重新加载。
//
// 越界端口会以字段错误拒绝，而不是截断：悄悄改掉用户输入，正是代理
// 在意外位置监听的原因。
func (s *Service) SaveSettings(v SettingsView) <-chan struct{} {
	done := make(chan struct{})
	s.state.Update(func(sn *Snapshot) {
		sn.SettingsSaving = true
		sn.SettingsError = ""
	})
	go func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		defer func() {
			s.state.Update(func(sn *Snapshot) { sn.SettingsSaving = false })
			close(done)
		}()
		fail := func(code, message string, cause error) {
			s.setProblem(code, message, cause)
			s.state.Update(func(sn *Snapshot) { sn.SettingsError = message })
		}

		d, err := s.store.Load()
		if err != nil {
			fail("STORE_ERROR", "读取配置失败", err)
			return
		}
		if v.MixedPort <= 0 || v.MixedPort > 65535 {
			fail("SETTINGS_INVALID", "本地端口需在 1–65535 之间", nil)
			return
		}
		switch v.Mode {
		case "system-proxy", "local-proxy", "tun":
		default:
			fail("SETTINGS_INVALID", fmt.Sprintf("不支持的模式 %q", v.Mode), nil)
			return
		}
		switch v.LogLevel {
		case "debug", "info", "warning", "error", "none":
		default:
			fail("SETTINGS_INVALID", fmt.Sprintf("不支持的日志级别 %q", v.LogLevel), nil)
			return
		}
		if v.ProbeURL != "" && !looksLikeURL(v.ProbeURL) {
			fail("SETTINGS_INVALID", "探测地址必须是 http(s) 链接", nil)
			return
		}
		if v.LatencyConcurrency < LatencyConcurrencyMin || v.LatencyConcurrency > LatencyConcurrencyMax {
			fail("SETTINGS_INVALID", "并行数量需在 1–64 之间", nil)
			return
		}
		if v.LatencyTimeoutMS < LatencyTimeoutMSMin || v.LatencyTimeoutMS > LatencyTimeoutMSMax {
			fail("SETTINGS_INVALID", "单节点超时需在 1–60000 毫秒之间", nil)
			return
		}
		if v.LatencyIntervalMinutes == 0 {
			v.LatencyIntervalMinutes = d.Settings.LatencyIntervalMinutes
			if v.LatencyIntervalMinutes <= 0 {
				v.LatencyIntervalMinutes = store.DefaultLatencyIntervalMinutes
			}
		} else if v.LatencyIntervalMinutes < LatencyIntervalMinutesMin || v.LatencyIntervalMinutes > LatencyIntervalMinutesMax {
			fail("SETTINGS_INVALID", "自动测速间隔需在 1–1440 分钟之间", nil)
			return
		}
		if v.Theme == "" {
			v.Theme = d.Settings.Theme
			if v.Theme == "" {
				v.Theme = "system"
			}
		}
		if v.Material == "" {
			v.Material = d.Settings.Material
			if v.Material == "" {
				v.Material = "none"
			}
		}
		if v.Accent == "" {
			v.Accent = d.Settings.Accent
		}
		if v.MaterialOpacity == 0 {
			v.MaterialOpacity = d.Settings.MaterialOpacity
			if v.MaterialOpacity <= 0 {
				v.MaterialOpacity = store.DefaultMaterialOpacity
			}
		} else if v.MaterialOpacity < store.MinMaterialOpacity || v.MaterialOpacity > store.MaxMaterialOpacity {
			fail("SETTINGS_INVALID", "材质通透度需在 15–88% 之间", nil)
			return
		}
		switch v.Theme {
		case "system", "light", "dark":
		default:
			fail("SETTINGS_INVALID", "不支持的主题", nil)
			return
		}
		switch v.Material {
		case "none", "mica", "micaAlt", "acrylic", "liquidGlass":
		default:
			fail("SETTINGS_INVALID", "不支持的窗口材质", nil)
			return
		}
		if msg := validateExtendedSettings(v.Tun, v.Stealth, v.DNS); msg != "" {
			fail("SETTINGS_INVALID", msg, nil)
			return
		}

		next := d.Settings
		next.Accent = v.Accent
		next.Theme = v.Theme
		next.Material = v.Material
		next.MaterialOpacity = v.MaterialOpacity
		next.Mode = v.Mode
		next.MixedPort = v.MixedPort
		next.AllowLAN = v.AllowLAN
		next.LANAuth = v.LANAuth
		next.LANUser = strings.TrimSpace(v.LANUser)
		next.LogLevel = v.LogLevel
		next.ProbeURL = v.ProbeURL
		next.AutoLatencyOff = !v.AutoLatencyTest
		next.LatencyIntervalMinutes = v.LatencyIntervalMinutes
		next.LatencyConcurrency = v.LatencyConcurrency
		next.LatencyTimeoutMS = v.LatencyTimeoutMS
		next.CloseToTray = v.CloseToTray
		next.OpenAtLogin = v.OpenAtLogin
		next.AutoReconnect = v.AutoReconnect
		next.AutoUpdateChecks = v.AutoUpdateChecks
		next.TrackProcesses = v.TrackProcesses
		hasDevNetFields := v.DevNet.Enabled || v.DevNet.Loopback || v.DevNet.LAN || v.DevNet.DevTLD ||
			v.DevNet.Containers || v.DevNet.Mesh || v.DevNet.EasyTier || v.DevNet.ZeroTier ||
			v.DevNet.VPN || len(v.DevNet.Extras) > 0
		if hasDevNetFields || d.Settings.DevNet != nil {
			dn := v.DevNet
			dn.Rebind = dn.Loopback
			dn.Extras = append([]string(nil), v.DevNet.Extras...)
			next.DevNet = &dn
		}
		if !isZeroTun(v.Tun) {
			tun := v.Tun
			if tun.MTU == 0 {
				if d.Settings.Tun != nil && d.Settings.Tun.MTU > 0 {
					tun.MTU = d.Settings.Tun.MTU
				} else {
					tun.MTU = store.DefaultTunSettings().MTU
				}
			}
			if d.Settings.Tun != nil || tun != store.DefaultTunSettings() {
				next.Tun = &tun
			}
		}
		if !isZeroStealth(v.Stealth) {
			st := cloneStealthConfig(v.Stealth)
			if d.Settings.Stealth != nil || !stealthEqual(st, store.DefaultStealthConfig()) {
				next.Stealth = &st
			}
		}
		if !isZeroDNS(v.DNS) {
			dnsCfg := cloneDNSConfig(v.DNS)
			if d.Settings.DNS != nil || !dnsEqual(dnsCfg, store.DefaultDNSKernelConfig()) {
				next.DNS = &dnsCfg
			}
		}
		changedLogin := next.OpenAtLogin != d.Settings.OpenAtLogin && s.loginSetter != nil
		if changedLogin {
			if err := s.loginSetter(next.OpenAtLogin); err != nil {
				fail("SETTINGS_ERROR", "无法更改开机启动设置", err)
				return
			}
		}

		if err := s.store.SetSettings(next); err != nil {
			if changedLogin {
				if restoreErr := s.loginSetter(d.Settings.OpenAtLogin); restoreErr != nil {
					fail("SETTINGS_ERROR", "保存失败，开机启动设置还原失败", restoreErr)
					return
				}
			}
			fail("STORE_ERROR", "保存设置失败", err)
			return
		}
		wasConnected := s.state.Snapshot().Phase == PhaseConnected
		active := s.state.Snapshot().Active
		if err := s.Load(); err != nil {
			fail("STORE_ERROR", "读取配置失败", err)
			return
		}
		if wasConnected && coreSettingsChanged(d.Settings, next) {
			if err := s.disconnectLocked(); err != nil {
				fail("CORE_STOP_FAILED", "重启内核失败", err)
				return
			}
			s.state.SetPhase(PhaseConnecting, nil)
			if err := s.connectLocked(active); err != nil {
				s.state.Update(func(sn *Snapshot) { sn.SettingsError = "设置已保存，但内核重连失败" })
			}
		}
	}()
	return done
}

// SaveLANPassword 将局域网代理认证密码写入凭据保管器，并仅在存储设置中记录引用键名；
// 明文密码绝不写入 db.json 或 Snapshot。传入空字符串时删除已保存的密码。
func (s *Service) SaveLANPassword(pass string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if pass == "" {
		if err := s.secrets.Delete(lanAuthPassSecretKey); err != nil {
			return fmt.Errorf("清除局域网认证密码失败：%w", err)
		}
	} else {
		if err := s.secrets.Set(lanAuthPassSecretKey, []byte(pass)); err != nil {
			return fmt.Errorf("保存局域网认证密码失败：%w", err)
		}
	}

	d, err := s.store.Load()
	if err != nil {
		return fmt.Errorf("读取配置失败：%w", err)
	}
	if pass == "" {
		d.Settings.LANPassRef = ""
	} else {
		d.Settings.LANPassRef = lanAuthPassSecretKey
	}
	if err := s.store.SetSettings(d.Settings); err != nil {
		return fmt.Errorf("保存局域网认证设置失败：%w", err)
	}
	s.state.Update(func(sn *Snapshot) {
		sn.Settings.LANPassConfigured = d.Settings.LANPassRef != ""
	})
	if snap := s.state.Snapshot(); snap.Phase == PhaseConnected && d.Settings.AllowLAN && d.Settings.LANAuth {
		if err := s.reconnectLocked(); err != nil {
			return fmt.Errorf("局域网认证密码已保存，但重启内核失败：%w", err)
		}
	}
	return nil
}

// looksLikeURL 只接受探测可用的两种协议。
func looksLikeURL(s string) bool {
	u, err := url.ParseRequestURI(s)
	if err != nil || u.Hostname() == "" {
		return false
	}
	return u.Scheme == "http" || u.Scheme == "https"
}

// SelfCheck 检查应用当前所处的环境。
//
// 每一行都说明检查对象以及是否正常。只检查真正影响行为的事项：
// geo 数据缺失会让 geo 规则不可用，端口被占用会导致连接失败，
// 平台不支持会改变可用模式。
func (s *Service) SelfCheck() []Check {
	var out []Check

	out = append(out, Check{
		Name:  "运行平台",
		State: CheckOK,
		Detail: fmt.Sprintf("%s/%s · Go %s",
			runtime.GOOS, runtime.GOARCH, runtime.Version()),
	})

	// geo 数据：缺失时规则回退为字面范围。
	if s.paths.HasGeoData() {
		out = append(out, Check{
			Name: "规则数据（geoip/geosite）", State: CheckOK,
			Detail: "已就绪，可使用 geoip:/geosite: 规则",
		})
	} else {
		out = append(out, Check{
			Name:   "规则数据（geoip/geosite）",
			State:  CheckWarn,
			Detail: "未下载：geoip:/geosite: 规则暂不可用，私网仍按内置网段直连",
		})
	}

	// 混合入站需要的端口。
	set, err := s.store.Load()
	if err != nil {
		out = append(out, Check{Name: "配置文件", State: CheckFail, Detail: err.Error()})
	} else {
		out = append(out, Check{Name: "配置文件", State: CheckOK, Detail: "可读写"})
		port := set.Settings.MixedPort
		snap := s.state.Snapshot()
		ownListening := snap.Phase == PhaseConnected && snap.Mode != "tun" && snap.Settings.MixedPort == port
		if ownListening {
			out = append(out, Check{
				Name:   fmt.Sprintf("本地端口 %d", port),
				State:  CheckOK,
				Detail: "正在由 vRay 监听",
			})
		} else if portInUse(port) {
			out = append(out, Check{
				Name:   fmt.Sprintf("本地端口 %d", port),
				State:  CheckWarn,
				Detail: "已被占用：连接时可能失败，可在上面换一个",
			})
		} else {
			out = append(out, Check{
				Name:   fmt.Sprintf("本地端口 %d", port),
				State:  CheckOK,
				Detail: "空闲",
			})
		}
	}

	// TUN 需要普通用户没有的权限；在用户选择该模式前说明，
	// 好过连接时才失败。
	out = append(out, tunCheck())

	if runtime.GOOS != "windows" {
		out = append(out, Check{
			Name: "系统代理", State: CheckWarn,
			Detail: "当前平台暂未自动写入系统代理，请手动指向本地端口",
		})
	} else {
		out = append(out, Check{Name: "系统代理", State: CheckOK, Detail: "可用"})
	}

	out = append(out, Check{Name: "数据目录", State: CheckOK, Detail: s.paths.Root})
	return out
}

// RunSelfCheck 把磁盘与套接字检查移出 UI 线程。
func (s *Service) RunSelfCheck() {
	s.state.Update(func(sn *Snapshot) { sn.Checking = true })
	go func() {
		checks := s.SelfCheck()
		s.state.Update(func(sn *Snapshot) {
			sn.Checks = checks
			sn.Checking = false
		})
	}()
}

// SetTrackProcesses 动态切换实时连接的应用/进程追踪开关并持久化保存，不重启当前隧道。
func (s *Service) SetTrackProcesses(enabled bool) <-chan struct{} {
	return s.runAsync(func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		d, err := s.store.Load()
		if err != nil {
			s.setProblem("STORE_ERROR", "读取配置失败", err)
			return
		}
		d.Settings.TrackProcesses = enabled
		if err := s.store.SetSettings(d.Settings); err != nil {
			s.setProblem("STORE_ERROR", "保存设置失败", err)
			return
		}
		s.configureProcessTracking(enabled)
		s.state.Update(func(sn *Snapshot) {
			sn.Settings.TrackProcesses = enabled
		})
	})
}

// portInUse 报告端口是否已被监听。
//
// 它尝试绑定而不是拨号：在防火墙下，拨号到关闭端口与无人监听表现相同，
// 而绑定失败才回答真正的问题——入站能否使用这个端口？
func portInUse(port int) bool {
	if port <= 0 || port > 65535 {
		return false
	}
	l, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return true
	}
	l.Close()
	return false
}
