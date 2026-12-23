package settings

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app"
	"github.com/sbgayhub/vray/internal/devnet"
	"github.com/sbgayhub/vray/internal/ui/widget"
)

func (f *Draft) ProbeDevNet(svc *app.Service) {
	if f.devNetProbing {
		return
	}
	f.devNetProbing = true
	extras := append([]string(nil), f.devNet.Extras...)
	ch := make(chan []devnet.DetectedNetwork, 1)
	f.devNetProbeCh = ch
	state := svc.State()
	go func() {
		customNICs := devnet.CustomInterfacesFromExtras(extras)
		ch <- devnet.ProbeLocal(customNICs...)
		state.Update(func(*app.Snapshot) {})
	}()
}

func (f *Draft) DevNetSection(c *ui.Context, svc *app.Service, sidebarWidth float32) {
	t := c.Theme()
	w, _ := c.Size()

	activeCount := 0
	for _, on := range []bool{
		f.devNet.Loopback, f.devNet.LAN, f.devNet.DevTLD, f.devNet.Containers,
		f.devNet.Mesh, f.devNet.EasyTier, f.devNet.ZeroTier, f.devNet.VPN,
	} {
		if on {
			activeCount++
		}
	}

	Card(c, "git-branch", "开发者网络直连放行", func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if f.devNet.Enabled {
				widget.Badge(c, fmt.Sprintf(widget.Tr(c, "已启用 · %d 项场景生效"), activeCount), t.Success)
			} else {
				widget.Badge(c, "已关闭", t.TextMuted)
			}
			if widget.Toggle(c, "启用开发者网络直连放行", f.devNet.Enabled, false) {
				f.devNet.Enabled = !f.devNet.Enabled
			}
		})
	}, func() {
		ui.Text(c, widget.Tr(c, "开启系统代理、TUN 或全局出站模式后，自动保护本地开发服务器、Docker / K8s 容器、局域网主机、Tailscale / EasyTier / ZeroTier 异地组网与公司 VPN 走原有路径直连，且内网域名不经海外 DoH 解析。显式指向代理的自定义规则优先。")).
			FontSize(11.5).TextColor(t.TextMuted).MaxLines(3)
		ui.Row(c).FillWidth().Gap(6).Wrap().Children(func() {
			for _, path := range []struct{ tag, text string }{
				{"路径 A", "系统代理绕过列表"},
				{"路径 B", "终端与 IDE NO_PROXY"},
				{"路径 C", "Xray 规则与全局直连叠加层"},
				{"路径 D", "内网与 MagicDNS 本机 DNS 分流"},
			} {
				ui.Row(c).Padding(3, 8).Radius(5).Gap(5).AlignItems(ui.Center).
					Background(t.Background.Alpha(0.55)).Border(1, t.Border.Alpha(0.75)).Children(func() {
					ui.Text(c, widget.Tr(c, path.tag)).Bold().FontSize(10.5).TextColor(t.TextMuted)
					ui.Text(c, widget.Tr(c, path.text)).FontSize(10.5).SingleLine()
				})
			}
		})
	})

	Card(c, "globe", "本机实时推导的组网与专网接口", func() {
		label := "重新探测接口"
		opts := []widget.ButtonOption{widget.WithIcon(lucide.RefreshCw())}
		if f.devNetProbing {
			label = "探测中…"
			opts = append(opts, widget.Disabled())
		}
		if widget.Button(c, label, opts...).Height(26).FontSize(11).Clicked() {
			f.ProbeDevNet(svc)
		}
	}, func() {
		if len(f.devNetDetected) == 0 {
			msg := "当前未检测到活动的 Tailscale / EasyTier (Astral) / ZeroTier / 容器或 VPN 虚拟网卡；启动组网软件后点击右上角即可自动推导。"
			if f.devNetProbing {
				msg = "正在扫描本机活动网卡与系统路由表…"
			}
			ui.Text(c, widget.Tr(c, msg)).FontSize(11.5).TextColor(t.TextMuted).MaxLines(2)
			return
		}
		ui.Column(c).FillWidth().Gap(8).Children(func() {
			for _, det := range f.devNetDetected {
				ui.Row(c).FillWidth().Padding(9, 12).Radius(10).Gap(10).AlignItems(ui.Center).
					Background(t.Background.Alpha(0.45)).Border(1, t.Border.Alpha(0.75)).Children(func() {
					ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
						ui.Row(c).Gap(7).AlignItems(ui.Center).Wrap().Children(func() {
							ui.Text(c, devNetKindLabel(c, det.Kind)).Bold().FontSize(12)
							widget.Badge(c, det.Interface, widget.AccentForeground(t))
						})
						cidrs := strings.Join(det.CIDRs, " · ")
						if len(det.RouteCIDRs) > 0 {
							cidrs += " + " + widget.Tr(c, "路由 ") + strings.Join(det.RouteCIDRs, ", ")
						}
						ui.Text(c, cidrs).FontSize(11).FontFeatures("tnum").TextColor(t.TextMuted).MaxLines(2)
					})
					if det.DNS != "" {
						widget.Badge(c, "DNS "+det.DNS, t.Success)
					} else {
						widget.Badge(c, "直连放行", t.Success)
					}
				})
			}
		})
	})

	type scenarioItem struct {
		title, badge, desc, tags string
		flag                     *bool
	}
	scenarios := []scenarioItem{
		{"本机回环与泛解析", "", "本机开发端口及解析至 127.0.0.1 的公共回环泛域名直通本机", "localhost · 127.0.0.0/8 · ::1 · nip.io · sslip.io · lvh.me", &f.devNet.Loopback},
		{"局域网与内网域名", "", "私网地址与内网后缀直连，并交由本机 DNS 解析", "192.168.0.0/16 · 10.0.0.0/8 · .local · .lan · .corp", &f.devNet.LAN},
		{"本地开发专用后缀", "", "兼容 Valet / Caddy / dnsmasq，不含 .dev 等公网域", ".test · .example · .invalid", &f.devNet.DevTLD},
		{"容器与集群环境", "", "Docker Desktop、WSL2 网桥与本地 K8s 服务域名", "host.docker.internal · .docker · .svc · .cluster.local", &f.devNet.Containers},
		{"Tailscale / Headscale", "自动探测", "CGNAT 网段与子网路由直连，MagicDNS 分流至 100.100.100.100", "100.64.0.0/10 · fd7a:115c:a1e0::/48 · *.ts.net", &f.devNet.Mesh},
		{"EasyTier / Astral 异地组网", "自动识别自定义网段", "自动识别 easytier 与 Astral 虚拟网卡及子网代理路由，*.et.net 分流至 100.100.100.101", "自动推导自定义网段 + 子网代理 · *.et.net", &f.devNet.EasyTier},
		{"ZeroTier 异地组网", "自动识别自定义网段", "从 ZeroTier / zt* 网卡与路由表自动提取 Central 自定义网段及 Managed Routes", "自动推导自定义网段 + 托管路由 · *.zt", &f.devNet.ZeroTier},
		{"企业 VPN 与其他专网", "自动探测", "自动识别活跃 WireGuard / NetBird / Nebula / OpenVPN 非默认路由专网子网", "自动推导隧道网卡路由", &f.devNet.VPN},
	}

	Card(c, "layers", "放行场景目录", func() {
		ui.Text(c, widget.Tr(c, "EasyTier / Astral / ZeroTier 自定义网段由网卡和路由表自动推导，无需手填")).FontSize(10.5).TextColor(t.TextMuted)
	}, func() {
		cols := 1
		if w-sidebarWidth >= 660 {
			cols = 2
		}
		ui.Grid(c).Columns(cols).Gap(10).FillWidth().Children(func() {
			for idx := range scenarios {
				sc := scenarios[idx]
				on := f.devNet.Enabled && *sc.flag
				tile := ui.Row(c).Label("放行场景卡片 "+sc.title).FillWidth().MinWidth(0).
					Padding(11, 13).Radius(11).Gap(10).AlignItems(ui.Start).
					Background(t.Background.Alpha(0.45)).Border(1, t.Border.Alpha(0.8))
				if !on {
					tile.Opacity(0.62)
				}
				tile.Children(func() {
					ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(4).Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
							ui.Text(c, widget.Tr(c, sc.title)).Bold().FontSize(12.5)
							if sc.badge != "" {
								widget.Badge(c, sc.badge, widget.AccentForeground(t))
							}
						})
						ui.Text(c, widget.Tr(c, sc.desc)).FontSize(11).TextColor(t.TextMuted).MaxLines(2)
						ui.Text(c, sc.tags).FontSize(10).FontFeatures("tnum").TextColor(t.TextMuted).SingleLine()
					})
					if widget.Toggle(c, "切换放行场景 "+sc.title, *sc.flag, false) {
						*sc.flag = !*sc.flag
						if *sc.flag && !f.devNet.Enabled {
							f.devNet.Enabled = true
						}
					}
				})
			}
		})
	})

	Card(c, "scroll-text", "补充放行项与终端环境变量", nil, func() {
		ui.Text(c, widget.Tr(c, "本机装有虚拟网卡时无需在此手填网段；仅当使用 EasyTier --no-tun 无网卡模式、旁路由组网，或改了非标网卡名（填 iface:网卡名）时在此补充。")).
			FontSize(11).TextColor(t.TextMuted).MaxLines(2)
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c, &f.devNetExtraInput).Label("补充放行项").Grow(1).Height(32).
				Placeholder(widget.Tr(c, "输入旁路由网段（如 10.126.126.0/24）、内网后缀（.corp.cn）或自定义网卡（iface:my-et0）"))
			opts := []widget.ButtonOption{widget.Primary(), widget.WithIcon(lucide.Plus())}
			if strings.TrimSpace(f.devNetExtraInput) == "" {
				opts = append(opts, widget.Disabled())
			}
			if widget.Button(c, "添加放行项", opts...).Height(32).Clicked() {
				val := strings.TrimSpace(f.devNetExtraInput)
				if val != "" && !slices.Contains(f.devNet.Extras, val) {
					f.devNet.Extras = append(f.devNet.Extras, val)
					if strings.HasPrefix(strings.ToLower(val), "iface:") || strings.HasPrefix(strings.ToLower(val), "nic:") {
						f.ProbeDevNet(svc)
					}
				}
				f.devNetExtraInput = ""
			}
		})
		if len(f.devNet.Extras) > 0 {
			ui.Row(c).FillWidth().Gap(6).Wrap().Children(func() {
				removeAt := -1
				for i, item := range f.devNet.Extras {
					idx := i
					ui.Row(c).Padding(3, 8).Radius(6).Gap(6).AlignItems(ui.Center).
						Background(t.Background.Alpha(0.55)).Border(1, t.Border).Children(func() {
						ui.Text(c, item).FontSize(11).FontFeatures("tnum")
						if widget.IconButton(c, widget.Action{
							Label: "移除放行项 " + item, Glyph: "x", Hint: "移除此放行项",
						}) {
							removeAt = idx
						}
					})
				}
				if removeAt >= 0 {
					f.devNet.Extras = slices.Delete(f.devNet.Extras, removeAt, removeAt+1)
				}
			})
		}

		ui.Divider(c)
		port, err := strconv.Atoi(strings.TrimSpace(f.Port))
		if err != nil || port <= 0 || port > 65535 {
			port = 2080
		}
		plan := devnet.Compile(f.devNet, f.devNetDetected)
		snippet := devnet.EnvSnippet(f.devNetShell, "127.0.0.1", port, plan)
		copied := c.Now().Before(f.envCopiedUntil)

		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, widget.Tr(c, "终端与 CLI 代理环境变量（自动附带完整 NO_PROXY）")).Bold().FontSize(12.5)
			ui.Spacer(c)
			ui.Row(c).Height(28).Gap(2).Padding(2).Radius(7).AlignItems(ui.Center).
				Background(t.Background.Alpha(0.55)).Border(1, t.Border).Children(func() {
				for _, sh := range []struct{ id, label string }{
					{"powershell", "PowerShell"},
					{"bash", "Bash / Zsh"},
					{"cmd", "CMD"},
				} {
					active := f.devNetShell == sh.id
					bg, ink := ui.Transparent, t.TextMuted
					if active {
						bg, ink = t.Surface, t.Text
					}
					b := ui.ButtonBase(c).Label("切换终端类型 "+sh.label).Height(22).Padding(0, 8).Radius(5).Background(bg)
					b.Children(func() {
						txt := ui.Text(c, sh.label).FontSize(10.5).SingleLine().TextColor(ink)
						if active {
							txt.Bold()
						}
					})
					if b.Clicked() {
						f.devNetShell = sh.id
					}
				}
			})
			copyLabel := "复制命令"
			copyIcon := lucide.Copy()
			if copied {
				copyLabel = "已复制"
				copyIcon = lucide.Check()
			}
			if widget.Button(c, copyLabel, widget.Tinted(), widget.WithIcon(copyIcon)).Height(28).FontSize(11).Clicked() {
				c.WriteClipboard(snippet)
				f.envCopiedUntil = c.Now().Add(2 * time.Second)
			}
		})
		ui.Box(c).FillWidth().Padding(10, 12).Radius(9).Background(t.Background.Alpha(0.65)).Border(1, t.Border).Children(func() {
			ui.Text(c, snippet).FontSize(11).FontFeatures("tnum").MaxLines(4)
		})
	})
}

func devNetKindLabel(c *ui.Context, kind string) string {
	switch kind {
	case "tailscale":
		return widget.Tr(c, "Tailscale 组网")
	case "easytier":
		return widget.Tr(c, "EasyTier / Astral 组网")
	case "zerotier":
		return widget.Tr(c, "ZeroTier 组网")
	case "container":
		return widget.Tr(c, "容器与 WSL2 网桥")
	case "vpn":
		return widget.Tr(c, "企业专网 VPN")
	default:
		return widget.Tr(c, "自定义专网网卡")
	}
}

func (f *Draft) NeedsProbe() bool { return !f.devNetProbed && !f.devNetProbing }
