package settings

import (
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app"
	"github.com/sbgayhub/vray/internal/ui/widget"
)

// PageHooks 汇集设置页面需要宿主提供的动作。
type PageHooks struct {
	Win               *mygo.Window
	DataRoot          *DataRoot
	OpenConfigPreview func()
	Update            func(c *ui.Context, snap app.Snapshot)
	About             func(c *ui.Context, snap app.Snapshot)
}

// Cancel 丢弃未保存的编辑，并清除最近一次保存结果。
func (f *Draft) Cancel(snap app.Snapshot) {
	f.Reload(snap)
	f.Result = ""
}

// Page 绘制清爽无编号的分页签设置页面。
func (f *Draft) Page(c *ui.Context, snap app.Snapshot, svc *app.Service, scroll *widget.Scroller, sidebarWidth float32, hooks PageHooks) {
	t := c.Theme()
	if f.Tab == "" {
		f.Tab = "general"
	}
	if (f.Tab == "devnet" || strings.TrimSpace(f.Search) != "") && f.NeedsProbe() {
		f.ProbeDevNet(svc)
	}

	w, _ := c.Size()
	searchW := float32(224)
	tabPad := float32(9)
	if w < 1080 {
		searchW = 160
		tabPad = 6
	}
	ui.Column(c).FillWidth().Grow(1).Basis(0).MinHeight(0).Gap(12).Children(func() {
		ui.Row(c).FillWidth().Shrink(0).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Row(c).MinHeight(32).Gap(2).Padding(2).Radius(9).AlignItems(ui.Center).
				Background(t.Background.Alpha(0.55)).Border(1, t.Border).Wrap().Children(func() {
				for _, tab := range []struct{ id, label string }{
					{"general", "常规与代理"},
					{"stealth", "抗审查"},
					{"dns", "DNS 与内核"},
					{"devnet", "开发者网络"},
					{"telemetry", "观测与测速"},
					{"storage", "存储与自检"},
					{"about", "更新与关于"},
				} {
					active := strings.TrimSpace(f.Search) == "" && f.Tab == tab.id
					bg, ink := ui.Transparent, t.TextMuted
					if active {
						bg, ink = t.Surface, t.Text
					}
					btn := ui.ButtonBase(c).Label("设置分类 "+tab.label).Height(26).Padding(0, tabPad).
						Radius(7).Background(bg)
					if btn.Hovered() && !active {
						btn.Background(t.SurfaceHover)
					}
					btn.Children(func() {
						txt := ui.Text(c, widget.Tr(c, tab.label)).FontSize(11).SingleLine().TextColor(ink)
						if active {
							txt.Bold()
						}
					})
					if btn.Clicked() {
						f.Tab = tab.id
						f.Search = ""
					}
				}
			})
			ui.Spacer(c)
			ui.Box(c).Width(searchW).Children(func() {
				widget.SearchInput(c, "搜索设置", &f.Search, "搜索设置（如 EasyTier / 端口）")
			})
		})

		scrollKey := "settings-tab:" + f.Tab
		if q := strings.TrimSpace(f.Search); q != "" {
			scrollKey = "settings-search"
		}
		scroll.Keyed(c, scrollKey).Grow(1).Basis(0).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Gap(14).Padding(0, 0, 8, 0).Children(func() {
				shown := 0

				if f.ShowCard("general", "连接 代理模式 系统代理 仅代理 TUN WFP MTU 路由表 本地端口 2080 HTTP SOCKS5 断线后自动重连") {
					shown++
					f.ProxySection(c, sidebarWidth)
				}
				if f.ShowCard("general", "窗口 桌面窗口与开机启动 关闭窗口时留在托盘继续运行 开机时自动启动") {
					shown++
					f.WindowSection(c)
				}
				if f.ShowCard("general", "局域网共享 LAN 0.0.0.0 认证 账号 密码") {
					shown++
					f.LANSection(c, snap, svc)
				}
				if f.ShowCard("stealth", "抗审查 伪装 UA User-Agent Sec-CH-UA WAF uTLS random android Fragment 分片 ECH finalmask UDP Noise 钉扎") {
					shown++
					f.StealthSection(c)
				}
				if f.ShowCard("dns", "DNS 内核调优 FakeDNS DoH domainStrategy queryStrategy expectIPs expectedIPs serveStale Hosts 嗅探 routeOnly QUIC Mux XUDP TFO MPTCP HappyEyeballs") {
					shown++
					f.DNSSection(c)
				}
				if f.ShowCard("devnet", "开发者网络直连放行 Tailscale EasyTier Astral ZeroTier Docker WSL VPN NO_PROXY 内网 局域网 MagicDNS") {
					shown++
					f.DevNetSection(c, svc, sidebarWidth)
				}
				if f.ShowCard("telemetry", "实时连接追踪与出口情报 进程 追踪应用 PID ipapi.is IP 信息查询 密钥") {
					shown++
					f.TelemetrySection(c, snap, svc)
				}
				if f.ShowCard("telemetry", "延迟测试 定时自动测速 自动测速间隔 分钟 最近10次 诊断 日志级别 连通性探测地址 204 并行数量 单节点超时 毫秒") {
					shown++
					f.ProbeAndLogSection(c, sidebarWidth)
				}
				if f.ShowCard("storage", "数据目录 存储 迁移 便携 portable VRAY_DATA vray.json") {
					shown++
					hooks.DataRoot.Section(c, snap, svc, hooks.Win, &f.PathCopiedUntil)
				}
				if f.ShowCard("storage", "环境自检 运行自检 平台 geoip geosite 端口 wintun") {
					shown++
					f.SelfCheck(c, snap, svc, sidebarWidth)
				}
				if f.ShowCard("storage", "配置预览 Xray config.json 脱敏 备份 恢复 导出 导入") {
					shown++
					f.BackupSection(c, svc, hooks.OpenConfigPreview)
				}
				if f.ShowCard("about", "软件更新 自动检查更新 版本 发布") {
					shown++
					hooks.Update(c, snap)
				}
				if f.ShowCard("about", "故障诊断与法律条款 免责声明与使用协议 诊断包 GitHub Xray") {
					shown++
					hooks.About(c, snap)
				}

				if shown == 0 {
					widget.EmptyState(c, "没有匹配的设置项", "换个搜索词试试，或点击上方分类页签浏览全部设置。")
				}
			})
		})
	})
}
