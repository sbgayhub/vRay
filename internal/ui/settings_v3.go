package ui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app"
	"github.com/sbgayhub/vray/internal/stealth"
	"github.com/sbgayhub/vray/internal/store"
)

func (r *Root) settingsTunSubpanel(c *ui.Context) {
	t := c.Theme()
	f := &r.settingsF
	if f.mode != "tun" {
		return
	}
	ui.Divider(c)
	ui.Column(c).FillWidth().Padding(12, 14).Radius(10).Gap(10).
		Background(t.Background.Alpha(0.45)).Border(1, t.Border.Alpha(0.8)).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, tr(c, "TUN 虚拟网卡与防泄漏参数")).Bold().FontSize(12.5)
			ui.Spacer(c)
			wfpLabel, wfpInk := "WFP 未开启", t.TextMuted
			if f.tun.WFPBlockLeak {
				wfpLabel, wfpInk = "WFP 防泄漏已开", t.Success
			}
			pillBadge(c, fmt.Sprintf("%s · MTU %d", tr(c, wfpLabel), max(1280, f.tun.MTU)), wfpInk)
		})
		settingsToggleRow(c, "Windows WFP 防流量泄漏", "启用 Xray 26.x autoSystemWfpBlockLeak，拦截绕过 TUN 的系统 DNS 与非局域网直连泄漏。", &f.tun.WFPBlockLeak)
		ui.Divider(c)
		settingsToggleRow(c, "自动接管系统 DNS 到 TUN 网关", "启用 autoSystemDnsToGateway，减少本地 ISP DNS 抢答导致的污染与分流错位。", &f.tun.AutoDNS)
		ui.Divider(c)
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, tr(c, "网卡 MTU")).FontSize(12).TextColor(t.TextMuted)
			for _, mtu := range []int{1280, 1500, 9000} {
				opts := []buttonOption{}
				if f.tun.MTU == mtu {
					opts = append(opts, tinted())
				}
				if textButton(c, strconv.Itoa(mtu), opts...).Label(fmt.Sprintf("TUN MTU %d", mtu)).Height(26).FontSize(11).Clicked() {
					f.tun.MTU = mtu
				}
			}
			ui.Spacer(c)
			ui.Text(c, tr(c, "系统路由表")).FontSize(12).TextColor(t.TextMuted)
			for _, rt := range []struct{ id, label string }{
				{"default", "双栈默认"},
				{"ipv4-only", "仅 IPv4"},
				{"custom", "手动管理"},
			} {
				opts := []buttonOption{}
				if f.tun.RouteTable == rt.id {
					opts = append(opts, tinted())
				}
				if textButton(c, rt.label, opts...).Label("TUN 路由表 " + rt.label).Height(26).FontSize(11).Clicked() {
					f.tun.RouteTable = rt.id
				}
			}
		})
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, tr(c, "物理出站网卡")).FontSize(12).TextColor(t.TextMuted)
			for _, iface := range []struct{ id, label string }{
				{"auto", "自动探测 (auto)"},
				{"off", "关闭自动绑定"},
			} {
				opts := []buttonOption{}
				if f.tun.OutInterface == iface.id {
					opts = append(opts, tinted())
				}
				if textButton(c, iface.label, opts...).Label("TUN 网卡 " + iface.label).Height(26).FontSize(11).Clicked() {
					f.tun.OutInterface = iface.id
				}
			}
		})
	})
}

func (r *Root) settingsLANSection(c *ui.Context, snap app.Snapshot) {
	t := c.Theme()
	f := &r.settingsF
	settingsCard(c, "wifi", "局域网共享与接入认证", func() {
		if f.allowLAN {
			pillBadge(c, "已监听 0.0.0.0", t.Success)
		} else {
			pillBadge(c, "仅本机回环", t.TextMuted)
		}
	}, func() {
		settingsToggleRow(c, "允许局域网设备接入", "将混合代理监听从 127.0.0.1 切换为 0.0.0.0，供手机、主机或同网段设备共享代理。", &f.allowLAN)
		if !f.allowLAN {
			return
		}
		ui.Divider(c)
		settingsToggleRow(c, "开启局域网账号密码认证", "要求同网段接入客户端携带用户名与密码（密码存入系统凭据库，不落明文配置）。", &f.lanAuth)
		if f.lanAuth {
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Column(c).Width(180).Gap(4).Children(func() {
					ui.Text(c, tr(c, "认证用户名")).FontSize(11.5).TextColor(t.TextMuted)
					ui.TextInput(c, &f.lanUser).Label("局域网认证用户名").FillWidth().Height(32).Placeholder("vray-lan")
				})
				ui.Column(c).Grow(1).Basis(220).Gap(4).Children(func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, tr(c, "认证密码")).FontSize(11.5).TextColor(t.TextMuted)
						if snap.Settings.LANPassConfigured {
							pillBadge(c, "已保存密码", t.Success)
						}
					})
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						ui.TextInput(c, &f.lanPassInput).Password().Label("局域网认证密码").Grow(1).Height(32).Placeholder(tr(c, "输入新密码…"))
						saveOpts := []buttonOption{withIcon(lucide.Save())}
						if strings.TrimSpace(f.lanPassInput) == "" {
							saveOpts = append(saveOpts, disabled())
						}
						if textButton(c, "保存密码", saveOpts...).Height(32).Clicked() {
							if err := r.svc.SaveLANPassword(f.lanPassInput); err != nil {
								f.lanPassMsg = err.Error()
							} else {
								f.lanPassInput = ""
								f.lanPassMsg = tr(c, "局域网密码已保存")
							}
						}
						if snap.Settings.LANPassConfigured {
							if textButton(c, "清除密码", dangerous(), withIcon(lucide.Trash2())).Height(32).Clicked() {
								if err := r.svc.SaveLANPassword(""); err != nil {
									f.lanPassMsg = err.Error()
								} else {
									f.lanPassMsg = tr(c, "局域网密码已清除")
								}
							}
						}
					})
				})
			})
			if f.lanPassMsg != "" {
				ui.Text(c, f.lanPassMsg).FontSize(11.5).TextColor(t.TextMuted)
			}
		}

		port := strings.TrimSpace(f.port)
		if port == "" {
			port = "2080"
		}
		previewAddr := fmt.Sprintf("http://0.0.0.0:%s", port)
		if f.lanAuth && strings.TrimSpace(f.lanUser) != "" {
			previewAddr = fmt.Sprintf("http://%s:<password>@0.0.0.0:%s", strings.TrimSpace(f.lanUser), port)
		}
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, tr(c, "局域网接入格式：")+previewAddr).FontSize(11.5).FontFeatures("tnum").TextColor(t.TextMuted).Grow(1)
			copyLabel := "复制地址"
			if c.Now().Before(f.lanCopiedUntil) {
				copyLabel = "已复制"
			}
			if textButton(c, copyLabel, withIcon(lucide.Copy())).Height(26).FontSize(11).Clicked() {
				c.WriteClipboard(previewAddr)
				f.lanCopiedUntil = c.Now().Add(2 * time.Second)
			}
		})
	})
}

func (r *Root) settingsStealthSection(c *ui.Context, _ app.Snapshot) {
	t := c.Theme()
	f := &r.settingsF
	safe, issues := stealth.AuditGatewayRisk(f.stealth)

	settingsCard(c, "shield", "浏览器请求头伪装", func() {
		if safe {
			pillBadge(c, "通过 WAF 校验", t.Success)
		} else {
			pillBadge(c, "存在风控特征", t.Warning)
		}
	}, func() {
		ui.Text(c, tr(c, "统一替换 Go 默认的 Go-http-client 指纹，为订阅抓取、测速与 HTTP 传输注入完整桌面浏览器请求头。")).
			FontSize(11.5).TextColor(t.TextMuted).MaxLines(2)
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
			for _, preset := range stealth.Presets() {
				opts := []buttonOption{}
				if f.stealth.UAPreset == preset.ID {
					opts = append(opts, tinted())
				}
				if textButton(c, preset.Label, opts...).Label("UA 预设 " + preset.ID).Height(28).FontSize(11).Clicked() {
					f.stealth.UAPreset = preset.ID
					if f.stealth.SyncUTLS && preset.UTLS != "" {
						f.stealth.UTLS = preset.UTLS
					}
				}
			}
		})

		if f.stealth.UAPreset == "custom" {
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				ui.Text(c, tr(c, "自定义 User-Agent")).FontSize(11.5).TextColor(t.TextMuted)
				ui.TextInput(c, &f.stealth.CustomUA).Label("自定义 UA").FillWidth().Height(32).
					Placeholder("Mozilla/5.0 (Windows NT 10.0; Win64; x64) ...")
			})
		}

		ui.Divider(c)
		settingsToggleRow(c, "自动补齐 Sec-CH-UA 与浏览器标准请求头", "随 User-Agent 同步发送 Sec-CH-UA、Accept-Language、Sec-Fetch-*，避免只改 UA 被网关识别。", &f.stealth.AlignHeaders)

		ui.Column(c).FillWidth().Gap(6).Children(func() {
			ui.Text(c, tr(c, "生效作用域")).FontSize(11.5).Bold().TextColor(t.TextMuted)
			if f.stealth.Scopes == nil {
				f.stealth.Scopes = store.DefaultStealthConfig().Scopes
			}
			ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Center).Wrap().Children(func() {
				for _, sc := range []struct{ key, label string }{
					{"sub", "订阅拉取"},
					{"probe", "延迟探测"},
					{"speed", "下载测速"},
					{"exitip", "出口 IP 查询"},
					{"geo", "规则库下载"},
					{"transport", "传输层伪装"},
				} {
					checked := stealth.ScopeEnabled(f.stealth, sc.key)
					next := checked
					ui.Checkbox(c, &next, tr(c, sc.label))
					if next != checked {
						f.stealth.Scopes[sc.key] = next
					}
				}
			})
		})

		if !safe && len(issues) > 0 {
			ui.Box(c).FillWidth().Padding(8, 10).Radius(8).Background(t.Warning.Alpha(0.12)).Children(func() {
				ui.Text(c, strings.Join(issues, "；")).FontSize(11).TextColor(t.Warning).MaxLines(3)
			})
		}

		snapshotText := stealth.HeaderSnapshot(f.stealth, "")
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, tr(c, "实时 HTTP/2 请求头与 TLS 伪装快照")).Bold().FontSize(12)
			ui.Spacer(c)
			copyLabel := "复制快照"
			if c.Now().Before(f.headerCopiedUntil) {
				copyLabel = "已复制"
			}
			if textButton(c, copyLabel, withIcon(lucide.Copy())).Height(26).FontSize(11).Clicked() {
				c.WriteClipboard(snapshotText)
				f.headerCopiedUntil = c.Now().Add(2 * time.Second)
			}
		})
		ui.Box(c).FillWidth().Padding(10, 12).Radius(9).Background(t.Background.Alpha(0.65)).Border(1, t.Border).Children(func() {
			ui.Text(c, snapshotText).FontSize(10.5).FontFeatures("tnum").MaxLines(12)
		})
	})

	settingsCard(c, "lock", "TLS 指纹、分片、ECH 与 UDP 噪声", func() {
		pillBadge(c, "uTLS: "+stealth.ResolveUTLS(f.stealth), accentForeground(t))
	}, func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, tr(c, "全局 uTLS 指纹")).FontSize(12).TextColor(t.TextMuted)
			for _, fp := range []string{"chrome", "edge", "firefox", "safari", "ios", "randomized"} {
				opts := []buttonOption{}
				if f.stealth.UTLS == fp {
					opts = append(opts, tinted())
				}
				if textButton(c, fp, opts...).Label("uTLS " + fp).Height(26).FontSize(11).Clicked() {
					f.stealth.UTLS = fp
				}
			}
		})
		settingsToggleRow(c, "uTLS 指纹自动与浏览器 UA 对齐", "切换浏览器 UA 预设时自动同步对应 uTLS ClientHello 指纹。", &f.stealth.SyncUTLS)
		ui.Divider(c)
		settingsToggleRow(c, "启用 TLS ClientHello 分片（finalmask fragment）", "对 TCP TLS/REALITY 首包进行分片拆包发送，缓解 SNI 阻断与深度包检测。", &f.stealth.TLSFragment)
		if f.stealth.TLSFragment {
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Column(c).Width(120).Gap(4).Children(func() {
					ui.Text(c, tr(c, "分片模式")).FontSize(11).TextColor(t.TextMuted)
					ui.TextInput(c, &f.stealth.FragMode).Label("分片模式").FillWidth().Height(30).Placeholder("tlshello")
				})
				ui.Column(c).Width(120).Gap(4).Children(func() {
					ui.Text(c, tr(c, "分片长度")).FontSize(11).TextColor(t.TextMuted)
					ui.TextInput(c, &f.stealth.FragLen).Label("分片长度").FillWidth().Height(30).Placeholder("10-30")
				})
				ui.Column(c).Width(120).Gap(4).Children(func() {
					ui.Text(c, tr(c, "发送间隔 (ms)")).FontSize(11).TextColor(t.TextMuted)
					ui.TextInput(c, &f.stealth.FragInterval).Label("分片间隔").FillWidth().Height(30).Placeholder("10-20")
				})
			})
		}
		ui.Divider(c)
		settingsToggleRow(c, "启用 Encrypted Client Hello (ECH)", "加密 TLS 握手中的 SNI 字段（需节点或上游域名发布 HTTPS/ECH 记录）。", &f.stealth.ECHEnabled)
		if f.stealth.ECHEnabled {
			ui.TextInput(c, &f.stealth.ECHDoH).Label("ECH DoH 查询源").FillWidth().Height(32).
				Placeholder("https://dns.alidns.com/dns-query")
		}
		ui.Divider(c)
		settingsToggleRow(c, "禁用标准库 TLS 预握手钉扎", "避免连接前使用标准 Go crypto/tls 预探测自签证书，防止暴露非浏览器 TLS 指纹。", &f.stealth.NoStdTLSProbe)
		ui.Divider(c)
		settingsToggleRow(c, "启用 UDP 噪声注入（finalmask noise）", "在 QUIC / Hysteria2 / WireGuard 等 UDP 传输前发送随机混淆包，降低 UDP QoS 特征。", &f.stealth.UDPNoise)
		if f.stealth.UDPNoise {
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
				for _, nt := range []string{"rand", "str", "base64"} {
					opts := []buttonOption{}
					if f.stealth.NoiseType == nt {
						opts = append(opts, tinted())
					}
					if textButton(c, nt, opts...).Label("Noise 类型 " + nt).Height(26).FontSize(11).Clicked() {
						f.stealth.NoiseType = nt
					}
				}
				ui.TextInput(c, &f.stealth.NoisePacket).Label("Noise 包长或载荷").Width(160).Height(30).Placeholder("16-64")
			})
		}
	})
}

func (r *Root) settingsDNSSection(c *ui.Context) {
	t := c.Theme()
	f := &r.settingsF

	settingsCard(c, "globe", "DNS 分流与防泄漏策略", func() {
		pillBadge(c, f.dns.Mode+" · "+f.dns.QueryStrategy, accentForeground(t))
	}, func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, tr(c, "DNS 模式")).FontSize(12).TextColor(t.TextMuted)
			for _, m := range []struct{ id, label string }{
				{"smart", "智能国内外分流"},
				{"fakedns", "FakeDNS 极速模式"},
				{"remote", "纯远端防泄漏"},
			} {
				opts := []buttonOption{}
				if f.dns.Mode == m.id {
					opts = append(opts, tinted())
				}
				if textButton(c, m.label, opts...).Label("DNS 模式 " + m.id).Height(28).FontSize(11).Clicked() {
					f.dns.Mode = m.id
				}
			}
		})

		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, tr(c, "路由域名策略")).FontSize(12).TextColor(t.TextMuted)
			for _, ds := range []string{"AsIs", "IPIfNonMatch", "IPOnDemand"} {
				opts := []buttonOption{}
				if f.dns.DomainStrategy == ds {
					opts = append(opts, tinted())
				}
				if textButton(c, ds, opts...).Label("DomainStrategy " + ds).Height(26).FontSize(11).Clicked() {
					f.dns.DomainStrategy = ds
				}
			}
		})

		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, tr(c, "地址族查询策略")).FontSize(12).TextColor(t.TextMuted)
			for _, qs := range []string{"UseIP", "UseIPv4", "UseIPv6", "UseSystem"} {
				opts := []buttonOption{}
				if f.dns.QueryStrategy == qs {
					opts = append(opts, tinted())
				}
				if textButton(c, qs, opts...).Label("QueryStrategy " + qs).Height(26).FontSize(11).Clicked() {
					f.dns.QueryStrategy = qs
				}
			}
		})

		ui.Row(c).FillWidth().Gap(12).Wrap().Children(func() {
			ui.Column(c).Grow(1).Basis(240).Gap(4).Children(func() {
				ui.Text(c, tr(c, "国内 DoH / DNS 上游")).FontSize(11.5).TextColor(t.TextMuted)
				ui.TextInput(c, &f.dns.DomesticDNS).Label("国内 DNS").FillWidth().Height(32).Placeholder("https://223.5.5.5/dns-query")
			})
			ui.Column(c).Grow(1).Basis(240).Gap(4).Children(func() {
				ui.Text(c, tr(c, "海外 DoH / DNS 上游")).FontSize(11.5).TextColor(t.TextMuted)
				ui.TextInput(c, &f.dns.RemoteDNS).Label("海外 DNS").FillWidth().Height(32).Placeholder("https://1.1.1.1/dns-query")
			})
		})

		ui.Divider(c)
		settingsToggleRow(c, "并行竞速查询（enableParallelQuery）", "同时向上游 DNS 并发请求并采纳最快合法响应，缩短首包解析延迟。", &f.dns.EnableParallelQuery)
		ui.Divider(c)
		settingsToggleRow(c, "国内解析期望 IP 校验（expectIPs: geoip:cn）", "当国内 DNS 返回海外污染 IP 时自动丢弃并回落到海外加密上游。", &f.dns.ExpectIPs)
		ui.Divider(c)
		settingsToggleRow(c, "允许返回过期缓存并后台刷新（serveStale）", "网络抖动或上游短暂超时时优先返回旧缓存并异步刷新。", &f.dns.ServeStale)

		ui.Divider(c)
		ui.Text(c, tr(c, "静态 DNS Hosts 映射")).Bold().FontSize(12)
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			ui.TextInput(c, &f.hostDomainInput).Label("静态主机域名").Grow(1).Basis(180).Height(30).Placeholder("api.internal.local")
			ui.TextInput(c, &f.hostIPInput).Label("静态主机 IP").Width(160).Height(30).Placeholder("127.0.0.1")
			addOpts := []buttonOption{withIcon(lucide.Plus())}
			if strings.TrimSpace(f.hostDomainInput) == "" || strings.TrimSpace(f.hostIPInput) == "" {
				addOpts = append(addOpts, disabled())
			}
			if textButton(c, "添加映射", addOpts...).Height(30).Clicked() {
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
						if homeIconButton(c, homeActionOptions{label: "移除静态 Hosts " + h.Domain, glyph: "x", hint: "移除"}) {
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

	settingsCard(c, "sliders-horizontal", "嗅探、QUIC、多路复用与 Socket 调优", nil, func() {
		settingsToggleRow(c, "嗅探结果仅用于路由分流（routeOnly）", "保持原始目标 IP 不改写，仅用探测域名匹配路由规则，兼容部分严格校验连接。", &f.dns.RouteOnly)
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c, &f.sniffExcludeInput).Label("嗅探排除域名").Grow(1).Height(30).
				Placeholder(tr(c, "添加嗅探排除域名（如 push.apple.com）"))
			opts := []buttonOption{withIcon(lucide.Plus())}
			if strings.TrimSpace(f.sniffExcludeInput) == "" {
				opts = append(opts, disabled())
			}
			if textButton(c, "加入排除", opts...).Height(30).Clicked() {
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
						if homeIconButton(c, homeActionOptions{label: "移除嗅探排除 " + dom, glyph: "x", hint: "移除"}) {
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
		settingsToggleRow(c, "拦截 UDP 443 (QUIC) 强制回落 TCP", "阻止浏览器 HTTP/3 QUIC 直连或断流，提升分流稳定性与视频加载速度。", &f.dns.BlockQUIC)
		ui.Divider(c)
		settingsToggleRow(c, "启用 Mux.Cool 连接多路复用", "为 VLESS / VMess 复用底层 TCP 连接（XTLS-Vision 与 XHTTP 节点会自动跳过以防双重复用）。", &f.dns.MuxEnabled)
		if f.dns.MuxEnabled {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, tr(c, "单条连接最大并发子流")).FontSize(12).TextColor(t.TextMuted)
				ui.TextInput(c, &f.muxConcStr).Label("Mux 并发数").Width(88).Height(30).Placeholder("8")
			})
		}
		ui.Divider(c)
		settingsToggleRow(c, "启用 XUDP 多路复用", "针对 UDP 流量启用 XUDP 聚合，减少大量游戏或音视频小包的会话建连开销。", &f.dns.XUDPEnabled)
		if f.dns.XUDPEnabled {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Text(c, tr(c, "XUDP 最大并发")).FontSize(12).TextColor(t.TextMuted)
				ui.TextInput(c, &f.xudpConcStr).Label("XUDP 并发数").Width(88).Height(30).Placeholder("16")
				ui.Text(c, tr(c, "UDP 443 策略")).FontSize(12).TextColor(t.TextMuted)
				for _, act := range []string{"reject", "allow", "skip"} {
					opts := []buttonOption{}
					if f.dns.XUDPProxyUDP443 == act {
						opts = append(opts, tinted())
					}
					if textButton(c, act, opts...).Label("XUDP443 " + act).Height(26).FontSize(11).Clicked() {
						f.dns.XUDPProxyUDP443 = act
					}
				}
			})
		}
		ui.Divider(c)
		settingsToggleRow(c, "TCP Fast Open", "启用 sockopt.tcpFastOpen 减少 TCP 三次握手延迟。", &f.dns.TCPFastOpen)
		ui.Divider(c)
		settingsToggleRow(c, "多路径 TCP (MPTCP)", "启用 sockopt.tcpMptcp，在多网卡环境下提升链路韧性。", &f.dns.TCPMPTCP)
		ui.Divider(c)
		settingsToggleRow(c, "Happy Eyeballs (RFC 8305)", "并发竞速 IPv4 / IPv6 双栈建连，减少某一路不通时的等待超时。", &f.dns.HappyEyeballs)
	})
}

func (r *Root) settingsConfigAndBackupSection(c *ui.Context, _ app.Snapshot) {
	t := c.Theme()
	f := &r.settingsF

	settingsCard(c, "file-text", "实时内核配置预览 (Xray config.json)", nil, func() {
		ui.Text(c, tr(c, "即时查看当前节点、路由、DNS、TUN 与抗审查参数编译出的完整 Xray 配置；默认自动脱敏所有凭据，支持分段查看与复制。")).
			FontSize(11.5).TextColor(t.TextMuted).MaxLines(2)
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			if textButton(c, "查看生成配置", primary(), withIcon(lucide.FileText())).Height(30).Clicked() {
				r.openConfigPreview()
			}
		})
	})

	settingsCard(c, "archive", "配置备份与恢复", nil, func() {
		ui.Text(c, tr(c, "导出非机密配置（设置、规则、策略组、订阅与可选节点元数据；绝不含明文密码、UUID 或订阅地址），支持一键复制到剪贴板或粘贴 JSON 恢复。")).
			FontSize(11.5).TextColor(t.TextMuted).MaxLines(3)
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Checkbox(c, &f.backupIncludeProfiles, tr(c, "备份包含节点元数据（不含密钥）"))
			ui.Spacer(c)
			if textButton(c, "导出备份到剪贴板", primary(), withIcon(lucide.Copy())).Height(30).Clicked() {
				raw, err := r.svc.ExportBackup(f.backupIncludeProfiles)
				if err != nil {
					f.backupMsg = err.Error()
					f.backupErr = true
				} else {
					c.WriteClipboard(string(raw))
					f.backupText = string(raw)
					f.backupMsg = tr(c, "已将非机密配置备份复制到剪贴板")
					f.backupErr = false
				}
			}
			if textButton(c, "从剪贴板粘贴", withIcon(lucide.Clipboard())).Height(30).Clicked() {
				f.backupText = c.ReadClipboard()
			}
		})
		ui.TextArea(c, &f.backupText).Label("配置备份 JSON").FillWidth().Height(96).
			Placeholder(tr(c, "粘贴导出的 vRay 配置备份 JSON，点击下方按钮恢复…"))
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			opts := []buttonOption{withIcon(lucide.Download())}
			if strings.TrimSpace(f.backupText) == "" {
				opts = append(opts, disabled())
			}
			if textButton(c, "恢复此备份", opts...).Height(30).Clicked() {
				if err := r.svc.ImportBackup([]byte(f.backupText)); err != nil {
					f.backupMsg = err.Error()
					f.backupErr = true
				} else {
					f.backupMsg = tr(c, "配置备份已恢复")
					f.backupErr = false
					f.Reload(r.svc.State().Snapshot())
				}
			}
			if f.backupMsg != "" {
				ink := t.Success
				if f.backupErr {
					ink = t.Danger
				}
				ui.Text(c, f.backupMsg).FontSize(11.5).TextColor(ink).Grow(1)
			}
		})
	})
}
