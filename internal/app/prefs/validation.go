package prefs

import (
	"fmt"
	"reflect"
	"slices"

	"github.com/sbgayhub/vray/internal/store"
)

func IsZeroTun(t store.TunSettings) bool {
	return t == (store.TunSettings{})
}

func IsZeroStealth(c store.StealthConfig) bool {
	return c.UAPreset == "" && c.CustomUA == "" && !c.AlignHeaders && c.Scopes == nil &&
		c.UTLS == "" && !c.SyncUTLS && !c.TLSFragment && c.FragMode == "" &&
		c.FragLen == "" && c.FragInterval == "" && !c.ECHEnabled && c.ECHDoH == "" &&
		!c.NoStdTLSProbe && !c.UDPNoise && c.NoiseType == "" && c.NoisePacket == ""
}

func StealthEqual(a, b store.StealthConfig) bool {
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

func IsZeroDNS(c store.DNSKernelConfig) bool {
	return c.Mode == "" && c.DomainStrategy == "" && c.QueryStrategy == "" &&
		!c.EnableParallelQuery && c.DomesticDNS == "" && c.RemoteDNS == "" &&
		!c.ExpectIPs && !c.ServeStale && !c.RouteOnly &&
		c.SniffExcluded == nil && c.Hosts == nil && !c.BlockQUIC &&
		!c.MuxEnabled && c.MuxConcurrency == 0 && !c.XUDPEnabled &&
		c.XUDPConcurrency == 0 && c.XUDPProxyUDP443 == "" &&
		!c.TCPFastOpen && !c.TCPMPTCP && !c.HappyEyeballs
}

func DNSEqual(a, b store.DNSKernelConfig) bool {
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

func ValidateExtended(tun store.TunSettings, st store.StealthConfig, dnsCfg store.DNSKernelConfig) string {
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

func CoreChanged(prev, next store.Settings) bool {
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
	if !StealthEqual(prev.EffectiveStealth(), next.EffectiveStealth()) {
		return true
	}
	if !DNSEqual(prev.EffectiveDNS(), next.EffectiveDNS()) {
		return true
	}
	return false
}
