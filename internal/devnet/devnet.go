// Package devnet 实现开发者网络放行：让本地开发服务、容器集群、局域网域名、
// Tailscale / EasyTier / ZeroTier 异地组网与企业 VPN 在开启系统代理、TUN 或全局代理模式下照常直连工作。
//
// 一处开关与自定义后缀/网段会同时作用于：
//  1. 操作系统代理绕过列表（WinINET ProxyOverride）
//  2. Xray 路由直连叠加层（含全局出站模式保护，且尊重用户显式代理规则）
//  3. Xray 内网域名本机/组网 DNS 分流（避免 .lan / .test / .ts.net / .et.net 发往海外 DoH）
//  4. 终端与开发工具 NO_PROXY 环境变量生成
package devnet

import (
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
)

// Config 保存用户可配置的开发者网络放行开关与自定义内网条目。
type Config struct {
	Enabled    bool     `json:"enabled"`
	Loopback   bool     `json:"loopback"` // 本机回环与公共回环泛域名（localhost / 127.0.0.0/8 / ::1 / nip.io / sslip.io / lvh.me 等）
	LAN        bool     `json:"lan"`
	DevTLD     bool     `json:"devTld"`
	Containers bool     `json:"containers"`
	Rebind     bool     `json:"rebind,omitempty"` // 历史兼容字段：已合并至 Loopback
	Mesh       bool     `json:"mesh"`             // Tailscale / Headscale
	EasyTier   bool     `json:"easyTier"`         // EasyTier（自动推导自定义虚拟网段、子网代理路由与 et.net MagicDNS）
	ZeroTier   bool     `json:"zeroTier"`         // ZeroTier（自动推导 Central 自定义网段、Managed Routes 与 .zt 域名）
	VPN        bool     `json:"vpn"`
	Extras     []string `json:"extras,omitempty"` // 支持自定义网段、域名后缀，或 "iface:<自定义网卡名>"
}

// DefaultConfig 返回开箱即用的安全默认放行配置。
func DefaultConfig() Config {
	return Config{
		Enabled:    true,
		Loopback:   true,
		LAN:        true,
		DevTLD:     true,
		Containers: true,
		Rebind:     true,
		Mesh:       true,
		EasyTier:   true,
		ZeroTier:   true,
		VPN:        true,
	}
}

// DetectedNetwork 描述从本机实时网卡与系统路由表推导出的组网、容器或企业 VPN 接口。
type DetectedNetwork struct {
	Kind       string   `json:"kind"` // tailscale | easytier | zerotier | container | vpn | custom-nic
	Interface  string   `json:"interface"`
	CIDRs      []string `json:"cidrs"`
	RouteCIDRs []string `json:"routeCidrs,omitempty"` // 从系统路由表推导的子网代理 / Managed Routes
	DNS        string   `json:"dns,omitempty"`
}

// SplitDNSRule 描述将特定内网或组网域名定向到指定组网 DNS 服务器的分流规则。
type SplitDNSRule struct {
	Server  string
	Domains []string
}

// Plan 是根据 Config + 本机探测结果编译出的四路统一放行计划。
type Plan struct {
	XrayDomains    []string
	XrayIPs        []string
	LocalDNSDomain []string
	SplitDNS       []SplitDNSRule
	ProxyBypass    []string
	NoProxy        []string
	Detected       []DetectedNetwork
}

var (
	cgnatPrefix       = netip.MustParsePrefix("100.64.0.0/10")
	tailscaleV6       = netip.MustParsePrefix("fd7a:115c:a1e0::/48")
	easytierDefaultV4 = netip.MustParsePrefix("10.144.144.0/24")
	vrayTunV4         = netip.MustParsePrefix("172.19.0.0/30")
	rfc1918A          = netip.MustParsePrefix("10.0.0.0/8")
	rfc1918B          = netip.MustParsePrefix("172.16.0.0/12")
	rfc1918C          = netip.MustParsePrefix("192.168.0.0/16")
)

// CustomInterfacesFromExtras 提取 Extras 中以 "iface:" 或 "nic:" 声明的自定义虚拟网卡名称。
func CustomInterfacesFromExtras(extras []string) []string {
	var names []string
	for _, raw := range extras {
		entry := strings.TrimSpace(raw)
		for _, prefix := range []string{"iface:", "nic:"} {
			if len(entry) > len(prefix) && strings.EqualFold(entry[:len(prefix)], prefix) {
				if name := strings.TrimSpace(entry[len(prefix):]); name != "" {
					names = appendUnique(names, name)
				}
			}
		}
	}
	return names
}

// ProbeLocal 读取本机活动网卡与系统路由表，自动推导 Tailscale、EasyTier（含自定义网段与子网代理）、
// ZeroTier（含 Central 自定义网段与 Managed Routes）、Docker/WSL 网桥及企业 VPN 隧道网段。
func ProbeLocal(customInterfaces ...string) []DetectedNetwork {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	routesByIf, hasDefault := readInterfaceRoutes()
	descriptions := readInterfaceDescriptions()

	var out []DetectedNetwork
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		if iface.Name == "utun7" {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil || len(addrs) == 0 {
			continue
		}

		kind := classifyInterfaceName(iface.Name)
		if kind == "" || kind == "vpn" {
			if descKind := classifyInterfaceName(descriptions[iface.Index]); descKind != "" && (kind == "" || descKind != "vpn") {
				kind = descKind
			}
		}
		for _, custom := range customInterfaces {
			if strings.EqualFold(strings.TrimSpace(iface.Name), strings.TrimSpace(custom)) {
				kind = "custom-nic"
				break
			}
		}
		// 抢占了系统默认路由 (0.0.0.0/0) 的通用 TUN 属于其他全局代理或 Exit Node，不作为专网直连放行。
		if hasDefault[iface.Index] && kind == "vpn" {
			continue
		}

		var cidrs []string
		hasCGNAT := false
		hasEasyTierDefault := false
		for _, raw := range addrs {
			ipNet, ok := raw.(*net.IPNet)
			if !ok || ipNet == nil {
				continue
			}
			addr, ok := netip.AddrFromSlice(ipNet.IP)
			if !ok {
				continue
			}
			addr = addr.Unmap()
			if addr.IsLoopback() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || addr.IsMulticast() {
				continue
			}
			if vrayTunV4.Contains(addr) {
				cidrs = nil
				break
			}
			ones, _ := ipNet.Mask.Size()
			if ones <= 0 {
				continue
			}
			prefix := netip.PrefixFrom(addr, ones).Masked()
			if easytierDefaultV4.Contains(addr) && (kind == "vpn" || kind == "easytier") {
				hasEasyTierDefault = true
				if kind == "vpn" {
					kind = "easytier"
				}
			}
			if cgnatPrefix.Contains(addr) || tailscaleV6.Contains(addr) {
				if kind == "" || kind == "vpn" || kind == "tailscale" {
					hasCGNAT = true
					kind = "tailscale"
					if addr.Is4() {
						cidrs = appendUnique(cidrs, cgnatPrefix.String())
					} else {
						cidrs = appendUnique(cidrs, tailscaleV6.String())
					}
					continue
				}
			}
			// 对已明确识别的异地组网虚拟网卡（EasyTier / ZeroTier / 自定义网卡），
			// 放行其上配置的任意自定义单播网段（即使是非 RFC1918 的 11.x / 26.x / 198.19.x 自定义网段）。
			switch kind {
			case "easytier", "zerotier", "tailscale", "custom-nic":
				if addr.IsGlobalUnicast() || isPrivateOrULA(addr) {
					cidrs = appendUnique(cidrs, prefix.String())
				}
			case "container", "vpn":
				if isPrivateOrULA(addr) {
					cidrs = appendUnique(cidrs, prefix.String())
				}
			}
		}

		var routeCIDRs []string
		if kind != "" && !hasDefault[iface.Index] {
			for _, rp := range routesByIf[iface.Index] {
				s := rp.String()
				if !slices.Contains(cidrs, s) {
					routeCIDRs = appendUnique(routeCIDRs, s)
				}
				cidrs = appendUnique(cidrs, s)
			}
		}
		if len(cidrs) == 0 {
			continue
		}
		item := DetectedNetwork{
			Kind:       kind,
			Interface:  iface.Name,
			CIDRs:      cidrs,
			RouteCIDRs: routeCIDRs,
		}
		switch {
		case kind == "tailscale" || hasCGNAT:
			item.DNS = "100.100.100.100"
		case kind == "easytier" || hasEasyTierDefault:
			item.DNS = "100.100.100.101"
		}
		out = append(out, item)
	}
	return out
}

func isPrivateOrULA(addr netip.Addr) bool {
	if addr.Is4() {
		return rfc1918A.Contains(addr) || rfc1918B.Contains(addr) || rfc1918C.Contains(addr)
	}
	return addr.IsPrivate()
}

func classifyInterfaceName(name string) string {
	lower := strings.ToLower(name)
	switch {
	case strings.Contains(lower, "tailscale"):
		return "tailscale"
	case strings.Contains(lower, "easytier") || strings.Contains(lower, "astral") ||
		strings.HasPrefix(lower, "et_") || strings.HasPrefix(lower, "et-"):
		return "easytier"
	case strings.Contains(lower, "zerotier") || strings.HasPrefix(lower, "zt"):
		return "zerotier"
	case strings.Contains(lower, "docker") || strings.Contains(lower, "wsl") ||
		strings.Contains(lower, "vethernet") || strings.HasPrefix(lower, "br-") ||
		strings.HasPrefix(lower, "cni") || strings.Contains(lower, "podman"):
		return "container"
	case strings.HasPrefix(lower, "wg") || strings.Contains(lower, "wireguard") ||
		strings.Contains(lower, "wintun") ||
		strings.Contains(lower, "netbird") || lower == "wt0" ||
		strings.HasPrefix(lower, "nebula") || strings.Contains(lower, "radmin") ||
		strings.HasPrefix(lower, "utun") || strings.HasPrefix(lower, "tun") ||
		strings.HasPrefix(lower, "tap") || strings.HasPrefix(lower, "ppp") ||
		strings.Contains(lower, "vpn") || strings.Contains(lower, "anyconnect") ||
		strings.Contains(lower, "forti"):
		return "vpn"
	default:
		return ""
	}
}

// Compile 将配置与探测到的网络编译为统一的路由、DNS、系统代理绕过与 NO_PROXY 计划。
func Compile(cfg Config, detected []DetectedNetwork) Plan {
	if !cfg.Enabled {
		return Plan{Detected: detected}
	}
	var p Plan
	p.Detected = append([]DetectedNetwork(nil), detected...)

	addSuffix := func(suffix string, localDNS bool) {
		suffix = strings.TrimSpace(strings.TrimPrefix(suffix, "*."))
		suffix = strings.TrimPrefix(suffix, ".")
		if suffix == "" {
			return
		}
		p.XrayDomains = appendUnique(p.XrayDomains, "domain:"+suffix)
		p.ProxyBypass = appendUnique(p.ProxyBypass, "*."+suffix, suffix)
		p.NoProxy = appendUnique(p.NoProxy, "."+suffix, suffix)
		if localDNS {
			p.LocalDNSDomain = appendUnique(p.LocalDNSDomain, "domain:"+suffix)
		}
	}

	addExactDomain := func(host string, localDNS bool) {
		host = strings.TrimSpace(host)
		if host == "" {
			return
		}
		p.XrayDomains = appendUnique(p.XrayDomains, "full:"+host)
		p.ProxyBypass = appendUnique(p.ProxyBypass, host)
		p.NoProxy = appendUnique(p.NoProxy, host)
		if localDNS {
			p.LocalDNSDomain = appendUnique(p.LocalDNSDomain, "full:"+host)
		}
	}

	addCIDR := func(cidr string) {
		cidr = strings.TrimSpace(cidr)
		if cidr == "" {
			return
		}
		p.XrayIPs = appendUnique(p.XrayIPs, cidr)
		p.NoProxy = appendUnique(p.NoProxy, cidr)
		if wildcard := wininetWildcard(cidr); wildcard != "" {
			p.ProxyBypass = appendUnique(p.ProxyBypass, wildcard)
		}
	}

	if cfg.Loopback {
		addExactDomain("localhost", true)
		addSuffix("localhost", true)
		addCIDR("127.0.0.0/8")
		addCIDR("::1/128")
		// 指向 127.0.0.1 的公共回环泛域名（用于本地 OAuth / HTTPS 子域调试）：
		// 保持上游公共 DNS 解析（localDNS=false），解析后的本地流量直连放行。
		for _, suffix := range []string{"nip.io", "sslip.io", "lvh.me", "localtest.me", "traefik.me", "vcap.me", "localho.st"} {
			addSuffix(suffix, false)
		}
	}
	if cfg.LAN {
		for _, cidr := range []string{
			"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16",
			"169.254.0.0/16", "224.0.0.0/4", "fc00::/7", "fe80::/10",
		} {
			addCIDR(cidr)
		}
		for _, suffix := range []string{"local", "lan", "home", "home.arpa", "localdomain", "intranet", "corp"} {
			addSuffix(suffix, true)
		}
	}
	if cfg.DevTLD {
		for _, suffix := range []string{"test", "example", "invalid"} {
			addSuffix(suffix, true)
		}
	}
	if cfg.Containers {
		addExactDomain("host.docker.internal", true)
		addExactDomain("gateway.docker.internal", true)
		addExactDomain("kubernetes.docker.internal", true)
		for _, suffix := range []string{"internal", "docker", "svc", "cluster.local"} {
			addSuffix(suffix, true)
		}
		for _, n := range detected {
			if n.Kind == "container" {
				for _, c := range n.CIDRs {
					addCIDR(c)
				}
			}
		}
	}
	if cfg.Mesh {
		addCIDR("100.64.0.0/10")
		addCIDR("fd7a:115c:a1e0::/48")
		p.XrayDomains = appendUnique(p.XrayDomains, "domain:ts.net", "domain:beta.tailscale.net")
		p.ProxyBypass = appendUnique(p.ProxyBypass, "*.ts.net", "*.beta.tailscale.net")
		p.NoProxy = appendUnique(p.NoProxy, ".ts.net", ".beta.tailscale.net")
		tsDNS := ""
		for _, n := range detected {
			if n.Kind == "tailscale" || n.Kind == "mesh" {
				for _, c := range n.CIDRs {
					addCIDR(c)
				}
				if n.DNS != "" {
					tsDNS = n.DNS
				}
			}
		}
		if tsDNS != "" {
			p.SplitDNS = append(p.SplitDNS, SplitDNSRule{
				Server:  tsDNS,
				Domains: []string{"domain:ts.net", "domain:beta.tailscale.net"},
			})
		} else {
			p.LocalDNSDomain = appendUnique(p.LocalDNSDomain, "domain:ts.net")
		}
	}
	if cfg.EasyTier {
		p.XrayDomains = appendUnique(p.XrayDomains, "domain:et.net")
		p.ProxyBypass = appendUnique(p.ProxyBypass, "*.et.net", "et.net")
		p.NoProxy = appendUnique(p.NoProxy, ".et.net", "et.net")
		etDNS := ""
		for _, n := range detected {
			if n.Kind == "easytier" {
				for _, c := range n.CIDRs {
					addCIDR(c)
				}
				if n.DNS != "" {
					etDNS = n.DNS
				}
			}
		}
		if etDNS != "" {
			p.SplitDNS = append(p.SplitDNS, SplitDNSRule{
				Server:  etDNS,
				Domains: []string{"domain:et.net"},
			})
		} else {
			p.LocalDNSDomain = appendUnique(p.LocalDNSDomain, "domain:et.net")
		}
	}
	if cfg.ZeroTier {
		addSuffix("zt", true)
		for _, n := range detected {
			if n.Kind == "zerotier" {
				for _, c := range n.CIDRs {
					addCIDR(c)
				}
			}
		}
	}
	if cfg.VPN {
		for _, n := range detected {
			if n.Kind == "vpn" {
				for _, c := range n.CIDRs {
					addCIDR(c)
				}
			}
		}
	}
	for _, n := range detected {
		if n.Kind == "custom-nic" {
			for _, c := range n.CIDRs {
				addCIDR(c)
			}
		}
	}

	for _, raw := range cfg.Extras {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			continue
		}
		if strings.HasPrefix(strings.ToLower(entry), "iface:") || strings.HasPrefix(strings.ToLower(entry), "nic:") {
			continue
		}
		if _, err := netip.ParsePrefix(entry); err == nil {
			addCIDR(entry)
			continue
		}
		if ip, err := netip.ParseAddr(entry); err == nil {
			bits := 32
			if ip.Is6() {
				bits = 128
			}
			addCIDR(netip.PrefixFrom(ip, bits).String())
			continue
		}
		addSuffix(entry, true)
	}

	return p
}

// WinINETBypass 合并基础本地绕过列表与开发者网络绕过项，生成 Windows ProxyOverride 字符串。
func WinINETBypass(base string, plan Plan) string {
	var items []string
	for _, part := range strings.Split(base, ";") {
		part = strings.TrimSpace(part)
		if part != "" {
			items = appendUnique(items, part)
		}
	}
	for _, item := range plan.ProxyBypass {
		if item != "<local>" {
			items = appendUnique(items, item)
		}
	}
	if slices.Contains(items, "<local>") {
		items = slices.DeleteFunc(items, func(s string) bool { return s == "<local>" })
		items = append(items, "<local>")
	}
	return strings.Join(items, ";")
}

// EnvSnippet 生成带完整 NO_PROXY 保护的终端代理环境变量命令（powershell | bash | cmd）。
func EnvSnippet(shell, host string, port int, plan Plan) string {
	if host == "" {
		host = "127.0.0.1"
	}
	httpURL := fmt.Sprintf("http://%s:%d", host, port)
	socksURL := fmt.Sprintf("socks5://%s:%d", host, port)
	noProxyList := appendUnique([]string{"localhost", "127.0.0.1", "::1"}, plan.NoProxy...)
	noProxy := strings.Join(noProxyList, ",")

	switch strings.ToLower(shell) {
	case "bash", "zsh", "sh":
		return fmt.Sprintf(
			"export HTTP_PROXY=%q HTTPS_PROXY=%q ALL_PROXY=%q NO_PROXY=%q\nexport http_proxy=$HTTP_PROXY https_proxy=$HTTPS_PROXY all_proxy=$ALL_PROXY no_proxy=$NO_PROXY",
			httpURL, httpURL, socksURL, noProxy,
		)
	case "cmd":
		return fmt.Sprintf(
			"set HTTP_PROXY=%s\r\nset HTTPS_PROXY=%s\r\nset ALL_PROXY=%s\r\nset NO_PROXY=%s",
			httpURL, httpURL, socksURL, noProxy,
		)
	default: // powershell
		return fmt.Sprintf(
			"$env:HTTP_PROXY=%q; $env:HTTPS_PROXY=%q; $env:ALL_PROXY=%q; $env:NO_PROXY=%q",
			httpURL, httpURL, socksURL, noProxy,
		)
	}
}

func wininetWildcard(cidr string) string {
	prefix, err := netip.ParsePrefix(cidr)
	if err != nil || !prefix.Addr().Is4() {
		return ""
	}
	b := prefix.Addr().As4()
	bits := prefix.Bits()
	switch {
	case bits == 32:
		return prefix.Addr().String()
	case bits >= 24:
		return fmt.Sprintf("%d.%d.%d.*", b[0], b[1], b[2])
	case bits >= 16:
		return fmt.Sprintf("%d.%d.*", b[0], b[1])
	case bits == 10 && b[0] == 100 && b[1] == 64:
		var parts []string
		for second := 64; second <= 127; second++ {
			parts = append(parts, fmt.Sprintf("100.%d.*", second))
		}
		return strings.Join(parts, ";")
	case bits > 8 && bits < 16:
		count := 1 << (16 - bits)
		var parts []string
		for i := 0; i < count; i++ {
			parts = append(parts, fmt.Sprintf("%d.%d.*", b[0], int(b[1])+i))
		}
		return strings.Join(parts, ";")
	case bits == 8:
		return fmt.Sprintf("%d.*", b[0])
	default:
		return ""
	}
}

func appendUnique(dst []string, values ...string) []string {
	for _, v := range values {
		if v == "" {
			continue
		}
		for _, sub := range strings.Split(v, ";") {
			if sub != "" && !slices.Contains(dst, sub) {
				dst = append(dst, sub)
			}
		}
	}
	return dst
}
