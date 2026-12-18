package ui

import (
	"net/netip"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/sbgayhub/vray/internal/app"
	"github.com/sbgayhub/vray/internal/devnet"
	"github.com/sbgayhub/vray/internal/store"
)

func (r *Root) geoRules(c *ui.Context, snap app.Snapshot) {
	t := c.Theme()
	panel(c, func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, tr(c, "Geo 规则库")).Bold()
			switch {
			case snap.GeoReady:
				pillBadge(c, "✓ 已就绪 (geoip / geosite)", t.Success)
			case snap.GeoState == "downloading":
				pillBadge(c, tr(c, "下载中 ")+bytesLabel(snap.GeoDone, snap.GeoTotal), accentForeground(t))
			default:
				pillBadge(c, "未下载", t.Warning)
			}
			ui.Spacer(c)
			if snap.GeoState != "downloading" {
				btnLabel := "检查更新规则库"
				if !snap.GeoReady {
					btnLabel = "下载规则库"
				}
				if textButton(c, btnLabel).Height(26).FontSize(11).Clicked() {
					r.svc.RetryGeo()
				}
			}
		})

		ui.Row(c).FillWidth().Padding(8, 11).Radius(10).Background(t.Background.Alpha(0.5)).
			Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, tr(c, "路由匹配顺序：")).Bold().FontSize(11).TextColor(t.Text)
			devBtn := ui.ButtonBase(c).Label("跳转开发者网络放行").
				Tooltip(tr(c, "点击前往设置页配置开发者网络直连放行")).
				Height(22).Padding(0, 7).Radius(5).Background(t.Success.Alpha(0.14))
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
			pillBadge(c, "3. 内置国内域名直连 (geosite:cn)", t.TextMuted)
			ui.Text(c, "→").FontSize(11).TextColor(t.TextMuted)
			pillBadge(c, "4. 未匹配流量走当前节点 / 策略", t.Success)
		})

		ui.Text(c, tr(c, "内置路由：局域网直连；规则库就绪后，国内域名直连。其余流量走当前节点。")).FontSize(11.5).TextColor(t.TextMuted)

		ui.Row(c).FillWidth().Gap(7).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, tr(c, "从模板快速新建：")).FontSize(11).TextColor(t.TextMuted)
			for _, preset := range []store.Rule{
				{Name: "广告拦截", Domains: []string{"geosite:category-ads-all"}, Outbound: "block", Enabled: true},
				{Name: "AI 与开发平台代理", Domains: []string{"geosite:openai", "domain:claude.ai", "domain:github.com"}, Outbound: "proxy", Enabled: true},
				{Name: "国内 IP 直连", IPs: []string{"geoip:cn"}, Outbound: "direct", Enabled: true},
				{Name: "流媒体解锁代理", Domains: []string{"geosite:netflix", "geosite:youtube"}, Outbound: "proxy", Enabled: true},
				{Name: "域名分组代理", Domains: []string{"geosite:geolocation-!cn"}, Outbound: "proxy", Enabled: true},
				{Name: "指定进程直连", Process: []string{"WeChat.exe", "steamwebhelper.exe"}, Outbound: "direct", Enabled: true},
			} {
				if textButton(c, preset.Name).Height(26).FontSize(11).Clicked() {
					r.ruleF.loadRule(preset)
				}
			}
		})

		ui.Divider(c)
		_, simLabel, simInk := r.simulateRouteTarget(c, snap)
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, tr(c, "路由模拟测试：")).Bold().FontSize(11.5).TextColor(t.TextMuted)
			ui.Box(c).Width(250).Children(func() {
				searchInput(c, "路由模拟目标", &r.ruleSimTarget, "输入域名、IP 或进程名验证分流去向")
			})
			for _, sample := range []struct{ label, target string }{
				{"EasyTier IP", "10.144.144.8"},
				{"claude.ai", "api.claude.ai"},
				{"localhost", "localhost"},
			} {
				if textButton(c, sample.label).Height(25).FontSize(10.5).Clicked() {
					r.ruleSimTarget = sample.target
				}
			}
			ui.Text(c, simLabel).FontSize(11.5).TextColor(simInk).Grow(1).SingleLine().Tooltip(simLabel)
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
			ob := tr(c, outboundLabel(rule.Outbound))
			color := accentForeground(t)
			if rule.Outbound == "direct" {
				color = t.Success
			} else if rule.Outbound == "block" {
				color = t.Danger
			}
			return rule.ID, tr(c, "命中自定义规则 #") + intString(idx+1) + "「" + rule.Name + "」→ " + ob, color
		}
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
		return "", tr(c, "命中第 3 层：内置国内直连 (geosite:cn) → 直连"), t.Success
	}
	return "", tr(c, "命中第 4 层：默认出站 → 走当前节点 / 策略"), accentForeground(t)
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
