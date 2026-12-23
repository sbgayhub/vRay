package settings

import (
	"strings"

	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/ELY-Open-Source/CrychicUI/form"
	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app"
	"github.com/sbgayhub/vray/internal/ui/widget"
)

func (f *Draft) TelemetrySection(c *ui.Context, snap app.Snapshot, svc *app.Service) {
	t := c.Theme()
	Card(c, "activity", "实时连接追踪与出口情报", nil, func() {
		ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
				ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
					ui.Text(c, widget.Tr(c, "追踪实时连接所属应用 / 进程")).Bold().FontSize(13)
					widget.Badge(c, "默认关闭", t.TextMuted)
				})
				ui.Text(c, widget.Tr(c, "开启后在「连接」页实时解析本机套接字对应的进程名、PID 与可执行路径，支持按应用筛选及一键生成进程规则；关闭时无系统表查询开销。")).
					FontSize(11.5).TextColor(t.TextMuted).MaxLines(3)
			})
			if widget.Toggle(c, "追踪实时连接所属应用", f.TrackProcesses, false) {
				f.TrackProcesses = !f.TrackProcesses
			}
		})

		ui.Divider(c)
		ui.Column(c).FillWidth().Gap(8).Children(func() {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, widget.Tr(c, "出口 IP 查询密钥 (ipapi.is)")).Bold().FontSize(13)
				if snap.Settings.LookupKeyConfigured {
					widget.Badge(c, "已配置", t.Success)
				}
			})
			ui.Text(c, widget.Tr(c, "可选：配置密钥可获取完整网络类型（住宅 / 原生 ISP / 数据中心）与信誉评分；不填写时使用匿名查询并支持 ipwho.is 回退。")).
				FontSize(11.5).TextColor(t.TextMuted).MaxLines(2)
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				ui.TextInput(c, &f.lookupKey).Password().Width(240).Height(32).Label("IP 查询密钥").Placeholder(widget.Tr(c, "输入密钥更新…"))
				opts := []widget.ButtonOption{widget.WithIcon(lucide.Save())}
				if strings.TrimSpace(f.lookupKey) == "" {
					opts = append(opts, widget.Disabled())
				}
				if widget.Button(c, "保存查询密钥", opts...).Height(32).Clicked() {
					svc.SaveIPLookupKey(f.lookupKey)
					f.lookupKey = ""
				}
				if snap.Settings.LookupKeyConfigured {
					if widget.Button(c, "移除密钥", widget.Danger(), widget.WithIcon(lucide.Trash2())).Height(32).Clicked() {
						svc.SaveIPLookupKey("")
					}
				}
			})
			if snap.Problem != nil && snap.Problem.Code == "IP_KEY_ERROR" {
				ui.Text(c, snap.Problem.Message).FontSize(12).TextColor(t.Danger)
			}
		})
	})
}

func (f *Draft) ProbeAndLogSection(c *ui.Context, sidebarWidth float32) {
	t := c.Theme()
	w, _ := c.Size()
	Card(c, "gauge", "延迟测试与内核日志", nil, func() {
		ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
				ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
					ui.Text(c, widget.Tr(c, "定时自动测试所有节点延迟")).Bold().FontSize(13)
					widget.Badge(c, "默认 5 分钟", widget.AccentForeground(t))
				})
				ui.Text(c, widget.Tr(c, "按设定间隔在后台自动测量全部节点延迟：普通协议测 TCP 端口建连耗时，Hysteria2 测经节点请求探测地址的代理延迟 (HTTP TTFB)，并更新「最近 10 次」迷你图。")).
					FontSize(11.5).TextColor(t.TextMuted).MaxLines(2)
			})
			if widget.Toggle(c, "定时自动测试所有节点延迟", f.AutoLatency, false) {
				f.AutoLatency = !f.AutoLatency
			}
		})

		cols := 1
		if w-sidebarWidth >= 680 {
			cols = 3
		}
		ui.Grid(c).Columns(cols).Gap(14).FillWidth().Children(func() {
			ui.Box(c).FillWidth().MinWidth(0).Children(func() {
				form.FieldGroup(c, widget.Tr(c, "自动测速间隔（分钟）"), form.FieldGroupOptions{
					Help:  widget.Tr(c, "定时测速周期（1–1440 分钟，默认 5）"),
					Error: widget.Tr(c, f.LatencyIntervalProblem()),
				}, func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
						ui.TextInput(c, &f.LatencyIntervalMin).Label("自动测速间隔（分钟）").Width(88).Height(32).
							Placeholder("5").Disabled(!f.AutoLatency)
						for _, mins := range []string{"3", "5", "10", "30"} {
							opts := []widget.ButtonOption{}
							if strings.TrimSpace(f.LatencyIntervalMin) == mins {
								opts = append(opts, widget.Tinted())
							}
							if !f.AutoLatency {
								opts = append(opts, widget.Disabled())
							}
							if widget.Button(c, mins+"m", opts...).Label("测速间隔预设 "+mins+" 分钟").
								Height(26).Padding(0, 7).FontSize(10.5).Clicked() {
								f.LatencyIntervalMin = mins
							}
						}
					})
				})
			})
			ui.Box(c).FillWidth().MinWidth(0).Children(func() {
				form.FieldGroup(c, widget.Tr(c, "并行数量"), form.FieldGroupOptions{
					Help:  widget.Tr(c, "同时探测的节点数（1–64）"),
					Error: widget.Tr(c, f.LatencyConcurrencyProblem()),
				}, func() {
					ui.TextInput(c, &f.LatencyConcurrency).Label("并行数量").Width(120).Height(32).Placeholder("8")
				})
			})
			ui.Box(c).FillWidth().MinWidth(0).Children(func() {
				form.FieldGroup(c, widget.Tr(c, "单节点超时（毫秒）"), form.FieldGroupOptions{
					Help:  widget.Tr(c, "单个节点探测的最长等待时间（1–60000 毫秒）"),
					Error: widget.Tr(c, f.LatencyTimeoutProblem()),
				}, func() {
					ui.TextInput(c, &f.LatencyTimeoutMS).Label("单节点超时（毫秒）").Width(120).Height(32).Placeholder("5000")
				})
			})
		})

		ui.Divider(c)
		form.FieldGroup(c, widget.Tr(c, "连通性探测地址"), form.FieldGroupOptions{
			Help: widget.Tr(c, "供自动策略周期性检验代理链路可用性与往返延迟（HTTP 204）"),
		}, func() {
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				ui.TextInput(c, &f.ProbeURL).Label("连通性探测地址").FillWidth().Height(32)
				ui.Row(c).Gap(6).Wrap().Children(func() {
					for _, preset := range []struct{ name, url string }{
						{"Gstatic", "https://www.gstatic.com/generate_204"},
						{"Cloudflare", "https://cp.cloudflare.com/generate_204"},
						{"Apple", "http://www.apple.com/library/test/success.html"},
					} {
						if widget.Button(c, preset.name).Height(24).FontSize(10.5).Clicked() {
							f.ProbeURL = preset.url
						}
					}
				})
			})
		})

		ui.Divider(c)
		form.FieldGroup(c, widget.Tr(c, "日志级别"), form.FieldGroupOptions{
			Help: widget.Tr(c, "统一控制内核日志采集，保存后立即生效；日志页只能在此基础上进一步收窄筛选。"),
		}, func() {
			ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).Wrap().Children(func() {
				for _, level := range []string{"debug", "info", "warning", "error", "none"} {
					choiceButton(c, &f.LogLevel, level, logLevelName(level))
				}
			})
		})
	})
}

// logLevelName 返回日志级别的中文名称。
func logLevelName(level string) string {
	switch level {
	case "debug":
		return "调试"
	case "info":
		return "信息"
	case "warning":
		return "警告"
	case "error":
		return "错误"
	case "none":
		return "关闭"
	default:
		return level
	}
}
