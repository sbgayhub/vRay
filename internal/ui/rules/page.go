package rules

import (
	"fmt"
	"net/netip"
	"strconv"
	"strings"

	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/ELY-Open-Source/CrychicUI/form"
	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app"
	"github.com/sbgayhub/vray/internal/app/policy"
	"github.com/sbgayhub/vray/internal/core/configgen"
	"github.com/sbgayhub/vray/internal/devnet"
	"github.com/sbgayhub/vray/internal/store"
	"github.com/sbgayhub/vray/internal/ui/widget"
)

// Page 收拢规则页、规则编辑弹窗与场景出口选择器的本地状态。
type Page struct {
	Form              Form
	Filter            string
	Search            string
	SimTarget         string
	ScenePickerOpen   bool
	ScenePickerID     string
	ScenePickerQuery  string
	ScenePickerAnchor ui.Element
}

// Host 汇集规则页需要宿主提供的滚动容器、弹窗与导航能力。
type Host struct {
	Scroll             *widget.Scroller
	SidebarWidth       float32
	RenderingPopup     bool
	PopupHeight        float32
	Modal              func(*ui.Context, string, *bool, func())
	Popover            func(*ui.Context, ui.Element, *bool, func())
	OpenDevNetSettings func()
	OpenPolicies       func()
	CloseOtherPopovers func()
	BytesLabel         func(done, total int64) string
}

// Form 是规则编辑器自身的状态，由根视图持有。
//
// 三个列表字段以每行一项的文本编辑：若改用标签控件，则需为配置中的
// 普通字符串数组维护逐项校验与删除状态。逐行文本如实表达了该结构，
// 并且能在输入时逐行校验。
type Form struct {
	Open bool

	ID       string
	Name     string
	Domains  string
	IPs      string
	Sources  string
	Ports    string
	Process  string
	TCP      bool
	UDP      bool
	Outbound string
	Enabled  bool

	// Problems 每帧重新计算，字段修正后错误会立即消失。
	Problems []configgen.RuleProblem
}

// LoadRule 从已存储的规则填充表单。
func (f *Form) LoadRule(r store.Rule) {
	f.ID = r.ID
	f.Name = r.Name
	f.Domains = strings.Join(r.Domains, "\n")
	f.IPs = strings.Join(r.IPs, "\n")
	f.Sources = strings.Join(r.Sources, "\n")
	f.Ports = r.Ports
	f.Process = strings.Join(r.Process, "\n")
	f.TCP, f.UDP = false, false
	for _, n := range r.Networks {
		switch n {
		case "tcp":
			f.TCP = true
		case "udp":
			f.UDP = true
		}
	}
	f.Outbound = r.Outbound
	if f.Outbound == "" {
		f.Outbound = "proxy"
	}
	f.Enabled = r.Enabled
	f.Open = true
}

// BlankRule 为新规则初始化表单：启用、走代理、尚无匹配条件。
func (f *Form) BlankRule() {
	*f = Form{Outbound: "proxy", Enabled: true, Open: true}
}

// Lines 将每行一项的文本拆分为值，并丢弃空行。
//
// 空行会被丢弃而非报告：粘贴列表末尾的空行是笔误，
// 并非用户有意写入的规则。
func Lines(s string) []string {
	var out []string
	for _, line := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		if v := strings.TrimSpace(line); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// rule 返回表单的当前值。
func (f *Form) Rule() store.Rule {
	var networks []string
	if f.TCP {
		networks = append(networks, "tcp")
	}
	if f.UDP {
		networks = append(networks, "udp")
	}
	return store.Rule{
		ID:       f.ID,
		Name:     f.Name,
		Enabled:  f.Enabled,
		Domains:  Lines(f.Domains),
		IPs:      Lines(f.IPs),
		Sources:  Lines(f.Sources),
		Ports:    strings.TrimSpace(f.Ports),
		Process:  Lines(f.Process),
		Networks: networks,
		Outbound: f.Outbound,
	}
}

// problemFor 返回某个字段的错误消息，没有则返回 ""。
func (f *Form) problemFor(field string) string {
	for _, p := range f.Problems {
		if p.Field == field {
			return p.Value + "：" + p.Message
		}
	}
	return ""
}

// HasMatcher 报告表单能否生成 Xray 可用的规则。
func (f *Form) HasMatcher() bool {
	r := f.Rule()
	return len(r.Domains) > 0 || len(r.IPs) > 0 || len(r.Sources) > 0 || r.Ports != "" || len(r.Process) > 0 || len(r.Networks) > 0
}

// NextRuleID 生成一个未被使用的 ID。
func NextRuleID(rules []app.RuleView) string {
	used := make(map[string]bool, len(rules))
	for _, r := range rules {
		used[r.ID] = true
	}
	for i := 1; ; i++ {
		id := "rule-" + strconv.Itoa(i)
		if !used[id] {
			return id
		}
	}
}

// View 绘制路由页面：按路由器读取顺序排列的规则列表，以及编辑器。
func (p *Page) View(c *ui.Context, snap app.Snapshot, svc *app.Service, host Host) {
	t := c.Theme()
	hitRuleID, _, _ := p.simulateRouteTarget(c, snap)

	ui.Column(c).FillWidth().Gap(t.Space(3)).Children(func() {
		p.sceneRoutesPanel(c, snap, svc, host)
		p.geoRules(c, snap, svc, host)

		// 规则出口筛选胶囊（左） + 规则搜索框（右），与原型 1:1 对齐，高度统一 30 DIP
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			for _, item := range []struct{ label, display, filter string }{
				{"全部", "全部", ""},
				{"代理", "代理 (PROXY)", "proxy"},
				{"直连", "直连 (DIRECT)", "direct"},
				{"拦截", "拦截 (BLOCK)", "block"},
			} {
				opts := []widget.ButtonOption{}
				if p.Filter == item.filter {
					opts = append(opts, widget.Tinted())
				}
				if widget.Button(c, item.display, opts...).Label("筛选规则 " + item.label).Height(30).FontSize(11.5).Clicked() {
					p.Filter = item.filter
				}
			}
			ui.Spacer(c)
			ui.Text(c, fmt.Sprintf(widget.Tr(c, "共 %d 条，从上到下依次匹配"), len(snap.Rules))).
				TextColor(t.TextMuted).FontSize(11.5)
			ui.Box(c).Width(264).Children(func() {
				widget.SearchInput(c, "搜索规则", &p.Search, "搜索名称、域名、IP 或进程").Height(30)
			})
		})

		if len(snap.Rules) == 0 {
			widget.EmptyState(c, "还没有规则",
				"尚无自定义规则，仍按上方内置路由分流。可以从 Geo 模板开始，或新建自己的规则。")
			return
		}

		q := strings.ToLower(strings.TrimSpace(p.Search))
		type indexedRule struct {
			idx  int
			rule app.RuleView
		}
		visible := make([]indexedRule, 0, len(snap.Rules))
		for i, rule := range snap.Rules {
			if p.Filter == "proxy" {
				isProxy := rule.Outbound == configgen.TagProxy ||
					strings.HasPrefix(rule.Outbound, configgen.PolicyTargetPrefix) ||
					strings.HasPrefix(rule.Outbound, configgen.NodeTargetPrefix)
				if !isProxy {
					continue
				}
			} else if p.Filter != "" && rule.Outbound != p.Filter {
				continue
			}
			if q != "" {
				hay := strings.ToLower(rule.Name + " " + strings.Join(rule.Domains, " ") + " " +
					strings.Join(rule.IPs, " ") + " " + strings.Join(rule.Sources, " ") + " " +
					rule.Ports + " " + strings.Join(rule.Process, " "))
				if !strings.Contains(hay, q) {
					continue
				}
			}
			visible = append(visible, indexedRule{idx: i, rule: rule})
		}

		if len(visible) == 0 {
			widget.EmptyState(c, "没有匹配的分流规则", "可以切换出口筛选或清空搜索关键词。")
			return
		}

		ui.Column(c).
			FillWidth().
			Radius(widget.CardRadius).
			Background(t.Surface).
			Border(1, t.Border).
			Children(func() {
				for i, item := range visible {
					c.Key(item.rule.ID)
					p.ruleRow(c, snap, svc, item.idx, len(snap.Rules), item.rule, snap.GeoReady, hitRuleID == item.rule.ID)
					if i < len(visible)-1 {
						ui.Divider(c)
					}
				}
			})
	})
}

// ruleRow 表示一条规则：顺序、状态、匹配条件及其操作。
func (p *Page) ruleRow(c *ui.Context, snap app.Snapshot, svc *app.Service, idx, total int, rule app.RuleView, geoReady bool, matched bool) {
	t := c.Theme()
	rowBg := ui.Transparent
	if matched {
		rowBg = t.Accent.Alpha(0.12)
	}

	row := ui.Row(c).FillWidth().Gap(t.Space(3)).Padding(12, 16).Background(rowBg).
		AlignItems(ui.Center).Children(func() {
		ui.Text(c, "#"+strconv.Itoa(idx+1)).FontFeatures("tnum").Bold().TextColor(t.TextMuted).
			FontSize(12).Width(28).Shrink(0)

		if widget.Toggle(c, "启用规则 "+rule.Name, rule.Enabled, false) {
			svc.SetRuleEnabled(rule.ID, !rule.Enabled)
		}

		ui.Column(c).Grow(1).Basis(0).Gap(5).Children(func() {
			nameText := rule.Name
			if strings.TrimSpace(nameText) == "" {
				nameText = widget.Tr(c, "未命名规则")
			}
			ui.Text(c, nameText).Bold().FontSize(13.5).SingleLine().Tooltip(nameText)
			p.ruleMatcherChips(c, rule)
			if rule.Problem != "" {
				ui.Text(c, rule.Problem).TextColor(t.Danger).FontSize(11).MaxLines(2)
			}
		})

		if rule.Enabled && !geoReady && configgen.RuleNeedsGeo(configgen.Rule{Domains: rule.Domains, IPs: rule.IPs, Sources: rule.Sources}) {
			widget.Badge(c, "等待规则库", t.Warning)
		}

		obInk := widget.AccentForeground(t)
		obText := "代理 PROXY"
		if rule.Outbound == configgen.TagDirect {
			obInk = t.Success
			obText = "直连 DIRECT"
		} else if rule.Outbound == configgen.TagBlock {
			obInk = t.Danger
			obText = "拦截 BLOCK"
		} else if strings.HasPrefix(rule.Outbound, configgen.PolicyTargetPrefix) || strings.HasPrefix(rule.Outbound, configgen.NodeTargetPrefix) {
			res := resolveOutboundSummary(c, snap, rule.Outbound, false)
			obInk = res.Ink
			obText = res.Text
		}
		widget.Badge(c, obText, obInk)

		upOptions := []widget.ButtonOption{widget.WithIcon(lucide.ArrowUp())}
		downOptions := []widget.ButtonOption{widget.WithIcon(lucide.ArrowDown())}
		if idx == 0 {
			upOptions = append(upOptions, widget.Disabled())
		}
		if idx == total-1 {
			downOptions = append(downOptions, widget.Disabled())
		}
		if widget.Button(c, "", upOptions...).Label("↑").Tooltip(widget.Tr(c, "上移优先级")).Size(28, 28).Padding(0).Clicked() {
			svc.MoveRule(rule.ID, true)
		}
		if widget.Button(c, "", downOptions...).Label("↓").Tooltip(widget.Tr(c, "下移优先级")).Size(28, 28).Padding(0).Clicked() {
			svc.MoveRule(rule.ID, false)
		}
		if widget.Button(c, "编辑", widget.WithIcon(lucide.SquarePen())).Height(28).Padding(0, 10).FontSize(11).Clicked() {
			p.EditRule(rule)
		}
		if widget.Button(c, "删除", widget.Danger(), widget.WithIcon(lucide.Trash2())).Height(28).Padding(0, 10).FontSize(11).Clicked() {
			svc.DeleteRule(rule.ID)
		}
	})
	if !rule.Enabled {
		row.Opacity(0.62)
	}
}

func (p *Page) ruleMatcherChips(c *ui.Context, rule app.RuleView) {
	t := c.Theme()
	type chip struct{ tag, val string }
	var chips []chip
	if len(rule.Domains) > 0 {
		chips = append(chips, chip{"域名", firstN(rule.Domains, 3)})
	}
	if len(rule.IPs) > 0 {
		chips = append(chips, chip{"IP", firstN(rule.IPs, 2)})
	}
	if len(rule.Sources) > 0 {
		chips = append(chips, chip{"来源", firstN(rule.Sources, 2)})
	}
	if rule.Ports != "" {
		chips = append(chips, chip{"端口", rule.Ports})
	}
	if len(rule.Process) > 0 {
		chips = append(chips, chip{"进程", firstN(rule.Process, 2)})
	}
	if len(rule.Networks) > 0 {
		chips = append(chips, chip{"协议", strings.ToUpper(strings.Join(rule.Networks, "/"))})
	}
	if len(chips) == 0 {
		ui.Text(c, widget.Tr(c, "没有匹配条件，不会生效")).FontSize(11).TextColor(t.Warning)
		return
	}
	ui.Row(c).FillWidth().Gap(5).Wrap().Children(func() {
		for _, ch := range chips {
			ui.Row(c).Padding(2, 7).Radius(5).Gap(4).AlignItems(ui.Center).
				Background(t.Background.Alpha(0.55)).Border(1, t.Border.Alpha(0.75)).Children(func() {
				ui.Text(c, widget.Tr(c, ch.tag)).Bold().FontSize(10.5).TextColor(t.TextMuted)
				ui.Text(c, ch.val).FontSize(10.5).FontFeatures("tnum").SingleLine().TextColor(t.Text)
			})
		}
	})
}

// EditRule 将存储中的规则载入编辑器。
func (p *Page) EditRule(view app.RuleView) {
	// 视图携带编辑器所需的全部内容，也包括 Enabled 的存储形式；
	// 每次点击读取一次存储，使这里与节点编辑器保持一致。
	stored := store.Rule{
		ID: view.ID, Name: view.Name, Enabled: view.Enabled,
		Domains: view.Domains, IPs: view.IPs, Sources: view.Sources, Ports: view.Ports,
		Process: view.Process, Networks: view.Networks, Outbound: view.Outbound,
	}
	p.Form.LoadRule(stored)
}

// RuleSummary 用一行描述规则匹配的内容。
func RuleSummary(rule app.RuleView) string {
	var parts []string
	if len(rule.Domains) > 0 {
		parts = append(parts, "域名 "+firstN(rule.Domains, 2))
	}
	if len(rule.IPs) > 0 {
		parts = append(parts, "IP "+firstN(rule.IPs, 2))
	}
	if len(rule.Sources) > 0 {
		parts = append(parts, "来源 "+firstN(rule.Sources, 2))
	}
	if rule.Ports != "" {
		parts = append(parts, "端口 "+rule.Ports)
	}
	if len(rule.Process) > 0 {
		parts = append(parts, "进程 "+firstN(rule.Process, 2))
	}
	if len(rule.Networks) > 0 {
		parts = append(parts, strings.ToUpper(strings.Join(rule.Networks, "/")))
	}
	if len(parts) == 0 {
		return "没有匹配条件，不会生效"
	}
	return strings.Join(parts, " · ")
}

// firstN 最多连接 n 个值，并说明还有多少项。
func firstN(values []string, n int) string {
	if len(values) <= n {
		return strings.Join(values, ", ")
	}
	return fmt.Sprintf("%s 等 %d 项", strings.Join(values[:n], ", "), len(values))
}

// outboundLabel 用文字说明规则的目标出口。
func outboundLabel(outbound string) string {
	switch outbound {
	case configgen.TagDirect:
		return "直连"
	case configgen.TagBlock:
		return "拦截"
	case configgen.TagProxy:
		return "代理"
	default:
		return outbound
	}
}

// Dialog 是规则编辑器。
//
// 当规则无法存储时禁用保存：任一匹配条件存在语法错误，或完全没有匹配条件
// （Xray 会直接拒绝这样的规则）。
//
// 字段区可滚动，按钮位于滚动区之外：对话框高度受窗口可用高度限制，
// 而在 520 DIP 高的窗口中，表单远高于此。此前保存按钮是列中的最后一项，
// 会超出面板并跑出窗口，导致对话框看起来被截断且没有保存按钮。
func (p *Page) Dialog(c *ui.Context, snap app.Snapshot, svc *app.Service, host Host) {
	f := &p.Form
	if !f.Open {
		return
	}
	t := c.Theme()

	f.Problems = configgen.ValidateRule(configgen.Rule{
		ID: f.ID, Domains: Lines(f.Domains), IPs: Lines(f.IPs), Sources: Lines(f.Sources),
		Ports: strings.TrimSpace(f.Ports), Process: Lines(f.Process),
	})
	canSave := len(f.Problems) == 0 && f.HasMatcher()

	title := "新建规则"
	if f.ID != "" {
		title = "编辑规则"
	}

	host.Modal(c, title, &f.Open, func() {
		ui.Column(c).FillWidth().Gap(t.Space(3)).Children(func() {
			if !svc.State().Snapshot().GeoReady && configgen.RuleNeedsGeo(configgen.Rule{Domains: Lines(f.Domains), IPs: Lines(f.IPs), Sources: Lines(f.Sources)}) {
				ui.Text(c, widget.Tr(c, "规则库未就绪：下载完成后重新连接，Geo 规则才会生效。")).FontSize(11).TextColor(t.Warning)
			}
			ui.Text(c, widget.Tr(c, "同一字段内任意一项匹配；不同字段需同时满足。")).FontSize(11).TextColor(t.TextMuted)
			// 可滚动的字段区域。MaxHeight 使其保持在窗口内；
			// 外围面板也不会超出该高度。
			_, height := c.Size()
			fieldHeight := min(float32(320), max(float32(130), height-220))
			if host.RenderingPopup {
				height = host.PopupHeight
				fieldHeight = max(130, height-220)
			}
			host.Scroll.Scroll(c).FillWidth().MaxHeight(fieldHeight).Children(func() {
				ui.Column(c).FillWidth().Gap(t.Space(3)).Children(func() {
					form.FieldGroup(c, widget.Tr(c, "名称"), form.FieldGroupOptions{Help: widget.Tr(c, "只用于列表显示")},
						func() {
							ui.TextInput(c, &f.Name).FillWidth()
						})

					form.FieldGroup(c, widget.Tr(c, "域名"), form.FieldGroupOptions{
						Help:  widget.Tr(c, "每行一条：example.com / domain:example.com / keyword:ads / geosite:cn"),
						Error: f.problemFor(configgen.RuleFieldDomains),
					}, func() {
						ui.TextArea(c, &f.Domains).FillWidth().Height(72)
					})

					form.FieldGroup(c, widget.Tr(c, "IP / 网段"), form.FieldGroupOptions{
						Help:  widget.Tr(c, "每行一条：10.0.0.0/8 / geoip:private"),
						Error: f.problemFor(configgen.RuleFieldIPs),
					}, func() {
						ui.TextArea(c, &f.IPs).FillWidth().Height(72)
					})

					form.FieldGroup(c, widget.Tr(c, "来源设备 IP / 网段"), form.FieldGroupOptions{
						Help:  widget.Tr(c, "按局域网来源设备分流，每行一条：192.168.1.50 / 192.168.1.0/24 / geoip:private"),
						Error: f.problemFor(configgen.RuleFieldSources),
					}, func() {
						ui.TextArea(c, &f.Sources).Label("来源地址").FillWidth().Height(64)
					})

					form.FieldGroup(c, widget.Tr(c, "端口"), form.FieldGroupOptions{
						Help:  widget.Tr(c, "如 80,443,8000-8100；留空表示任意端口"),
						Error: f.problemFor(configgen.RuleFieldPorts),
					}, func() {
						ui.TextInput(c, &f.Ports).FillWidth()
					})

					form.FieldGroup(c, widget.Tr(c, "进程"), form.FieldGroupOptions{
						Help:  widget.Tr(c, "每行一条；仅在支持进程匹配的平台生效"),
						Error: f.problemFor(configgen.RuleFieldProcess),
					}, func() {
						ui.TextArea(c, &f.Process).FillWidth().Height(72)
					})

					ui.Row(c).Gap(t.Space(4)).AlignItems(ui.Center).Children(func() {
						ui.Checkbox(c, &f.TCP, "TCP")
						ui.Checkbox(c, &f.UDP, "UDP")
						ui.Checkbox(c, &f.Enabled, widget.Tr(c, "启用"))
					})

					form.FieldGroup(c, widget.Tr(c, "出口"), form.FieldGroupOptions{}, func() {
						snapNow := svc.State().Snapshot()
						ui.Column(c).FillWidth().Gap(6).Children(func() {
							ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).Wrap().Children(func() {
								p.outboundChoice(c, &f.Outbound, configgen.TagProxy, "代理")
								p.outboundChoice(c, &f.Outbound, configgen.TagDirect, "直连")
								p.outboundChoice(c, &f.Outbound, configgen.TagBlock, "拦截")
							})
							if len(snapNow.Groups) > 0 {
								ui.Text(c, widget.Tr(c, "或指定策略组：")).FontSize(11).TextColor(t.TextMuted)
								ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
									for _, g := range snapNow.Groups {
										p.outboundChoice(c, &f.Outbound, configgen.PolicyTargetPrefix+g.ID, g.Name)
									}
								})
							}
							if len(snapNow.Profiles) > 0 && len(snapNow.Profiles) <= 16 {
								ui.Text(c, widget.Tr(c, "或固定到单个节点：")).FontSize(11).TextColor(t.TextMuted)
								ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
									for _, profile := range snapNow.Profiles {
										p.outboundChoice(c, &f.Outbound, configgen.NodeTargetPrefix+profile.ID, profile.Name)
									}
								})
							}
						})
					})
				})
			})

			if !f.HasMatcher() {
				ui.Text(c, widget.Tr(c, "至少需要一个匹配条件，否则这条规则不会生效")).
					TextColor(t.Warning).FontSize(t.Rem(0.85))
			}

			// 始终显示在屏幕上：位于滚动区外，固定在对话框底部。
			ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
				if !canSave {
					widget.Button(c, "保存", widget.Disabled(), widget.WithIcon(lucide.Save()))
				} else if widget.Button(c, "保存", widget.Primary(), widget.WithIcon(lucide.Save())).Clicked() {
					rule := f.Rule()
					if rule.ID == "" {
						rule.ID = NextRuleID(svc.State().Snapshot().Rules)
					}
					svc.SaveRule(rule)
					f.Open = false
				}
				if widget.Button(c, "取消").Clicked() {
					f.Open = false
				}
			})
		})
	})
}

// outboundChoice 是规则目标出口的单选式按钮。
//
// 使用按钮而非下拉框：选项只有三个，且必须让所选值直接可见，
// 这正是收起状态的下拉框无法做到的。
func (p *Page) outboundChoice(c *ui.Context, current *string, value, label string) {
	chosen := *current == value

	text := label
	if chosen {
		text = "✓ " + label
	}
	opts := []widget.ButtonOption{}
	if chosen {
		opts = append(opts, widget.Tinted())
	}
	if widget.Button(c, text, opts...).Clicked() {
		*current = value
	}
}

func (p *Page) geoRules(c *ui.Context, snap app.Snapshot, svc *app.Service, host Host) {
	t := c.Theme()
	widget.Panel(c, func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, lucide.Globe()).Size(15, 15).TextColor(widget.AccentForeground(t))
				ui.Text(c, widget.Tr(c, "Geo 规则库 (geoip.dat / geosite.dat)")).Bold().FontSize(13.5)
			})
			switch {
			case snap.GeoReady:
				widget.Badge(c, "✓ 已就绪 · SHA-256 已校验", t.Success)
			case snap.GeoState == "downloading":
				widget.Badge(c, widget.Tr(c, "下载中 ")+host.BytesLabel(snap.GeoDone, snap.GeoTotal), widget.AccentForeground(t))
			default:
				widget.Badge(c, "未下载", t.Warning)
			}
			ui.Spacer(c)
			if snap.GeoState != "downloading" {
				btnLabel := "检查更新规则库"
				btnIcon := lucide.RefreshCw()
				if !snap.GeoReady {
					btnLabel = "下载规则库"
					btnIcon = lucide.Download()
				}
				if widget.Button(c, btnLabel, widget.WithIcon(btnIcon)).Height(27).FontSize(11).Clicked() {
					svc.RetryGeo()
				}
			}
		})

		ui.Row(c).FillWidth().Padding(8, 11).Radius(9).Background(t.Background.Alpha(0.5)).
			Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, widget.Tr(c, "路由匹配顺序：")).Bold().FontSize(11.5).TextColor(t.Text)
			devBtn := ui.ButtonBase(c).Label("跳转开发者网络放行").
				Tooltip(widget.Tr(c, "点击前往设置页配置开发者网络直连放行")).
				Height(20).Padding(0, 7).Radius(5).Background(t.Success.Alpha(0.14))
			if devBtn.Hovered() {
				devBtn.Background(t.Success.Alpha(0.22))
			}
			devBtn.Children(func() {
				label := "1. 开发者网络放行 (局域网直连 ↗)"
				if !snap.Settings.DevNet.Enabled {
					label = "1. 开发者网络放行 (已关闭 ↗)"
				}
				ui.Text(c, widget.Tr(c, label)).FontSize(10.5).Bold().SingleLine().TextColor(t.Success)
			})
			if devBtn.Clicked() {
				if host.OpenDevNetSettings != nil {
					host.OpenDevNetSettings()
				}
			}
			ui.Text(c, "→").FontSize(11).TextColor(t.TextMuted)
			widget.Badge(c, "2. 自定义规则 #1 ~ #N", widget.AccentForeground(t))
			ui.Text(c, "→").FontSize(11).TextColor(t.TextMuted)
			widget.Badge(c, "3. 场景出口分流", widget.AccentForeground(t))
			ui.Text(c, "→").FontSize(11).TextColor(t.TextMuted)
			widget.Badge(c, "4. 国内域名直连 (geosite:cn)", t.TextMuted)
			ui.Text(c, "→").FontSize(11).TextColor(t.TextMuted)
			widget.Badge(c, "5. 其他流量默认出口", t.Success)
		})

		ui.Row(c).FillWidth().Gap(7).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, widget.Tr(c, "从 Geo 模板快速新建：")).FontSize(11.5).TextColor(t.TextMuted)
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
				if widget.Button(c, item.rule.Name, widget.WithIcon(item.svg)).Height(27).FontSize(11).Clicked() {
					p.Form.LoadRule(item.rule)
				}
			}
		})

		// 路由去向模拟测试器：标签、输入框、示例按钮全部严格 28 DIP 等高居中对齐
		_, simLabel, simInk := p.simulateRouteTarget(c, snap)
		ui.Row(c).FillWidth().Padding(10, 0, 0, 0).Gap(8).AlignItems(ui.Center).Wrap().
			BorderWidth(1, 0, 0, 0).BorderColor(t.Border.Alpha(0.75)).Children(func() {
			ui.Row(c).Height(28).Gap(5).AlignItems(ui.Center).Shrink(0).Children(func() {
				ui.Icon(c, lucide.Search()).Size(13.5, 13.5).TextColor(t.TextMuted)
				ui.Text(c, widget.Tr(c, "路由模拟测试：")).Bold().FontSize(11.5).TextColor(t.TextMuted)
			})
			ui.Box(c).Width(276).Shrink(0).Children(func() {
				widget.SearchInput(c, "路由模拟目标", &p.SimTarget, "输入域名、IP 或进程验证去向").
					Height(28).Radius(7).Background(t.Background.Alpha(0.45))
			})
			ui.Row(c).Height(28).Gap(5).AlignItems(ui.Center).Shrink(0).Children(func() {
				for _, sample := range []struct{ label, target string }{
					{"EasyTier IP", "10.144.144.8"},
					{"claude.ai", "api.claude.ai"},
					{"bilibili.com", "bilibili.com"},
				} {
					if widget.Button(c, sample.label).Height(28).Padding(0, 9).Radius(7).FontSize(11).Clicked() {
						p.SimTarget = sample.target
					}
				}
			})
			ui.Row(c).Height(28).Grow(1).Basis(180).AlignItems(ui.Center).Children(func() {
				ui.Text(c, simLabel).FontSize(11.5).TextColor(simInk).SingleLine().Tooltip(simLabel)
			})
		})

		if !snap.GeoReady {
			ui.Text(c, widget.Tr(c, "规则库未就绪时，含 Geo 条件的整条规则暂不启用；普通规则仍可使用。")).FontSize(11).TextColor(t.Warning)
			if snap.GeoError != "" {
				ui.Text(c, snap.GeoError).FontSize(11).TextColor(t.Warning).MaxLines(2)
			}
		}
	}).Padding(16, 18).Gap(10).Border(1, t.Border)
}

func (p *Page) simulateRouteTarget(c *ui.Context, snap app.Snapshot) (hitRuleID string, summary string, ink ui.Color) {
	t := c.Theme()
	raw := strings.TrimSpace(p.SimTarget)
	if raw == "" {
		return "", widget.Tr(c, "输入目标域名、IP 或进程即可实时查看命中的分流层级"), t.TextMuted
	}
	if snap.Settings.RoutingMode == "direct" {
		return "", widget.Tr(c, "全局直连模式 → 直接连接目标"), t.Success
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
			return rule.ID, widget.Tr(c, "命中自定义规则 #") + intString(idx+1) + "「" + rule.Name + "」→ " + res.Text, res.Ink
		}
	}

	if sceneSpec, sceneTarget, matchedScene := policy.MatchSceneTarget(snap.Settings.SceneRoutes, lower, parsedIP, hasIP); matchedScene {
		res := resolveOutboundSummary(c, snap, sceneTarget, false)
		return "", widget.Tr(c, "命中第 3 层：场景出口分流「") + widget.Tr(c, sceneSpec.Name) + "」→ " + res.Text, res.Ink
	}

	if snap.Settings.DevNet.Enabled {
		plan := devnet.Compile(snap.Settings.DevNet, nil)
		if hasIP {
			for _, item := range plan.XrayIPs {
				if pfx, err := netip.ParsePrefix(item); err == nil && pfx.Contains(parsedIP) {
					return "", widget.Tr(c, "命中第 1 层：开发者网络放行 (") + item + ") → " + widget.Tr(c, "直连"), t.Success
				}
			}
		} else {
			for _, dom := range plan.XrayDomains {
				if matchDomainExpr(dom, lower) {
					return "", widget.Tr(c, "命中第 1 层：开发者网络放行 (") + dom + ") → " + widget.Tr(c, "直连"), t.Success
				}
			}
		}
	}

	if snap.Settings.RoutingMode == "global" {
		return "", widget.Tr(c, "全局代理模式 → 走当前节点 / 策略出站"), widget.AccentForeground(t)
	}
	if !hasIP && (strings.HasSuffix(lower, ".cn") || strings.HasSuffix(lower, ".bilibili.com") || lower == "bilibili.com" || strings.HasSuffix(lower, ".qq.com") || strings.HasSuffix(lower, ".baidu.com")) && snap.GeoReady {
		return "", widget.Tr(c, "命中第 4 层：内置国内直连 (geosite:cn) → 直连"), t.Success
	}
	defRes := resolveOutboundSummary(c, snap, "proxy", false)
	return "", widget.Tr(c, "命中第 5 层：其他流量默认出口 → ") + defRes.Text, defRes.Ink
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
