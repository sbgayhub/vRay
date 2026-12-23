package settings

import (
	"strings"
	"time"

	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/stealth"
	"github.com/sbgayhub/vray/internal/store"
	"github.com/sbgayhub/vray/internal/ui/widget"
)

func (f *Draft) StealthSection(c *ui.Context) {
	t := c.Theme()
	safe, issues := stealth.AuditGatewayRisk(f.stealth)

	Card(c, "shield", "浏览器请求头伪装", func() {
		if safe {
			widget.Badge(c, "通过 WAF 校验", t.Success)
		} else {
			widget.Badge(c, "存在风控特征", t.Warning)
		}
	}, func() {
		ui.Text(c, widget.Tr(c, "统一替换 Go 默认的 Go-http-client 指纹，为订阅抓取、测速与 HTTP 传输注入完整桌面浏览器请求头。")).
			FontSize(11.5).TextColor(t.TextMuted).MaxLines(2)
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
			for _, preset := range stealth.Presets() {
				opts := []widget.ButtonOption{}
				if f.stealth.UAPreset == preset.ID {
					opts = append(opts, widget.Tinted())
				}
				if widget.Button(c, preset.Label, opts...).Label("UA 预设 " + preset.ID).Height(28).FontSize(11).Clicked() {
					f.stealth.UAPreset = preset.ID
					if f.stealth.SyncUTLS && preset.UTLS != "" {
						f.stealth.UTLS = preset.UTLS
					}
				}
			}
		})

		if f.stealth.UAPreset == "custom" {
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				ui.Text(c, widget.Tr(c, "自定义 User-Agent")).FontSize(11.5).TextColor(t.TextMuted)
				ui.TextInput(c, &f.stealth.CustomUA).Label("自定义 UA").FillWidth().Height(32).
					Placeholder("Mozilla/5.0 (Windows NT 10.0; Win64; x64) ...")
			})
		}

		ui.Divider(c)
		ToggleRow(c, "自动补齐 Sec-CH-UA 与浏览器标准请求头", "随 User-Agent 同步发送 Sec-CH-UA、Accept-Language、Sec-Fetch-*，避免只改 UA 被网关识别。", &f.stealth.AlignHeaders)

		ui.Column(c).FillWidth().Gap(6).Children(func() {
			ui.Text(c, widget.Tr(c, "生效作用域")).FontSize(11.5).Bold().TextColor(t.TextMuted)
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
					ui.Checkbox(c, &next, widget.Tr(c, sc.label))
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
			ui.Text(c, widget.Tr(c, "实时 HTTP/2 请求头与 TLS 伪装快照")).Bold().FontSize(12)
			ui.Spacer(c)
			copyLabel := "复制快照"
			if c.Now().Before(f.headerCopiedUntil) {
				copyLabel = "已复制"
			}
			if widget.Button(c, copyLabel, widget.WithIcon(lucide.Copy())).Height(26).FontSize(11).Clicked() {
				c.WriteClipboard(snapshotText)
				f.headerCopiedUntil = c.Now().Add(2 * time.Second)
			}
		})
		ui.Box(c).FillWidth().Padding(10, 12).Radius(9).Background(t.Background.Alpha(0.65)).Border(1, t.Border).Children(func() {
			ui.Text(c, snapshotText).FontSize(10.5).FontFeatures("tnum").MaxLines(12)
		})
	})

	Card(c, "lock", "TLS 指纹、分片、ECH 与 UDP 噪声", func() {
		widget.Badge(c, "uTLS: "+stealth.ResolveUTLS(f.stealth), widget.AccentForeground(t))
	}, func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, widget.Tr(c, "全局 uTLS 指纹")).FontSize(12).TextColor(t.TextMuted)
			for _, fp := range stealth.SupportedFingerprints() {
				opts := []widget.ButtonOption{}
				if f.stealth.UTLS == fp {
					opts = append(opts, widget.Tinted())
				}
				if widget.Button(c, fp, opts...).Label("uTLS " + fp).Height(26).FontSize(11).Clicked() {
					f.stealth.UTLS = fp
				}
			}
		})
		ToggleRow(c, "uTLS 指纹自动与浏览器 UA 对齐", "切换浏览器 UA 预设时自动同步对应 uTLS ClientHello 指纹。", &f.stealth.SyncUTLS)
		ui.Divider(c)
		ToggleRow(c, "启用 TLS ClientHello 分片（finalmask fragment）", "对 TCP TLS/REALITY 首包进行分片拆包发送，缓解 SNI 阻断与深度包检测。", &f.stealth.TLSFragment)
		if f.stealth.TLSFragment {
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Column(c).Width(120).Gap(4).Children(func() {
					ui.Text(c, widget.Tr(c, "分片模式")).FontSize(11).TextColor(t.TextMuted)
					ui.TextInput(c, &f.stealth.FragMode).Label("分片模式").FillWidth().Height(30).Placeholder("tlshello")
				})
				ui.Column(c).Width(120).Gap(4).Children(func() {
					ui.Text(c, widget.Tr(c, "分片长度")).FontSize(11).TextColor(t.TextMuted)
					ui.TextInput(c, &f.stealth.FragLen).Label("分片长度").FillWidth().Height(30).Placeholder("10-30")
				})
				ui.Column(c).Width(120).Gap(4).Children(func() {
					ui.Text(c, widget.Tr(c, "发送间隔 (ms)")).FontSize(11).TextColor(t.TextMuted)
					ui.TextInput(c, &f.stealth.FragInterval).Label("分片间隔").FillWidth().Height(30).Placeholder("10-20")
				})
			})
		}
		ui.Divider(c)
		ToggleRow(c, "启用 Encrypted Client Hello (ECH)", "加密 TLS 握手中的 SNI 字段（需节点或上游域名发布 HTTPS/ECH 记录）。", &f.stealth.ECHEnabled)
		if f.stealth.ECHEnabled {
			ui.TextInput(c, &f.stealth.ECHDoH).Label("ECH DoH 查询源").FillWidth().Height(32).
				Placeholder("https://dns.alidns.com/dns-query")
		}
		ui.Divider(c)
		ToggleRow(c, "禁用标准库 TLS 预握手钉扎", "避免连接前使用标准 Go crypto/tls 预探测自签证书，防止暴露非浏览器 TLS 指纹。", &f.stealth.NoStdTLSProbe)
		ui.Divider(c)
		ToggleRow(c, "启用 UDP 噪声注入（finalmask noise）", "在 QUIC / Hysteria2 / WireGuard 等 UDP 传输前发送随机混淆包，降低 UDP QoS 特征。", &f.stealth.UDPNoise)
		if f.stealth.UDPNoise {
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
				for _, nt := range []string{"rand", "str", "base64"} {
					opts := []widget.ButtonOption{}
					if f.stealth.NoiseType == nt {
						opts = append(opts, widget.Tinted())
					}
					if widget.Button(c, nt, opts...).Label("Noise 类型 " + nt).Height(26).FontSize(11).Clicked() {
						f.stealth.NoiseType = nt
					}
				}
				ui.TextInput(c, &f.stealth.NoisePacket).Label("Noise 包长或载荷").Width(160).Height(30).Placeholder("16-64")
			})
		}
	})
}
