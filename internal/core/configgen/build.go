package configgen

import (
	"encoding/json"
	"fmt"
	"net"
	"strconv"
	"strings"
)

// buildOutbounds 依次输出当前节点（作为代理）、其余节点，以及固定的
// direct、block 与 dns 出站。
func buildOutbounds(in Input) []outbound {
	outs := []outbound{buildProxy(TagProxy, in.Active, in.Settings)}
	for i, o := range in.Others {
		outs = append(outs, buildProxy(fmt.Sprintf("node:%d", i), o, in.Settings))
	}
	outs = append(outs,
		outbound{
			Tag:      TagDirect,
			Protocol: "freedom",
			Settings: mustJSON(map[string]any{"domainStrategy": "UseIPv4v6"}),
		},
		outbound{
			Tag:      TagBlock,
			Protocol: "blackhole",
			Settings: mustJSON(map[string]any{}),
		},
	)
	if len(in.Settings.DNSServers) > 0 || in.Settings.DomesticDNS != "" {
		outs = append(outs, outbound{
			Tag:      TagDNS,
			Protocol: "dns",
			Settings: mustJSON(map[string]any{}),
		})
	}
	return outs
}

// xrayProtocol 把 vRay 的协议名映射为 Xray 注册的名称。
//
// hysteria2 上两者不同：分享链接的协议与通用名称是 "hysteria2"，
// 而 Xray 的出站注册名是 "hysteria" 且版本为 2。输出 "hysteria2" 会让
// 内核收到未知协议，并以 "failed to load outbound detour config for
// protocol hysteria2" 失败——看起来像 vRay 的缺陷，而它确实是。
func xrayProtocol(p string) string {
	switch strings.ToLower(p) {
	case "hysteria2", "hysteria":
		return "hysteria"
	default:
		return strings.ToLower(p)
	}
}

// buildProxy 把一个节点转换为出站。
func buildProxy(tag string, o Outbound, set Settings) outbound {
	out := outbound{Tag: tag, Protocol: xrayProtocol(o.Protocol), Settings: proxySettings(o, set)}

	if ss := streamSettingsFor(o, set); ss != nil {
		out.StreamSettings = ss
	}
	return out
}

func multiplexSettings(m *Mux) map[string]any {
	if m == nil || !m.Enabled {
		return nil
	}
	maxConns := m.Concurrency
	if maxConns <= 0 && m.XUDP <= 0 {
		maxConns = 8
	}
	cfg := map[string]any{}
	if maxConns > 0 {
		cfg["maxInnerConns"] = maxConns
	}
	if m.XUDP > 0 {
		cfg["xudpMaxInnerConns"] = m.XUDP
	}
	if m.UDP443 != "" {
		cfg["xudpProxyUDP443"] = m.UDP443
	}
	return cfg
}

func effectiveMux(o Outbound, set Settings) *Mux {
	if strings.Contains(strings.ToLower(o.Flow), "xtls-rprx-vision") {
		return nil
	}
	netLower := strings.ToLower(o.Network)
	if netLower == "xhttp" || netLower == "splithttp" || netLower == "grpc" {
		return nil
	}
	if o.Mux != nil {
		return o.Mux
	}
	return set.DefaultMux
}

// proxySettings 构建协议专属的 `settings` 对象。
func proxySettings(o Outbound, set Settings) json.RawMessage {
	switch strings.ToLower(o.Protocol) {
	case "vless":
		cfg := map[string]any{
			"address":    o.Address,
			"port":       o.Port,
			"id":         o.Secret,
			"encryption": orDefault(o.Encryption, "none"),
		}
		if o.Flow != "" {
			cfg["flow"] = o.Flow
		}
		if mux := multiplexSettings(effectiveMux(o, set)); mux != nil {
			cfg["multiplex"] = mux
		}
		return mustJSON(cfg)
	case "vmess":
		cfg := map[string]any{
			"address":  o.Address,
			"port":     o.Port,
			"id":       o.Secret,
			"security": "auto",
		}
		if mux := multiplexSettings(effectiveMux(o, set)); mux != nil {
			cfg["multiplex"] = mux
		}
		return mustJSON(cfg)
	case "trojan":
		return mustJSON(map[string]any{
			"address":  o.Address,
			"port":     o.Port,
			"password": o.Secret,
		})
	case "shadowsocks":
		return mustJSON(map[string]any{
			"address":  o.Address,
			"port":     o.Port,
			"method":   orDefault(o.Method, "aes-256-gcm"),
			"password": o.Secret,
		})
	case "hysteria2", "hysteria":
		// Xray 把 hysteria2 命名为 "hysteria" 并要求版本 2。密码不在这里：
		// 它位于 streamSettings.hysteriaSettings，传输层从那里读取。
		return mustJSON(map[string]any{
			"version": 2,
			"address": o.Address,
			"port":    o.Port,
		})
	case "masque":
		return mustJSON(map[string]any{
			"address": o.Address,
			"port":    o.Port,
		})
	case "wireguard":
		peer := map[string]any{
			"endpoint":  net.JoinHostPort(o.Address, strconv.Itoa(o.Port)),
			"publicKey": o.PeerPublicKey,
		}
		if o.PreSharedKey != "" {
			peer["preSharedKey"] = o.PreSharedKey
		}
		cfg := map[string]any{
			"secretKey":   o.Secret,
			"noKernelTun": true,
			"peers":       []map[string]any{peer},
		}
		if len(o.LocalAddress) > 0 {
			cfg["address"] = o.LocalAddress
		}
		if o.MTU > 0 {
			cfg["mtu"] = o.MTU
		}
		if len(o.Reserved) == 3 {
			cfg["reserved"] = []int{int(o.Reserved[0]), int(o.Reserved[1]), int(o.Reserved[2])}
		}
		return mustJSON(cfg)
	case "socks":
		cfg := map[string]any{
			"address": o.Address,
			"port":    o.Port,
		}
		if o.Username != "" {
			cfg["user"] = o.Username
			cfg["pass"] = o.Secret
		}
		return mustJSON(cfg)
	case "http":
		cfg := map[string]any{
			"address": o.Address,
			"port":    o.Port,
		}
		if o.Username != "" {
			cfg["user"] = o.Username
			cfg["pass"] = o.Secret
		}
		if len(o.Headers) > 0 {
			cfg["headers"] = o.Headers
		}
		return mustJSON(cfg)
	default:
		return mustJSON(map[string]any{})
	}
}

func mergeTransportHeaders(global, node map[string]string, isMasque, hasBasicAuth bool) map[string]string {
	if len(global) == 0 && len(node) == 0 {
		return nil
	}
	out := make(map[string]string, len(global)+len(node))
	add := func(src map[string]string) {
		for k, v := range src {
			key := strings.TrimSpace(k)
			if key == "" {
				continue
			}
			lower := strings.ToLower(key)
			if lower == "host" {
				continue
			}
			if isMasque {
				if lower == "capsule-protocol" {
					continue
				}
				if hasBasicAuth && lower == "authorization" {
					continue
				}
			}
			out[key] = v
		}
	}
	add(global)
	add(node)
	if len(out) == 0 {
		return nil
	}
	return out
}

func buildSockopt(o Outbound, set Settings) *sockoptSettings {
	if o.DialerProxy == "" && !set.TCPFastOpen && !set.TCPMPTCP && !set.HappyEyeballs {
		return nil
	}
	so := &sockoptSettings{
		DialerProxy: o.DialerProxy,
		TCPMPTCP:    set.TCPMPTCP,
	}
	if set.TCPFastOpen {
		so.TCPFastOpen = true
	}
	if set.HappyEyeballs {
		so.HappyEyeballs = &happyEyeballsConfig{
			TryDelayMs:       250,
			MaxConcurrentTry: 4,
			Interleave:       1,
		}
	}
	return so
}

func isTCPStreamNetwork(network string) bool {
	switch strings.ToLower(network) {
	case "tcp", "ws", "httpupgrade", "grpc", "xhttp", "splithttp":
		return true
	default:
		return false
	}
}

func isUDPProtocolOrNetwork(proto, network string) bool {
	switch strings.ToLower(proto) {
	case "hysteria2", "hysteria", "masque", "wireguard":
		return true
	}
	switch strings.ToLower(network) {
	case "kcp", "hysteria", "masque":
		return true
	}
	return false
}

func normalizeUDPHopInterval(raw string) string {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "10-30"
	}
	if lo, hi, ok := strings.Cut(v, "-"); ok {
		loN, err1 := strconv.Atoi(strings.TrimSpace(lo))
		hiN, err2 := strconv.Atoi(strings.TrimSpace(hi))
		if err1 == nil && err2 == nil {
			if loN < 5 {
				loN = 5
			}
			if hiN < loN {
				hiN = loN
			}
			return fmt.Sprintf("%d-%d", loN, hiN)
		}
		return "10-30"
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return "10-30"
	}
	if n < 5 {
		n = 5
	}
	return strconv.Itoa(n)
}

func buildFinalMask(o Outbound, set Settings, network, security string) *finalMaskSettings {
	var tcpMasks []finalMaskEntry
	var udpMasks []finalMaskEntry

	fragOn := o.FragmentMode == "on" || (o.FragmentMode != "off" && set.TLSFragment)
	if fragOn && isTCPStreamNetwork(network) && (security == "tls" || security == "reality") {
		tcpMasks = append(tcpMasks, finalMaskEntry{
			Type: "fragment",
			Settings: map[string]any{
				"packets": orDefault(set.FragMode, "tlshello"),
				"length":  orDefault(set.FragLen, "10-30"),
				"delay":   orDefault(set.FragInterval, "10-20"),
			},
		})
	}

	mask := strings.ToLower(strings.TrimSpace(o.FinalMask))
	if mask == "" && set.UDPNoise && isUDPProtocolOrNetwork(o.Protocol, network) {
		mask = "noise"
	}
	switch mask {
	case "", "none":
	case "noise":
		noiseType := strings.ToLower(strings.TrimSpace(set.NoiseType))
		packet := strings.TrimSpace(firstNonEmpty(o.FinalMaskParam, set.NoisePacket))
		item := map[string]any{"delay": "5-15"}
		if (noiseType == "str" || noiseType == "base64") && packet != "" {
			item["type"] = noiseType
			item["packet"] = packet
		} else {
			item["rand"] = orDefault(packet, "16-64")
		}
		udpMasks = append(udpMasks, finalMaskEntry{
			Type: "noise",
			Settings: map[string]any{
				"noise": []map[string]any{item},
			},
		})
	case "udphop":
		udpMasks = append(udpMasks, finalMaskEntry{
			Type: "udphop",
			Settings: map[string]any{
				"mode":     "intervalLocal",
				"interval": normalizeUDPHopInterval(o.FinalMaskParam),
			},
		})
	case "salamander":
		udpMasks = append(udpMasks, finalMaskEntry{
			Type: "salamander",
			Settings: map[string]any{
				"password": o.FinalMaskParam,
			},
		})
	case "sudoku":
		udpMasks = append(udpMasks, finalMaskEntry{
			Type: "sudoku",
			Settings: map[string]any{
				"password": o.FinalMaskParam,
			},
		})
	case "header-wechat", "header-dtls", "header-srtp", "header-utp", "header-dns":
		settings := map[string]any{
			"header": strings.TrimPrefix(mask, "header-"),
		}
		if o.FinalMaskParam != "" {
			settings["value"] = o.FinalMaskParam
		}
		udpMasks = append(udpMasks, finalMaskEntry{
			Type:     "mkcp-legacy",
			Settings: settings,
		})
	}

	if len(tcpMasks) == 0 && len(udpMasks) == 0 {
		return nil
	}
	return &finalMaskSettings{
		TCP: tcpMasks,
		UDP: udpMasks,
	}
}

// streamSettingsFor 构建传输与安全层；普通无 TLS 的 TCP 且无 sockopt/finalmask 时返回 nil。
func streamSettingsFor(o Outbound, set Settings) *streamSettings {
	protoLower := strings.ToLower(o.Protocol)
	sockopt := buildSockopt(o, set)

	if protoLower == "wireguard" {
		fm := buildFinalMask(o, set, "udp", "none")
		if sockopt == nil && fm == nil {
			return nil
		}
		return &streamSettings{
			Sockopt:   sockopt,
			FinalMask: fm,
		}
	}

	network := o.Network
	switch protoLower {
	case "hysteria2", "hysteria":
		network = "hysteria"
	case "masque":
		network = "masque"
	}
	if network == "" {
		network = "tcp"
	}
	security := o.Security
	if security == "" && (protoLower == "trojan" || network == "hysteria" || network == "masque") {
		security = "tls"
	}
	if security == "" {
		security = "none"
	}

	fm := buildFinalMask(o, set, network, security)
	if network == "tcp" && security == "none" && sockopt == nil && fm == nil {
		return nil
	}

	s := &streamSettings{
		Network:   network,
		Security:  security,
		FinalMask: fm,
		Sockopt:   sockopt,
	}

	fp := firstNonEmpty(o.Fingerprint, set.DefaultFingerprint)
	serverName := firstNonEmpty(o.SNI, o.Host, o.Address)
	echCfg := resolveECHConfigList(o.ECHConfigList, set.DefaultECHConfigList, serverName)

	switch security {
	case "tls":
		s.TLSSettings = &tlsSettings{
			ServerName:           serverName,
			Fingerprint:          fp,
			ALPN:                 alpnForNetwork(o.ALPN, network),
			PinnedPeerCertSHA256: o.PinnedPeerCertSHA256,
			VerifyPeerCertByName: o.VerifyPeerCertByName,
			ECHConfigList:        echCfg,
		}
	case "reality":
		s.RealitySettings = &realitySettings{
			ServerName:    firstNonEmpty(o.SNI, o.Host),
			Fingerprint:   realityFingerprint(fp),
			PublicKey:     o.PublicKey,
			ShortID:       o.ShortID,
			Mldsa65Verify: o.Mldsa65Verify,
			SpiderX:       o.SpiderX,
		}
	}

	switch network {
	case "ws":
		s.WSSettings = &wsSettings{
			Path:    orDefault(o.Path, "/"),
			Host:    o.Host,
			Headers: mergeTransportHeaders(set.TransportHeaders, o.Headers, false, false),
		}
	case "grpc":
		s.GRPCSettings = &grpcSettings{ServiceName: o.Service}
	case "httpupgrade":
		s.HTTPUpgradeSettings = &httpUpgradeSettings{
			Path:    orDefault(o.Path, "/"),
			Host:    o.Host,
			Headers: mergeTransportHeaders(set.TransportHeaders, o.Headers, false, false),
		}
	case "xhttp", "splithttp":
		xhttpGlobal := set.XHTTPHeaders
		if len(xhttpGlobal) == 0 {
			xhttpGlobal = set.TransportHeaders
		}
		s.XHTTPSettings = &xhttpSettings{
			Host:    o.Host,
			Path:    orDefault(o.Path, "/"),
			Mode:    o.XHTTPMode,
			Headers: mergeTransportHeaders(xhttpGlobal, o.Headers, false, false),
		}
	case "kcp":
		s.KCPSettings = &kcpSettings{}
	case "hysteria":
		// hysteria2 总是运行在带 TLS 的 QUIC 上，因此安全层是隐含的而非
		// 可选：安全层为 "none" 的 hysteria 节点仍必须获得 TLS 设置，
		// 否则传输永远无法启动。
		s.HysteriaSettings = &hysteriaSettings{Version: 2, Auth: o.Secret}
		if s.Security == "none" {
			s.Security = "tls"
		}
		if s.TLSSettings == nil && s.RealitySettings == nil {
			s.TLSSettings = &tlsSettings{
				ServerName:           serverName,
				Fingerprint:          fp,
				ALPN:                 alpnForNetwork(o.ALPN, network),
				PinnedPeerCertSHA256: o.PinnedPeerCertSHA256,
				VerifyPeerCertByName: o.VerifyPeerCertByName,
				ECHConfigList:        echCfg,
			}
		}
	case "masque":
		ms := &masqueSettings{
			Host: o.Host,
			Path: o.Path,
		}
		isWarp := o.Secret != "" && o.PeerPublicKey != "" && len(o.LocalAddress) > 0
		if isWarp {
			ms.Warp = &masqueWarpConfig{
				PrivateKey: o.Secret,
				PublicKey:  o.PeerPublicKey,
				Address:    o.LocalAddress,
			}
			ms.Headers = mergeTransportHeaders(set.TransportHeaders, o.Headers, true, false)
		} else {
			hasAuth := o.Username != "" || o.Secret != ""
			if hasAuth {
				ms.User = o.Username
				ms.Pass = o.Secret
			}
			ms.Headers = mergeTransportHeaders(set.TransportHeaders, o.Headers, true, hasAuth)
		}
		s.MASQUESettings = ms
	}
	return s
}

func buildSniffing(s Settings) *sniffing {
	dest := []string{"http", "tls", "quic"}
	if s.FakeDNS {
		dest = append(dest, "fakedns")
	}
	return &sniffing{
		Enabled:         true,
		DestOverride:    dest,
		DomainsExcluded: s.SniffExcluded,
		RouteOnly:       s.SniffRouteOnly,
	}
}

// buildInbounds 输出所选模式的监听器以及 API 入站。
func buildInbounds(in Input) []inbound {
	var ins []inbound
	sniff := buildSniffing(in.Settings)

	switch in.Mode {
	case ModeTun:
		tunSettings := map[string]any{
			"name": in.Settings.TunName,
			"mtu":  orDefaultInt(in.Settings.TunMTU, 1500),
		}
		gateway := in.Settings.TunGateway
		if in.Settings.TunAutoDNSToGateway && len(gateway) == 0 {
			gateway = []string{"172.19.0.1/30"}
		}
		if len(gateway) > 0 {
			tunSettings["gateway"] = gateway
		}

		// 路由表：默认保留环路保护；显式传 ["off"] 时关闭；若开启 WFP 防泄漏则保障非空。
		routingTableOff := len(in.Settings.TunRoutingTable) == 1 && strings.EqualFold(strings.TrimSpace(in.Settings.TunRoutingTable[0]), "off")
		hasRoutingTable := false
		if !routingTableOff {
			if len(in.Settings.TunRoutingTable) > 0 {
				tunSettings["autoSystemRoutingTable"] = in.Settings.TunRoutingTable
				hasRoutingTable = true
			} else {
				// 让 Xray 自身的上行流量绕开隧道；否则经 tun 的默认路由会形成回环。
				tunSettings["autoSystemRoutingTable"] = []string{"0.0.0.0/0", "::/0"}
				hasRoutingTable = true
			}
		}

		if in.Settings.TunOutboundInterface != "" && !strings.EqualFold(strings.TrimSpace(in.Settings.TunOutboundInterface), "off") {
			tunSettings["autoOutboundsInterface"] = in.Settings.TunOutboundInterface
		}

		tunDNS := in.Settings.TunDNS
		if len(in.Settings.TunWFPBlockLeak) > 0 {
			tunSettings["autoSystemWfpBlockLeak"] = in.Settings.TunWFPBlockLeak
			if len(tunDNS) == 0 {
				tunDNS = []string{"1.1.1.1", "8.8.8.8"}
			}
			if !hasRoutingTable {
				tunSettings["autoSystemRoutingTable"] = []string{"0.0.0.0/0", "::/0"}
			}
		}
		if len(tunDNS) > 0 {
			tunSettings["dns"] = tunDNS
		}
		if in.Settings.TunAutoDNSToGateway {
			tunSettings["autoSystemDnsToGateway"] = true
		}

		ins = append(ins, inbound{
			Tag:      TagInTun,
			Port:     0,
			Protocol: "tun",
			Settings: mustJSON(tunSettings),
			Sniffing: sniff,
		})
	default:
		listen := "127.0.0.1"
		if in.Settings.AllowLAN {
			listen = "0.0.0.0"
		}
		mixedSettings := map[string]any{
			"auth": "noauth",
			"udp":  true,
			"ip":   "127.0.0.1",
		}
		if in.Settings.AllowLAN && in.Settings.LANAuth && in.Settings.LANUser != "" && in.Settings.LANPass != "" {
			mixedSettings["auth"] = "password"
			mixedSettings["accounts"] = []map[string]string{
				{
					"user": in.Settings.LANUser,
					"pass": in.Settings.LANPass,
				},
			}
		}
		ins = append(ins, inbound{
			Tag:      TagInSocks,
			Listen:   listen,
			Port:     in.Settings.MixedPort,
			Protocol: "mixed",
			Settings: mustJSON(mixedSettings),
			Sniffing: sniff,
		})
	}

	// 只有选定端口后才存在 API 入站；Xray 会拒绝没有端口的 dokodemo 入站。
	if in.Settings.APIPort > 0 {
		ins = append(ins, inbound{
			Tag:      TagInAPI,
			Listen:   "127.0.0.1",
			Port:     in.Settings.APIPort,
			Protocol: "dokodemo-door",
			Settings: mustJSON(map[string]any{"address": "127.0.0.1"}),
		})
	}

	// DNS 入站同时需要上游与端口；没有端口 Xray 会拒绝该入站，
	// 因此调用方必须提供。
	if len(in.Settings.DNSServers) > 0 && in.Settings.DNSPort > 0 {
		ins = append(ins, inbound{
			Tag:      TagInDNS,
			Listen:   "127.0.0.1",
			Port:     in.Settings.DNSPort,
			Protocol: "dokodemo-door",
			Settings: mustJSON(map[string]any{"address": dnsHost(in.Settings.DNSServers[0]), "port": 53, "network": "tcp,udp"}),
		})
	}
	return ins
}

// buildRouting 编译规则：始终先把 DNS 流量挡在代理之外，最后放兜底规则。
func buildRouting(in Input) routingConfig {
	var rules []routingRule
	domainStrategy := orDefault(in.Settings.DomainStrategy, "AsIs")

	// API 必须能在本地访问且绝不走代理。只有 API 入站存在时才有意义，
	// 而入站需要端口。
	if in.Settings.APIPort > 0 {
		rules = append(rules, routingRule{
			Type: "field", RuleTag: "api", InboundTag: []string{TagInAPI}, OutboundTag: TagAPI,
		})
	}
	if len(in.Settings.DNSServers) > 0 && in.Settings.DNSPort > 0 {
		rules = append(rules, routingRule{
			Type: "field", RuleTag: "dns-in", InboundTag: []string{TagInDNS}, OutboundTag: TagDirect,
		})
	}
	// geo 规则需要数据文件；引用的 geo 规则无数据可读时 Xray 会拒绝启动。
	// 私有地址始终绕过代理：把 192.168.0.0/16 送进隧道会破坏局域网访问。
	if in.Settings.GeoReady {
		rules = append(rules,
			routingRule{
				Type: "field", RuleTag: "geo-private",
				IP: []string{"geoip:private"}, OutboundTag: TagDirect,
			},
		)
	} else {
		// 没有数据文件时，至少让本地网络绕开隧道；字面范围完全不依赖 geo 数据。
		rules = append(rules, routingRule{
			Type: "field", RuleTag: "private",
			IP: []string{
				"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16",
				"127.0.0.0/8", "169.254.0.0/16", "::1/128", "fc00::/7",
			},
			OutboundTag: TagDirect,
		})
	}

	// 开发者网络放行叠加层：即使在全局代理（global）模式下，也保护本地开发、
	// 局域网域名、容器、Tailscale 组网与企业 VPN 直连；若用户显式为某个开发/内网目标
	// 编写了非直连规则（如通过跳板代理访问远端内网），用户的显式规则优先。
	if in.DevNet != nil && in.Settings.RoutingMode != "direct" {
		for _, r := range in.Rules {
			if r.Outbound == TagDirect || (!in.Settings.GeoReady && RuleNeedsGeo(r)) {
				continue
			}
			if len(r.Domains) == 0 && len(r.IPs) == 0 && len(r.Sources) == 0 && r.Ports == "" && len(r.Networks) == 0 && len(r.Process) == 0 {
				continue
			}
			sourceOnly := len(r.Sources) > 0 &&
				len(r.Domains) == 0 && len(r.IPs) == 0 &&
				r.Ports == "" && len(r.Networks) == 0 && len(r.Process) == 0
			targetOverlaps := (len(r.Domains) > 0 || len(r.IPs) > 0) && ruleOverlapsDevNet(r, *in.DevNet)
			if sourceOnly || targetOverlaps {
				rules = append(rules, routingRule{
					Type:        "field",
					RuleTag:     "rule-" + r.ID,
					Domain:      r.Domains,
					IP:          r.IPs,
					Source:      r.Sources,
					Port:        r.Ports,
					Process:     r.Process,
					Network:     strings.Join(r.Networks, ","),
					OutboundTag: r.Outbound,
				})
			}
		}
		if len(in.DevNet.Domains) > 0 {
			rules = append(rules, routingRule{
				Type: "field", RuleTag: "devnet-domains",
				Domain: in.DevNet.Domains, OutboundTag: TagDirect,
			})
		}
		if len(in.DevNet.IPs) > 0 {
			rules = append(rules, routingRule{
				Type: "field", RuleTag: "devnet-ips",
				IP: in.DevNet.IPs, OutboundTag: TagDirect,
			})
		}
	}

	if in.Settings.BlockQUIC && in.Settings.RoutingMode != "direct" {
		rules = append(rules, routingRule{
			Type:        "field",
			RuleTag:     "block-quic",
			Port:        "443",
			Network:     "udp",
			OutboundTag: TagBlock,
		})
	}

	// 每种模式下都保留 API、DNS 与局域网路由。全局与直连模式用一条显式的
	// 应用流量兜底规则绕过用户/Geo 规则。
	if mode := in.Settings.RoutingMode; mode == "global" || mode == "direct" {
		target := TagProxy
		if mode == "direct" {
			target = TagDirect
		}
		rules = append(rules, routingRule{
			Type: "field", RuleTag: "mode-" + mode, Network: "tcp,udp", OutboundTag: target,
		})
		return routingConfig{DomainStrategy: domainStrategy, Rules: rules}
	}

	for _, r := range in.Rules {
		// 跳过整条规则：只丢弃它的 Geo 条件，可能把 AND 匹配放宽成
		// 针对全部 TCP 或 443 端口的意外规则。
		if !in.Settings.GeoReady && RuleNeedsGeo(r) {
			continue
		}
		// 没有匹配器的规则会被 Xray 拒绝（"no effective fields"），因此跳过，
		// 而不是输出无法启动的配置。validate() 已把空规则转为诊断信息。
		// Process 也是匹配器：只配进程名的规则同样会在这里被丢掉。
		if len(r.Domains) == 0 && len(r.IPs) == 0 && len(r.Sources) == 0 && r.Ports == "" && len(r.Networks) == 0 && len(r.Process) == 0 {
			continue
		}
		rule := routingRule{
			Type:        "field",
			RuleTag:     "rule-" + r.ID,
			Domain:      r.Domains,
			IP:          r.IPs,
			Source:      r.Sources,
			Port:        r.Ports,
			Process:     r.Process,
			Network:     strings.Join(r.Networks, ","),
			OutboundTag: r.Outbound,
		}
		rules = append(rules, rule)
	}

	// 用户规则可以覆盖国内默认分流（例如广告拦截）。上面的 API/DNS 与
	// 局域网安全规则保持更高优先级。
	if in.Settings.GeoReady {
		rules = append(rules, routingRule{
			Type: "field", RuleTag: "geo-cn",
			Domain: []string{"geosite:cn"}, OutboundTag: TagDirect,
		})
	}

	// 不加兜底规则：Xray 会把所有未匹配流量送往第一个出站，也就是当前节点。
	// 没有匹配器的规则会被拒绝。

	return routingConfig{DomainStrategy: domainStrategy, Rules: rules}
}

// buildDNS 保留给定的上游地址；调用方必须传入 IP 形式端点，避免解析
// 经由隧道形成回环。
func buildDNS(s Settings, dev *DevNetOverlay) *dnsConfig {
	cfg := &dnsConfig{
		Hosts:               s.DNSHosts,
		QueryStrategy:       s.DNSQueryStrategy,
		ServeStale:          s.DNSServeStale,
		EnableParallelQuery: s.DNSEnableParallelQuery,
	}
	if s.FakeDNS {
		cfg.Servers = append(cfg.Servers, dnsServer{Address: "fakedns"})
	}
	cfg.Servers = append(cfg.Servers, devNetSplitDNSServers(dev)...)
	if s.DomesticDNS != "" {
		domSrv := dnsServer{Address: s.DomesticDNS}
		if s.GeoReady {
			domSrv.Domains = []string{"geosite:cn"}
			if s.DNSExpectCNIPs {
				domSrv.ExpectIPs = []string{"geoip:cn"}
			}
		}
		cfg.Servers = append(cfg.Servers, domSrv)
	}
	for _, addr := range s.DNSServers {
		cfg.Servers = append(cfg.Servers, dnsServer{Address: addr})
	}
	if len(cfg.Servers) == 0 && len(cfg.Hosts) == 0 {
		return nil
	}
	return cfg
}

func devNetSplitDNSServers(dev *DevNetOverlay) []dnsServer {
	if dev == nil {
		return nil
	}
	var servers []dnsServer
	for _, sp := range dev.SplitDNS {
		if sp.Server != "" && len(sp.Domains) > 0 {
			servers = append(servers, dnsServer{
				Address:      sp.Server,
				Domains:      sp.Domains,
				SkipFallback: true,
			})
		}
	}
	if dev.MeshDNSServer != "" && len(dev.MeshDNSDomain) > 0 {
		servers = append(servers, dnsServer{
			Address:      dev.MeshDNSServer,
			Domains:      dev.MeshDNSDomain,
			SkipFallback: true,
		})
	}
	if len(dev.LocalDNS) > 0 {
		servers = append(servers, dnsServer{
			Address:      "localhost",
			Domains:      dev.LocalDNS,
			SkipFallback: true,
		})
	}
	return servers
}

func hasGenericDNSUpstream(s Settings) bool {
	if addr := strings.TrimSpace(s.DomesticDNS); addr != "" && !strings.EqualFold(addr, "fakedns") {
		return true
	}
	for _, addr := range s.DNSServers {
		addr = strings.TrimSpace(addr)
		if addr != "" && !strings.EqualFold(addr, "fakedns") {
			return true
		}
	}
	return false
}

func ruleOverlapsDevNet(r Rule, dev DevNetOverlay) bool {
	for _, d := range r.Domains {
		clean := strings.TrimPrefix(strings.TrimPrefix(d, "domain:"), "full:")
		for _, dd := range dev.Domains {
			base := strings.TrimPrefix(strings.TrimPrefix(dd, "domain:"), "full:")
			if base != "" && (clean == base || strings.HasSuffix(clean, "."+base)) {
				return true
			}
		}
	}
	for _, ip := range r.IPs {
		for _, dip := range dev.IPs {
			if ip == dip {
				return true
			}
		}
	}
	return false
}

// dnsHost 去掉 DNS 端点的协议与路径，让 dokodemo 可以拨号。
// IPv6 字面量保留方括号与冒号。
func dnsHost(endpoint string) string {
	s := endpoint
	if i := strings.Index(s, "://"); i >= 0 {
		s = s[i+3:]
	}
	if i := strings.IndexByte(s, '/'); i >= 0 {
		s = s[:i]
	}
	if strings.HasPrefix(s, "[") {
		if end := strings.IndexByte(s, ']'); end >= 0 {
			return s[:end+1]
		}
		return s
	}
	if i := strings.IndexByte(s, ':'); i >= 0 {
		s = s[:i]
	}
	return s
}

func mustJSON(v any) json.RawMessage {
	raw, err := json.Marshal(v)
	if err != nil {
		// 这里的值全是字面量映射，因此不会失败；万一失败，空对象仍能让
		// 配置可加载，黄金测试会显示差异。
		return json.RawMessage("{}")
	}
	return raw
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func splitALPN(s string) []string {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// alpnForNetwork 按传输层类型过滤不兼容的 ALPN 项：
// WebSocket / HTTPUpgrade 运行在 TCP HTTP/1.1 上，不应携带 QUIC 的 h3。
func alpnForNetwork(alpn, network string) []string {
	items := splitALPN(alpn)
	if len(items) == 0 {
		return nil
	}
	netLower := strings.ToLower(strings.TrimSpace(network))
	if netLower != "ws" && netLower != "httpupgrade" {
		return items
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if strings.EqualFold(item, "h3") {
			continue
		}
		out = append(out, item)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// realityFingerprint 确保 REALITY 不会拿到 Xray 明确拒绝的 "unsafe" / "hellogolang" 指纹。
func realityFingerprint(fp string) string {
	norm := strings.ToLower(strings.TrimSpace(fp))
	if norm == "" || norm == "unsafe" || norm == "hellogolang" {
		return "chrome"
	}
	return norm
}

// normalizeECHConfigList 规整 Xray tlsSettings.echConfigList：
// Xray 支持静态 Base64 或 "https://..." / "udp://..." / "h2c://..." / "domain+https://..."，
// 将误写的 "doh://" 前缀自动修正为 "https://"。
func normalizeECHConfigList(raw string) string {
	v := strings.TrimSpace(raw)
	if v == "" {
		return ""
	}
	if idx := strings.Index(v, "+"); idx > 0 {
		prefix := strings.TrimSpace(v[:idx])
		rest := strings.TrimSpace(v[idx+1:])
		if strings.HasPrefix(strings.ToLower(rest), "doh://") {
			rest = "https://" + rest[len("doh://"):]
		}
		return prefix + "+" + rest
	}
	if strings.HasPrefix(strings.ToLower(v), "doh://") {
		return "https://" + v[len("doh://"):]
	}
	return v
}

// resolveECHConfigList 优先采用单节点 ECH 配置，否则在目标具备域名（或显式指定 domain+URL / 静态 Base64）
// 时回退到全局 DefaultECHConfigList，避免纯 IP 节点误触发 ECH DNS 查询失败。
func resolveECHConfigList(nodeECH, defaultECH, serverName string) string {
	if v := normalizeECHConfigList(nodeECH); v != "" {
		return v
	}
	def := normalizeECHConfigList(defaultECH)
	if def == "" {
		return ""
	}
	if strings.Contains(def, "://") && !strings.Contains(def, "+") {
		sn := strings.Trim(strings.TrimSpace(serverName), "[]")
		if sn == "" || net.ParseIP(sn) != nil {
			return ""
		}
	}
	return def
}

func orDefaultInt(v, def int) int {
	if v == 0 {
		return def
	}
	return v
}
