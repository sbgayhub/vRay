package ui

import (
	"net/netip"
	"strings"

	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app"
	"github.com/sbgayhub/vray/internal/app/policy"
	"github.com/sbgayhub/vray/internal/devnet"
	"github.com/sbgayhub/vray/internal/store"
)

func (r *Root) geoRules(c *ui.Context, snap app.Snapshot) {
	t := c.Theme()
	panel(c, func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, lucide.Globe()).Size(15, 15).TextColor(accentForeground(t))
				ui.Text(c, tr(c, "Geo 规则库 (geoip.dat / geosite.dat)")).Bold().FontSize(13.5)
			})
			switch {
			case snap.GeoReady:
				pillBadge(c, "✓ 已就绪 · SHA-256 已校验", t.Success)
			case snap.GeoState == "downloading":
				pillBadge(c, tr(c, "下载中 ")+bytesLabel(snap.GeoDone, snap.GeoTotal), accentForeground(t))
			default:
				pillBadge(c, "未下载", t.Warning)
			}
			ui.Spacer(c)
			if snap.GeoState != "downloading" {
				btnLabel := "检查更新规则库"
				btnIcon := lucide.RefreshCw()
				if !snap.GeoReady {
					btnLabel = "下载规则库"
					btnIcon = lucide.Download()
				}
				if textButton(c, btnLabel, withIcon(btnIcon)).Height(27).FontSize(11).Clicked() {
					r.svc.RetryGeo()
				}
			}
		})

		ui.Row(c).FillWidth().Padding(8, 11).Radius(9).Background(t.Background.Alpha(0.5)).
			Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, tr(c, "路由匹配顺序：")).Bold().FontSize(11.5).TextColor(t.Text)
			devBtn := ui.ButtonBase(c).Label("跳转开发者网络放行").
				Tooltip(tr(c, "点击前往设置页配置开发者网络直连放行")).
				Height(20).Padding(0, 7).Radius(5).Background(t.Success.Alpha(0.14))
			if devBtn.Hovered() {
				devBtn.Background(t.Success.Alpha(0.22))
			}
			devBtn.Children(func() {
				label := "1. 开发者网络放行 (局域网直连 ↗)"
				if !snap.Settings.DevNet.Enabled {
					label = "1. 开发者网络放行 (已关闭 ↗)"
				}
				ui.Text(c, tr(c, label)).FontSize(10.5).Bold().SingleLine().TextColor(t.Success)
			})
			if devBtn.Clicked() {
				r.cur, r.route = PageSettings, pageRoutes[PageSettings].ID
				r.settingsF.tab = "devnet"
				r.settingsF.search = ""
			}
			ui.Text(c, "→").FontSize(11).TextColor(t.TextMuted)
			pillBadge(c, "2. 自定义规则 #1 ~ #N", accentForeground(t))
			ui.Text(c, "→").FontSize(11).TextColor(t.TextMuted)
			pillBadge(c, "3. 场景出口分流", accentForeground(t))
			ui.Text(c, "→").FontSize(11).TextColor(t.TextMuted)
			pillBadge(c, "4. 国内域名直连 (geosite:cn)", t.TextMuted)
			ui.Text(c, "→").FontSize(11).TextColor(t.TextMuted)
			pillBadge(c, "5. 其他流量默认出口", t.Success)
		})

		ui.Row(c).FillWidth().Gap(7).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, tr(c, "从 Geo 模板快速新建：")).FontSize(11.5).TextColor(t.TextMuted)
			for _, item := range []struct {
				svg  *ui.SVG
				rule store.Rule
			}{
				{lucide.ShieldBan(), store.Rule{Name: "广告拦截", Domains: []string{"geosite:category-ads-all"}, Outbound: "block", Enabled: true}},
				{lucide.Bot(), store.Rule{Name: "AI 与开发平台代理", Domains: []string{"geosite:openai", "domain:claude.ai", "domain:github.com"}, Outbound: "proxy", Enabled: true}},
				{lucide.Globe(), store.Rule{Name: "国内 IP 直连", IPs: []string{"geoip:cn"}, Outbound: "direct", Enabled: true}},
				{lucide.Film(), store.Rule{Name: "流媒体解锁代理", Domains: []string{"geosite:netflix", "geosite:youtube"}, Outbound: "proxy", Enabled: true}},
				{lucide.Layers(), store.Rule{Name: "域名分组代理", Domains: []string{"geosite:geolocation-!cn"}, Outbound: "proxy", Enabled: true}},
				{lucide.Laptop(), store.Rule{Name: "指定进程直连", Process: []string{"WeChat.exe", "steamwebhelper.exe"}, Outbound: "direct", Enabled: true}},
			} {
				if textButton(c, item.rule.Name, withIcon(item.svg)).Height(27).FontSize(11).Clicked() {
					r.ruleF.loadRule(item.rule)
				}
			}
		})

		// 路由去向模拟测试器：标签、输入框、示例按钮全部严格 28 DIP 等高居中对齐
		_, simLabel, simInk := r.simulateRouteTarget(c, snap)
		ui.Row(c).FillWidth().Padding(10, 0, 0, 0).Gap(8).AlignItems(ui.Center).Wrap().
			BorderWidth(1, 0, 0, 0).BorderColor(t.Border.Alpha(0.75)).Children(func() {
			ui.Row(c).Height(28).Gap(5).AlignItems(ui.Center).Shrink(0).Children(func() {
				ui.Icon(c, lucide.Search()).Size(13.5, 13.5).TextColor(t.TextMuted)
				ui.Text(c, tr(c, "路由模拟测试：")).Bold().FontSize(11.5).TextColor(t.TextMuted)
			})
			ui.Box(c).Width(276).Shrink(0).Children(func() {
				searchInput(c, "路由模拟目标", &r.ruleSimTarget, "输入域名、IP 或进程验证去向").
					Height(28).Radius(7).Background(t.Background.Alpha(0.45))
			})
			ui.Row(c).Height(28).Gap(5).AlignItems(ui.Center).Shrink(0).Children(func() {
				for _, sample := range []struct{ label, target string }{
					{"EasyTier IP", "10.144.144.8"},
					{"claude.ai", "api.claude.ai"},
					{"bilibili.com", "bilibili.com"},
				} {
					if textButton(c, sample.label).Height(28).Padding(0, 9).Radius(7).FontSize(11).Clicked() {
						r.ruleSimTarget = sample.target
					}
				}
			})
			ui.Row(c).Height(28).Grow(1).Basis(180).AlignItems(ui.Center).Children(func() {
				ui.Text(c, simLabel).FontSize(11.5).TextColor(simInk).SingleLine().Tooltip(simLabel)
			})
		})

		if !snap.GeoReady {
			ui.Text(c, tr(c, "规则库未就绪时，含 Geo 条件的整条规则暂不启用；普通规则仍可使用。")).FontSize(11).TextColor(t.Warning)
			if snap.GeoError != "" {
				ui.Text(c, snap.GeoError).FontSize(11).TextColor(t.Warning).MaxLines(2)
			}
		}
	}).Padding(16, 18).Gap(10).Border(1, t.Border)
}

func (r *Root) simulateRouteTarget(c *ui.Context, snap app.Snapshot) (hitRuleID string, summary string, ink ui.Color) {
	t := c.Theme()
	raw := strings.TrimSpace(r.ruleSimTarget)
	if raw == "" {
		return "", tr(c, "输入目标域名、IP 或进程即可实时查看命中的分流层级"), t.TextMuted
	}
	if snap.Settings.RoutingMode == "direct" {
		return "", tr(c, "全局直连模式 → 直接连接目标"), t.Success
	}
	lower := strings.ToLower(raw)
	parsedIP, err := netip.ParseAddr(lower)
	hasIP := err == nil

	for idx, rule := range snap.Rules {
		if !rule.Enabled || rule.Problem != "" {
			continue
		}
		if matchSimulatedRule(rule, lower, parsedIP, hasIP) {
			res := resolveOutboundSummary(c, snap, rule.Outbound, false)
			return rule.ID, tr(c, "命中自定义规则 #") + intString(idx+1) + "「" + rule.Name + "」→ " + res.Text, res.Ink
		}
	}

	if sceneSpec, sceneTarget, matchedScene := policy.MatchSceneTarget(snap.Settings.SceneRoutes, lower, parsedIP, hasIP); matchedScene {
		res := resolveOutboundSummary(c, snap, sceneTarget, false)
		return "", tr(c, "命中第 3 层：场景出口分流「") + tr(c, sceneSpec.Name) + "」→ " + res.Text, res.Ink
	}

	if snap.Settings.DevNet.Enabled {
		plan := devnet.Compile(snap.Settings.DevNet, nil)
		if hasIP {
			for _, item := range plan.XrayIPs {
				if pfx, err := netip.ParsePrefix(item); err == nil && pfx.Contains(parsedIP) {
					return "", tr(c, "命中第 1 层：开发者网络放行 (") + item + ") → " + tr(c, "直连"), t.Success
				}
			}
		} else {
			for _, dom := range plan.XrayDomains {
				if matchDomainExpr(dom, lower) {
					return "", tr(c, "命中第 1 层：开发者网络放行 (") + dom + ") → " + tr(c, "直连"), t.Success
				}
			}
		}
	}

	if snap.Settings.RoutingMode == "global" {
		return "", tr(c, "全局代理模式 → 走当前节点 / 策略出站"), accentForeground(t)
	}
	if !hasIP && (strings.HasSuffix(lower, ".cn") || strings.HasSuffix(lower, ".bilibili.com") || lower == "bilibili.com" || strings.HasSuffix(lower, ".qq.com") || strings.HasSuffix(lower, ".baidu.com")) && snap.GeoReady {
		return "", tr(c, "命中第 4 层：内置国内直连 (geosite:cn) → 直连"), t.Success
	}
	defRes := resolveOutboundSummary(c, snap, "proxy", false)
	return "", tr(c, "命中第 5 层：其他流量默认出口 → ") + defRes.Text, defRes.Ink
}

func matchSimulatedRule(rule app.RuleView, lower string, ip netip.Addr, hasIP bool) bool {
	for _, proc := range rule.Process {
		if strings.EqualFold(strings.TrimSpace(proc), lower) {
			return true
		}
	}
	if hasIP {
		for _, raw := range rule.IPs {
			if pfx, err := netip.ParsePrefix(strings.TrimSpace(raw)); err == nil && pfx.Contains(ip) {
				return true
			}
			if addr, err := netip.ParseAddr(strings.TrimSpace(raw)); err == nil && addr == ip {
				return true
			}
		}
	} else {
		for _, dom := range rule.Domains {
			if matchDomainExpr(dom, lower) {
				return true
			}
		}
	}
	return false
}

func matchDomainExpr(expr, host string) bool {
	expr = strings.ToLower(strings.TrimSpace(expr))
	switch {
	case strings.HasPrefix(expr, "full:"):
		return host == strings.TrimPrefix(expr, "full:")
	case strings.HasPrefix(expr, "keyword:"):
		return strings.Contains(host, strings.TrimPrefix(expr, "keyword:"))
	case strings.HasPrefix(expr, "domain:"):
		d := strings.TrimPrefix(expr, "domain:")
		return host == d || strings.HasSuffix(host, "."+d)
	case strings.HasPrefix(expr, "geosite:") || strings.HasPrefix(expr, "regexp:"):
		return false
	default:
		return host == expr || strings.HasSuffix(host, "."+expr)
	}
}

func intString(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
