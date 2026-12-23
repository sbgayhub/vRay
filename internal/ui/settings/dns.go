package settings

import (
	"slices"
	"strings"

	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/store"
	"github.com/sbgayhub/vray/internal/ui/widget"
)

func (f *Draft) DNSSection(c *ui.Context) {
	t := c.Theme()

	Card(c, "globe", "DNS 分流与防泄漏策略", func() {
		widget.Badge(c, f.dns.Mode+" · "+f.dns.QueryStrategy, widget.AccentForeground(t))
	}, func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, widget.Tr(c, "DNS 模式")).FontSize(12).TextColor(t.TextMuted)
			for _, m := range []struct{ id, label string }{
				{"smart", "智能国内外分流"},
				{"fakedns", "FakeDNS 极速模式"},
				{"remote", "纯远端防泄漏"},
			} {
				opts := []widget.ButtonOption{}
				if f.dns.Mode == m.id {
					opts = append(opts, widget.Tinted())
				}
				if widget.Button(c, m.label, opts...).Label("DNS 模式 " + m.id).Height(28).FontSize(11).Clicked() {
					f.dns.Mode = m.id
				}
			}
		})

		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, widget.Tr(c, "路由域名策略")).FontSize(12).TextColor(t.TextMuted)
			for _, ds := range []string{"AsIs", "IPIfNonMatch", "IPOnDemand"} {
				opts := []widget.ButtonOption{}
				if f.dns.DomainStrategy == ds {
					opts = append(opts, widget.Tinted())
				}
				if widget.Button(c, ds, opts...).Label("DomainStrategy " + ds).Height(26).FontSize(11).Clicked() {
					f.dns.DomainStrategy = ds
				}
			}
		})

		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, widget.Tr(c, "地址族查询策略")).FontSize(12).TextColor(t.TextMuted)
			for _, qs := range []string{"UseIP", "UseIPv4", "UseIPv6", "UseSystem"} {
				opts := []widget.ButtonOption{}
				if f.dns.QueryStrategy == qs {
					opts = append(opts, widget.Tinted())
				}
				if widget.Button(c, qs, opts...).Label("QueryStrategy " + qs).Height(26).FontSize(11).Clicked() {
					f.dns.QueryStrategy = qs
				}
			}
		})

		ui.Row(c).FillWidth().Gap(12).Wrap().Children(func() {
			ui.Column(c).Grow(1).Basis(240).Gap(4).Children(func() {
				ui.Text(c, widget.Tr(c, "国内 DoH / DNS 上游")).FontSize(11.5).TextColor(t.TextMuted)
				ui.TextInput(c, &f.dns.DomesticDNS).Label("国内 DNS").FillWidth().Height(32).Placeholder("https://223.5.5.5/dns-query")
			})
			ui.Column(c).Grow(1).Basis(240).Gap(4).Children(func() {
				ui.Text(c, widget.Tr(c, "海外 DoH / DNS 上游")).FontSize(11.5).TextColor(t.TextMuted)
				ui.TextInput(c, &f.dns.RemoteDNS).Label("海外 DNS").FillWidth().Height(32).Placeholder("https://1.1.1.1/dns-query")
			})
		})

		ui.Divider(c)
		ToggleRow(c, "并行竞速查询（enableParallelQuery）", "同时向上游 DNS 并发请求并采纳最快合法响应，缩短首包解析延迟。", &f.dns.EnableParallelQuery)
		ui.Divider(c)
		ToggleRow(c, "国内解析期望 IP 校验（expectIPs: geoip:cn）", "当国内 DNS 返回海外污染 IP 时自动丢弃并回落到海外加密上游。", &f.dns.ExpectIPs)
		ui.Divider(c)
		ToggleRow(c, "允许返回过期缓存并后台刷新（serveStale）", "网络抖动或上游短暂超时时优先返回旧缓存并异步刷新。", &f.dns.ServeStale)

		ui.Divider(c)
		ui.Text(c, widget.Tr(c, "静态 DNS Hosts 映射")).Bold().FontSize(12)
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			ui.TextInput(c, &f.hostDomainInput).Label("静态主机域名").Grow(1).Basis(180).Height(30).Placeholder("api.internal.local")
			ui.TextInput(c, &f.hostIPInput).Label("静态主机 IP").Width(160).Height(30).Placeholder("127.0.0.1")
			addOpts := []widget.ButtonOption{widget.WithIcon(lucide.Plus())}
			if strings.TrimSpace(f.hostDomainInput) == "" || strings.TrimSpace(f.hostIPInput) == "" {
				addOpts = append(addOpts, widget.Disabled())
			}
			if widget.Button(c, "添加映射", addOpts...).Height(30).Clicked() {
				dom := strings.TrimSpace(f.hostDomainInput)
				ip := strings.TrimSpace(f.hostIPInput)
				if dom != "" && ip != "" {
					f.dns.Hosts = append(f.dns.Hosts, store.StaticHost{Domain: dom, IP: ip})
					f.hostDomainInput, f.hostIPInput = "", ""
				}
			}
		})
		if len(f.dns.Hosts) > 0 {
			removeIdx := -1
			ui.Column(c).FillWidth().Gap(5).Children(func() {
				for i, h := range f.dns.Hosts {
					idx := i
					ui.Row(c).FillWidth().Padding(5, 10).Radius(7).Gap(8).AlignItems(ui.Center).
						Background(t.Background.Alpha(0.5)).Border(1, t.Border.Alpha(0.75)).Children(func() {
						ui.Text(c, h.Domain+" → "+h.IP).FontSize(11.5).FontFeatures("tnum").Grow(1)
						if widget.IconButton(c, widget.Action{Label: "移除静态 Hosts " + h.Domain, Glyph: "x", Hint: "移除"}) {
							removeIdx = idx
						}
					})
				}
			})
			if removeIdx >= 0 {
				f.dns.Hosts = slices.Delete(f.dns.Hosts, removeIdx, removeIdx+1)
			}
		}
	})

	Card(c, "sliders-horizontal", "嗅探、QUIC、多路复用与 Socket 调优", nil, func() {
		ToggleRow(c, "嗅探结果仅用于路由分流（routeOnly）", "保持原始目标 IP 不改写，仅用探测域名匹配路由规则，兼容部分严格校验连接。", &f.dns.RouteOnly)
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c, &f.sniffExcludeInput).Label("嗅探排除域名").Grow(1).Height(30).
				Placeholder(widget.Tr(c, "添加嗅探排除域名（如 push.apple.com）"))
			opts := []widget.ButtonOption{widget.WithIcon(lucide.Plus())}
			if strings.TrimSpace(f.sniffExcludeInput) == "" {
				opts = append(opts, widget.Disabled())
			}
			if widget.Button(c, "加入排除", opts...).Height(30).Clicked() {
				val := strings.TrimSpace(f.sniffExcludeInput)
				if val != "" && !slices.Contains(f.dns.SniffExcluded, val) {
					f.dns.SniffExcluded = append(f.dns.SniffExcluded, val)
				}
				f.sniffExcludeInput = ""
			}
		})
		if len(f.dns.SniffExcluded) > 0 {
			removeIdx := -1
			ui.Row(c).FillWidth().Gap(6).Wrap().Children(func() {
				for i, dom := range f.dns.SniffExcluded {
					idx := i
					ui.Row(c).Padding(3, 8).Radius(6).Gap(5).AlignItems(ui.Center).
						Background(t.Background.Alpha(0.55)).Border(1, t.Border).Children(func() {
						ui.Text(c, dom).FontSize(11).FontFeatures("tnum")
						if widget.IconButton(c, widget.Action{Label: "移除嗅探排除 " + dom, Glyph: "x", Hint: "移除"}) {
							removeIdx = idx
						}
					})
				}
			})
			if removeIdx >= 0 {
				f.dns.SniffExcluded = slices.Delete(f.dns.SniffExcluded, removeIdx, removeIdx+1)
			}
		}

		ui.Divider(c)
		ToggleRow(c, "拦截 UDP 443 (QUIC) 强制回落 TCP", "阻止浏览器 HTTP/3 QUIC 直连或断流，提升分流稳定性与视频加载速度。", &f.dns.BlockQUIC)
		ui.Divider(c)
		ToggleRow(c, "启用 Mux.Cool 连接多路复用", "为 VLESS / VMess 复用底层 TCP 连接（XTLS-Vision 与 XHTTP 节点会自动跳过以防双重复用）。", &f.dns.MuxEnabled)
		if f.dns.MuxEnabled {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, widget.Tr(c, "单条连接最大并发子流")).FontSize(12).TextColor(t.TextMuted)
				ui.TextInput(c, &f.muxConcStr).Label("Mux 并发数").Width(88).Height(30).Placeholder("8")
			})
		}
		ui.Divider(c)
		ToggleRow(c, "启用 XUDP 多路复用", "针对 UDP 流量启用 XUDP 聚合，减少大量游戏或音视频小包的会话建连开销。", &f.dns.XUDPEnabled)
		if f.dns.XUDPEnabled {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Text(c, widget.Tr(c, "XUDP 最大并发")).FontSize(12).TextColor(t.TextMuted)
				ui.TextInput(c, &f.xudpConcStr).Label("XUDP 并发数").Width(88).Height(30).Placeholder("16")
				ui.Text(c, widget.Tr(c, "UDP 443 策略")).FontSize(12).TextColor(t.TextMuted)
				for _, act := range []string{"reject", "allow", "skip"} {
					opts := []widget.ButtonOption{}
					if f.dns.XUDPProxyUDP443 == act {
						opts = append(opts, widget.Tinted())
					}
					if widget.Button(c, act, opts...).Label("XUDP443 " + act).Height(26).FontSize(11).Clicked() {
						f.dns.XUDPProxyUDP443 = act
					}
				}
			})
		}
		ui.Divider(c)
		ToggleRow(c, "TCP Fast Open", "启用 sockopt.tcpFastOpen 减少 TCP 三次握手延迟。", &f.dns.TCPFastOpen)
		ui.Divider(c)
		ToggleRow(c, "多路径 TCP (MPTCP)", "启用 sockopt.tcpMptcp，在多网卡环境下提升链路韧性。", &f.dns.TCPMPTCP)
		ui.Divider(c)
		ToggleRow(c, "Happy Eyeballs (RFC 8305)", "并发竞速 IPv4 / IPv6 双栈建连，减少某一路不通时的等待超时。", &f.dns.HappyEyeballs)
	})
}
