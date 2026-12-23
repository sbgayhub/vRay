package settings

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app"
	"github.com/sbgayhub/vray/internal/ui/widget"
)

func (f *Draft) ProxySection(c *ui.Context, sidebarWidth float32) {
	t := c.Theme()
	w, _ := c.Size()
	Card(c, "network", "代理接管与本地监听", func() {
		widget.Badge(c, "127.0.0.1 : "+strings.TrimSpace(f.Port), t.TextMuted)
	}, func() {
		ui.Text(c, widget.Tr(c, "代理模式")).Bold().FontSize(12).TextColor(t.TextMuted)
		modes := []struct{ value, title, desc string }{
			{"system-proxy", "系统代理", "启动本地混合端口并自动配置操作系统代理，支持 PAC 备份与异常退出恢复。"},
			{"local-proxy", "仅代理", "仅监听本地 HTTP / SOCKS5 入口供浏览器扩展或终端工具接入，不改系统设置、不开 TUN。"},
			{"tun", "TUN", "创建虚拟网卡透明接管全局应用流量，需要管理员权限与 wintun 支持。"},
		}
		drawCard := func(m struct{ value, title, desc string }) {
			chosen := f.Mode == m.value
			bg, border := t.Background.Alpha(0.45), t.Border
			if chosen {
				bg, border = t.Accent.Alpha(0.13), t.Accent
			}
			card := ui.ButtonBase(c).Label(m.title).Grow(1).Basis(0).Padding(12, 13).
				Radius(11).Background(bg).Border(1, border).Checked(chosen)
			if card.Hovered() && !chosen {
				card.Background(t.SurfaceHover)
			}
			card.Children(func() {
				ui.Column(c).FillWidth().Gap(6).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
						ui.Text(c, widget.Tr(c, m.title)).Bold().FontSize(13).SingleLine()
						ui.Spacer(c)
						radioBg, radioBorder := ui.Transparent, t.TextMuted
						if chosen {
							radioBg, radioBorder = t.Accent, t.Accent
						}
						ui.Box(c).Size(15, 15).Radius(7.5).Center().Background(radioBg).Border(1.5, radioBorder).Children(func() {
							if chosen {
								ui.Box(c).Size(5, 5).Radius(2.5).Background(ui.RGB(255, 255, 255))
							}
						})
					})
					ui.Text(c, widget.Tr(c, m.desc)).FontSize(11).TextColor(t.TextMuted).MaxLines(3)
				})
			})
			if card.Clicked() {
				f.Mode = m.value
			}
		}
		if w-sidebarWidth >= 660 {
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Stretch).Children(func() {
				for _, m := range modes {
					drawCard(m)
				}
			})
		} else {
			ui.Column(c).FillWidth().Gap(8).Children(func() {
				for _, m := range modes {
					drawCard(m)
				}
			})
		}
		f.tunSubpanel(c)

		ui.Divider(c)
		ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Column(c).Grow(1).Basis(220).Gap(3).Children(func() {
				ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
					ui.Text(c, widget.Tr(c, "本地端口")).Bold().FontSize(13)
					widget.Badge(c, "HTTP + SOCKS5", t.TextMuted)
				})
				ui.Text(c, widget.Tr(c, "系统代理与仅代理模式共用的本地回环端口（1–65535，默认 2080）。")).FontSize(11.5).TextColor(t.TextMuted)
				if prob := f.PortProblem(); prob != "" {
					ui.Text(c, widget.Tr(c, prob)).FontSize(11).TextColor(t.Danger)
				}
			})
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "127.0.0.1 :").FontSize(12).FontFeatures("tnum").TextColor(t.TextMuted)
				ui.TextInput(c, &f.Port).Label("本地端口").Width(96).Height(32).Placeholder("2080")
			})
		})

		ui.Divider(c)
		ToggleRow(c, "断线后自动重连", "网络切换或设备休眠唤醒导致连接中断时自动尝试重连。", &f.autoRecon)
	})
}

func (f *Draft) WindowSection(c *ui.Context) {
	Card(c, "house", "桌面窗口与开机启动", nil, func() {
		ToggleRow(c, "关闭窗口时留在托盘继续运行", "点击窗口关闭按钮仅隐藏界面而不断开代理连接；可通过托盘菜单退出。", &f.CloseTray)
		ui.Divider(c)
		ToggleRow(c, "开机时自动启动", "登录系统后静默驻留系统托盘，不自动弹出主窗口打断工作。", &f.openLogin)
	})
}

func (f *Draft) tunSubpanel(c *ui.Context) {
	t := c.Theme()
	if f.Mode != "tun" {
		return
	}
	ui.Divider(c)
	ui.Column(c).FillWidth().Padding(12, 14).Radius(10).Gap(10).
		Background(t.Background.Alpha(0.45)).Border(1, t.Border.Alpha(0.8)).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, widget.Tr(c, "TUN 虚拟网卡与防泄漏参数")).Bold().FontSize(12.5)
			ui.Spacer(c)
			wfpLabel, wfpInk := "WFP 未开启", t.TextMuted
			if f.tun.WFPBlockLeak {
				wfpLabel, wfpInk = "WFP 防泄漏已开", t.Success
			}
			widget.Badge(c, fmt.Sprintf("%s · MTU %d", widget.Tr(c, wfpLabel), max(1280, f.tun.MTU)), wfpInk)
		})
		ToggleRow(c, "Windows WFP 防流量泄漏", "启用 Xray 26.x autoSystemWfpBlockLeak，拦截绕过 TUN 的系统 DNS 与非局域网直连泄漏。", &f.tun.WFPBlockLeak)
		ui.Divider(c)
		ToggleRow(c, "自动接管系统 DNS 到 TUN 网关", "启用 autoSystemDnsToGateway，减少本地 ISP DNS 抢答导致的污染与分流错位。", &f.tun.AutoDNS)
		ui.Divider(c)
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, widget.Tr(c, "网卡 MTU")).FontSize(12).TextColor(t.TextMuted)
			for _, mtu := range []int{1280, 1500, 9000} {
				opts := []widget.ButtonOption{}
				if f.tun.MTU == mtu {
					opts = append(opts, widget.Tinted())
				}
				if widget.Button(c, strconv.Itoa(mtu), opts...).Label(fmt.Sprintf("TUN MTU %d", mtu)).Height(26).FontSize(11).Clicked() {
					f.tun.MTU = mtu
				}
			}
			ui.Spacer(c)
			ui.Text(c, widget.Tr(c, "系统路由表")).FontSize(12).TextColor(t.TextMuted)
			for _, rt := range []struct{ id, label string }{
				{"default", "双栈默认"},
				{"ipv4-only", "仅 IPv4"},
				{"custom", "手动管理"},
			} {
				opts := []widget.ButtonOption{}
				if f.tun.RouteTable == rt.id {
					opts = append(opts, widget.Tinted())
				}
				if widget.Button(c, rt.label, opts...).Label("TUN 路由表 " + rt.label).Height(26).FontSize(11).Clicked() {
					f.tun.RouteTable = rt.id
				}
			}
		})
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, widget.Tr(c, "物理出站网卡")).FontSize(12).TextColor(t.TextMuted)
			for _, iface := range []struct{ id, label string }{
				{"auto", "自动探测 (auto)"},
				{"off", "关闭自动绑定"},
			} {
				opts := []widget.ButtonOption{}
				if f.tun.OutInterface == iface.id {
					opts = append(opts, widget.Tinted())
				}
				if widget.Button(c, iface.label, opts...).Label("TUN 网卡 " + iface.label).Height(26).FontSize(11).Clicked() {
					f.tun.OutInterface = iface.id
				}
			}
		})
	})
}

func (f *Draft) LANSection(c *ui.Context, snap app.Snapshot, svc *app.Service) {
	t := c.Theme()
	Card(c, "wifi", "局域网共享与接入认证", func() {
		if f.allowLAN {
			widget.Badge(c, "已监听 0.0.0.0", t.Success)
		} else {
			widget.Badge(c, "仅本机回环", t.TextMuted)
		}
	}, func() {
		ToggleRow(c, "允许局域网设备接入", "将混合代理监听从 127.0.0.1 切换为 0.0.0.0，供手机、主机或同网段设备共享代理。", &f.allowLAN)
		if !f.allowLAN {
			return
		}
		ui.Divider(c)
		ToggleRow(c, "开启局域网账号密码认证", "要求同网段接入客户端携带用户名与密码（密码存入系统凭据库，不落明文配置）。", &f.lanAuth)
		if f.lanAuth {
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Column(c).Width(180).Gap(4).Children(func() {
					ui.Text(c, widget.Tr(c, "认证用户名")).FontSize(11.5).TextColor(t.TextMuted)
					ui.TextInput(c, &f.lanUser).Label("局域网认证用户名").FillWidth().Height(32).Placeholder("vray-lan")
				})
				ui.Column(c).Grow(1).Basis(220).Gap(4).Children(func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, widget.Tr(c, "认证密码")).FontSize(11.5).TextColor(t.TextMuted)
						if snap.Settings.LANPassConfigured {
							widget.Badge(c, "已保存密码", t.Success)
						}
					})
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						ui.TextInput(c, &f.lanPassInput).Password().Label("局域网认证密码").Grow(1).Height(32).Placeholder(widget.Tr(c, "输入新密码…"))
						saveOpts := []widget.ButtonOption{widget.WithIcon(lucide.Save())}
						if strings.TrimSpace(f.lanPassInput) == "" {
							saveOpts = append(saveOpts, widget.Disabled())
						}
						if widget.Button(c, "保存密码", saveOpts...).Height(32).Clicked() {
							if err := svc.SaveLANPassword(f.lanPassInput); err != nil {
								f.lanPassMsg = err.Error()
							} else {
								f.lanPassInput = ""
								f.lanPassMsg = widget.Tr(c, "局域网密码已保存")
							}
						}
						if snap.Settings.LANPassConfigured {
							if widget.Button(c, "清除密码", widget.Danger(), widget.WithIcon(lucide.Trash2())).Height(32).Clicked() {
								if err := svc.SaveLANPassword(""); err != nil {
									f.lanPassMsg = err.Error()
								} else {
									f.lanPassMsg = widget.Tr(c, "局域网密码已清除")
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

		port := strings.TrimSpace(f.Port)
		if port == "" {
			port = "2080"
		}
		previewAddr := fmt.Sprintf("http://0.0.0.0:%s", port)
		if f.lanAuth && strings.TrimSpace(f.lanUser) != "" {
			previewAddr = fmt.Sprintf("http://%s:<password>@0.0.0.0:%s", strings.TrimSpace(f.lanUser), port)
		}
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, widget.Tr(c, "局域网接入格式：")+previewAddr).FontSize(11.5).FontFeatures("tnum").TextColor(t.TextMuted).Grow(1)
			copyLabel := "复制地址"
			if c.Now().Before(f.lanCopiedUntil) {
				copyLabel = "已复制"
			}
			if widget.Button(c, copyLabel, widget.WithIcon(lucide.Copy())).Height(26).FontSize(11).Clicked() {
				c.WriteClipboard(previewAddr)
				f.lanCopiedUntil = c.Now().Add(2 * time.Second)
			}
		})
	})
}
