package devnet

import (
	"slices"
	"strings"
	"testing"
)

func TestCompileBuildsFourWayBypassAndNeverTouchesPublicDevTLD(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Extras = []string{".corp.acme.internal", "10.240.0.0/16", "iface:my-custom-et0"}
	detected := []DetectedNetwork{
		{Kind: "tailscale", Interface: "Tailscale", CIDRs: []string{"100.64.0.0/10"}, DNS: "100.100.100.100"},
		// EasyTier 使用非默认自定义网段 10.126.126.0/24 与非 RFC1918 网段 11.22.0.0/16，加上子网代理 192.168.50.0/24
		{Kind: "easytier", Interface: "easytier", CIDRs: []string{"10.126.126.0/24", "11.22.0.0/16", "192.168.50.0/24"}, RouteCIDRs: []string{"192.168.50.0/24"}, DNS: "100.100.100.101"},
		// ZeroTier 使用 Central 自定义网段 10.147.20.0/24 与 Managed Route 172.30.10.0/24
		{Kind: "zerotier", Interface: "ZeroTier One [8056c2e21c000001]", CIDRs: []string{"10.147.20.0/24", "172.30.10.0/24"}, RouteCIDRs: []string{"172.30.10.0/24"}},
		// 用户通过 iface:my-custom-et0 指定的重命名组网网卡
		{Kind: "custom-nic", Interface: "my-custom-et0", CIDRs: []string{"26.10.20.0/24"}},
		{Kind: "vpn", Interface: "wg-corp0", CIDRs: []string{"172.30.0.0/16"}},
	}
	plan := Compile(cfg, detected)

	for _, wantDomain := range []string{
		"full:localhost",
		"domain:local",
		"domain:lan",
		"domain:test",
		"full:host.docker.internal",
		"domain:nip.io",
		"domain:ts.net",
		"domain:et.net",
		"domain:zt",
		"domain:corp.acme.internal",
	} {
		if !slices.Contains(plan.XrayDomains, wantDomain) {
			t.Fatalf("missing Xray domain %q in %v", wantDomain, plan.XrayDomains)
		}
	}
	// 绝不能把真实公共顶级域 .dev / .app 加入直连放行
	for _, forbidden := range []string{"domain:dev", "domain:app"} {
		if slices.Contains(plan.XrayDomains, forbidden) {
			t.Fatalf("public TLD %q must not be bypassed", forbidden)
		}
	}
	for _, wantIP := range []string{
		"100.64.0.0/10",
		"10.126.126.0/24",
		"11.22.0.0/16",
		"192.168.50.0/24",
		"10.147.20.0/24",
		"172.30.10.0/24",
		"26.10.20.0/24",
		"172.30.0.0/16",
		"10.240.0.0/16",
	} {
		if !slices.Contains(plan.XrayIPs, wantIP) {
			t.Fatalf("missing Xray IP %q in %v", wantIP, plan.XrayIPs)
		}
	}
	if len(plan.SplitDNS) != 2 ||
		plan.SplitDNS[0].Server != "100.100.100.100" ||
		plan.SplitDNS[1].Server != "100.100.100.101" {
		t.Fatalf("expected simultaneous Tailscale & EasyTier MagicDNS split, got: %+v", plan.SplitDNS)
	}
	// nip.io 等公共回环域名不得劫持到 localhost DNS，而 .test / .corp 必须走本机 DNS
	if slices.Contains(plan.LocalDNSDomain, "domain:nip.io") {
		t.Fatal("public rebind domain nip.io should not be forced to localhost DNS")
	}
	if !slices.Contains(plan.LocalDNSDomain, "domain:test") || !slices.Contains(plan.LocalDNSDomain, "domain:corp.acme.internal") {
		t.Fatalf("local dev domains missing from LocalDNSDomain: %v", plan.LocalDNSDomain)
	}

	bypass := WinINETBypass("localhost;127.*;<local>", plan)
	for _, want := range []string{"*.test", "*.ts.net", "*.et.net", "*.zt", "10.126.126.*", "11.22.*", "10.147.20.*", "26.10.20.*", "<local>"} {
		if !strings.Contains(bypass, want) {
			t.Fatalf("WinINET bypass missing %q: %s", want, bypass)
		}
	}
	if !strings.HasSuffix(bypass, ";<local>") {
		t.Fatalf("<local> should stay at the end of WinINET ProxyOverride: %s", bypass)
	}

	ps := EnvSnippet("powershell", "127.0.0.1", 2080, plan)
	if !strings.Contains(ps, "$env:NO_PROXY=") || !strings.Contains(ps, ".ts.net") || !strings.Contains(ps, "100.64.0.0/10") {
		t.Fatalf("unexpected PowerShell snippet: %s", ps)
	}
}

func TestDisabledConfigProducesEmptyPlan(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Enabled = false
	plan := Compile(cfg, nil)
	if len(plan.XrayDomains) != 0 || len(plan.XrayIPs) != 0 || len(plan.ProxyBypass) != 0 {
		t.Fatalf("disabled devnet emitted rules: %+v", plan)
	}
}

func TestLoopbackUnifiedlyControlsLocalhostAndWildcardLoopbackDomains(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Loopback = false
	planOff := Compile(cfg, nil)
	for _, d := range []string{"full:localhost", "domain:nip.io", "domain:sslip.io", "domain:lvh.me"} {
		if slices.Contains(planOff.XrayDomains, d) {
			t.Fatalf("disabled Loopback still emitted %q", d)
		}
	}

	cfg.Loopback = true
	planOn := Compile(cfg, nil)
	for _, d := range []string{"full:localhost", "domain:nip.io", "domain:sslip.io", "domain:lvh.me"} {
		if !slices.Contains(planOn.XrayDomains, d) {
			t.Fatalf("enabled Loopback missing %q", d)
		}
	}
	if slices.Contains(planOn.LocalDNSDomain, "domain:nip.io") {
		t.Fatal("public wildcard loopback domain nip.io must stay on upstream DNS, not localhost DNS")
	}
}

func TestProbeLocalAndRouteTableRunCleanly(t *testing.T) {
	for _, sample := range []struct {
		name string
		want string
	}{
		{"astral", "easytier"},
		{"astral Tunnel", "easytier"},
		{"easytier0", "easytier"},
		{"Tailscale", "tailscale"},
		{"ZeroTier One [8056c2e21c000001]", "zerotier"},
		{"Wintun Userspace Tunnel", "vpn"},
	} {
		if got := classifyInterfaceName(sample.name); got != sample.want {
			t.Fatalf("classifyInterfaceName(%q) = %q, want %q", sample.name, got, sample.want)
		}
	}
	custom := CustomInterfacesFromExtras([]string{"iface:my-et0", ".lan"})
	if len(custom) != 1 || custom[0] != "my-et0" {
		t.Fatalf("CustomInterfacesFromExtras = %v", custom)
	}
	// 验证在本机真实网卡和 Windows/Linux 路由表上调用不会崩溃或产生非法 CIDR
	detected := ProbeLocal(custom...)
	for _, n := range detected {
		t.Logf("detected: kind=%s iface=%q cidrs=%v routes=%v dns=%s", n.Kind, n.Interface, n.CIDRs, n.RouteCIDRs, n.DNS)
		if n.Interface == "" || len(n.CIDRs) == 0 {
			t.Fatalf("invalid detected network: %+v", n)
		}
	}
}
