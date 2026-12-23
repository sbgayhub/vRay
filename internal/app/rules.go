package app

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/sbgayhub/vray/internal/app/policy"
	"github.com/sbgayhub/vray/internal/core/configgen"
	"github.com/sbgayhub/vray/internal/store"
)

// ruleViews 把已存储规则转换为页面绘制的内容，并标注每条规则的首个问题。
//
// 标注在这里计算而不是在视图中计算：视图不能每帧逐行校验，而且同一份
// 判定也决定 SaveRule 是否接受该规则。
func ruleViews(rules []store.Rule) []RuleView {
	sorted := append([]store.Rule(nil), rules...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Order < sorted[j].Order })

	out := make([]RuleView, 0, len(sorted))
	for _, r := range sorted {
		v := RuleView{
			ID: r.ID, Name: r.Name, Enabled: r.Enabled,
			Domains:  append([]string(nil), r.Domains...),
			IPs:      append([]string(nil), r.IPs...),
			Sources:  append([]string(nil), r.Sources...),
			Ports:    r.Ports,
			Process:  append([]string(nil), r.Process...),
			Networks: append([]string(nil), r.Networks...),
			Outbound: r.Outbound,
		}
		if problems := configgen.ValidateRule(policy.ConfigRule(r)); len(problems) > 0 {
			v.Problem = problems[0].Value + "：" + problems[0].Message
		}
		out = append(out, v)
	}
	return out
}

// SaveRules 替换整个规则列表并重新加载快照。
//
// 整个列表一次性写入，因为顺序就是内容：上移一条规则会改变重叠流量由
// 谁胜出；只保存单条会让存储顺序与屏幕不一致。
func (s *Service) SaveRules(rules []store.Rule) {
	go func() {
		s.mu.Lock()
		defer s.mu.Unlock()

		s.saveRulesLocked(rules)
	}()
}

// saveRulesLocked 校验并保存整份规则列表，然后刷新快照。调用方必须持有
// s.mu。返回是否成功保存。
func (s *Service) saveRulesLocked(rules []store.Rule) bool {
	d, err := s.store.Load()
	if err != nil {
		s.setProblem("STORE_ERROR", "读取配置失败", err)
		return false
	}
	// 语法错误的规则在这里拒绝，而不是等到连接时：那时用户收到的
	// 消息针对整份配置。
	for _, r := range rules {
		if problems := configgen.ValidateRule(policy.ConfigRule(r)); len(problems) > 0 {
			s.setProblem("RULE_INVALID", problems[0].Value+"："+problems[0].Message, nil)
			return false
		}
		if !policy.ValidOutboundTarget(r.Outbound, d) {
			s.setProblem("RULE_INVALID", "规则的出口必须是 direct、proxy、block 或已存在的策略组/节点", nil)
			return false
		}
	}

	wasConnected := s.state.Snapshot().Phase == PhaseConnected
	if err := s.store.SetRules(rules); err != nil {
		s.setProblem("STORE_ERROR", "保存规则失败", err)
		return false
	}
	if err := s.Load(); err != nil {
		s.setProblem("STORE_ERROR", "读取配置失败", err)
		return false
	}
	if wasConnected && d.Settings.RoutingMode == "rule" {
		if err := s.reconnectAfterPolicyChange(true, d.Settings.RoutingMode); err != nil {
			s.setProblem("CORE_START_FAILED", "应用分流规则失败", err)
		}
	}
	return true
}

// mutateRules 在后台对规则列表做一次原子的读-改-写，mutate 返回 nil 表示
// 无需写回。
//
// 读列表、计算新列表、写回必须发生在同一把锁内：快速连点（如连续上移）
// 会让两次操作读到同一份列表，后写覆盖先写丢一次操作；与删除交错时，
// 已删的规则会被写回。
func (s *Service) mutateRules(mutate func(rules []store.Rule) []store.Rule) {
	go func() {
		s.mu.Lock()
		defer s.mu.Unlock()

		d, err := s.store.Load()
		if err != nil {
			s.setProblem("STORE_ERROR", "读取配置失败", err)
			return
		}
		next := mutate(d.Rules)
		if next == nil {
			return
		}
		s.saveRulesLocked(next)
	}()
}

// SaveRule 插入或替换一条规则，其余规则保持原位。
//
// 新规则追加到末尾：追加是唯一不会悄悄改变屏幕上现有规则含义的位置。
func (s *Service) SaveRule(r store.Rule) {
	s.mutateRules(func(rules []store.Rule) []store.Rule {
		next := append([]store.Rule(nil), rules...)
		replaced := false
		for i := range next {
			if next[i].ID == r.ID {
				r.Order = next[i].Order
				next[i] = r
				replaced = true
				break
			}
		}
		if !replaced {
			r.Order = len(next)
			next = append(next, r)
		}
		return next
	})
}

// DeleteRule 删除一条规则并重新编号其余规则。
func (s *Service) DeleteRule(id string) {
	s.mutateRules(func(rules []store.Rule) []store.Rule {
		next := make([]store.Rule, 0, len(rules))
		for _, r := range rules {
			if r.ID != id {
				next = append(next, r)
			}
		}
		return next
	})
}

// MoveRule 把一条规则上移或下移一位。
//
// 一次只移动一位：页面绘制上/下按钮；若允许拖拽到任意目标，当列表超出
// 屏幕后就可能落到错误的行。
func (s *Service) MoveRule(id string, up bool) {
	s.mutateRules(func(rules []store.Rule) []store.Rule {
		ordered := append([]store.Rule(nil), rules...)
		sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].Order < ordered[j].Order })

		idx := -1
		for i := range ordered {
			if ordered[i].ID == id {
				idx = i
				break
			}
		}
		if idx < 0 {
			s.setProblem("NO_RULE", "找不到该规则", nil)
			return nil
		}
		target := idx - 1
		if !up {
			target = idx + 1
		}
		if target < 0 || target >= len(ordered) {
			return nil // 已到边界：无需处理，也不是错误
		}
		ordered[idx], ordered[target] = ordered[target], ordered[idx]
		return ordered
	})
}

// SetRuleEnabled 开启或关闭一条规则。
func (s *Service) SetRuleEnabled(id string, on bool) {
	s.mutateRules(func(rules []store.Rule) []store.Rule {
		next := append([]store.Rule(nil), rules...)
		for i := range next {
			if next[i].ID == id {
				next[i].Enabled = on
			}
		}
		return next
	})
}

// SetSceneOutbound 设置某个场景（ai / streaming / dev / social / default）的出口目标，并在已连接时平滑重连生效。
func (s *Service) SetSceneOutbound(sceneID, target string) <-chan struct{} {
	target = strings.TrimSpace(target)
	if sceneID == "default" {
		if gid, ok := strings.CutPrefix(target, configgen.PolicyTargetPrefix); ok && gid != "" {
			return s.SetPolicy(gid, "", true)
		}
		if nid, ok := strings.CutPrefix(target, configgen.NodeTargetPrefix); ok && nid != "" {
			return s.runAsync(func() {
				if s.state.Snapshot().Settings.ActiveGroup != "" {
					<-s.SetPolicy("", "", true)
				}
				s.UseProfile(nid)
			})
		}
		if target == "" || target == configgen.TagProxy {
			return s.SetPolicy("", "", true)
		}
	}
	return s.runAsync(func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if _, ok := policy.SceneByID(sceneID); !ok {
			s.setProblem("SCENE_INVALID", "未知的分流场景", nil)
			return
		}
		d, err := s.store.Load()
		if err != nil {
			s.setProblem("STORE_ERROR", "读取配置失败", err)
			return
		}
		if target != "" && target != "follow" && !policy.ValidOutboundTarget(target, d) {
			s.setProblem("SCENE_INVALID", "所选场景出口不存在", nil)
			return
		}
		prev := ""
		if d.Settings.SceneRoutes != nil {
			prev = d.Settings.SceneRoutes[sceneID]
		}
		normalized := target
		if normalized == "follow" {
			normalized = ""
		}
		if prev == normalized {
			return
		}
		if d.Settings.SceneRoutes == nil {
			d.Settings.SceneRoutes = map[string]string{}
		}
		if normalized == "" {
			delete(d.Settings.SceneRoutes, sceneID)
		} else {
			d.Settings.SceneRoutes[sceneID] = normalized
		}
		if err := s.store.SetSettings(d.Settings); err != nil {
			s.setProblem("STORE_ERROR", "保存场景分流失败", err)
			return
		}
		wasConnected := s.state.Snapshot().Phase == PhaseConnected
		if err := s.Load(); err != nil {
			s.setProblem("STORE_ERROR", "读取配置失败", err)
			return
		}
		if wasConnected && d.Settings.RoutingMode == "rule" {
			if err := s.reconnectAfterPolicyChange(true, d.Settings.RoutingMode); err != nil {
				s.setProblem("CORE_START_FAILED", "应用分流出口失败", err)
			}
		}
	})
}

// CreateAndBindScenePolicy 一键创建常用策略组（如「最低延迟」「手动选择」或「美国固定出口」）并立即绑定到指定场景或默认出口。
func (s *Service) CreateAndBindScenePolicy(sceneID, baseName, kind, exitCountry string) <-chan struct{} {
	return s.runAsync(func() {
		s.mu.Lock()
		d, err := s.store.Load()
		if err != nil {
			s.mu.Unlock()
			s.setProblem("STORE_ERROR", "读取配置失败", err)
			return
		}
		if !policy.ValidGroupType(kind) {
			s.mu.Unlock()
			s.setProblem("POLICY_INVALID", "无效的策略类型", nil)
			return
		}
		name := strings.TrimSpace(baseName)
		if name == "" {
			name = "新建策略"
		}
		candidate := name
		for seq := 2; slices.ContainsFunc(d.Groups, func(g store.PolicyGroup) bool { return g.Name == candidate }); seq++ {
			candidate = fmt.Sprintf("%s %d", name, seq)
		}
		var members []string
		if strings.TrimSpace(exitCountry) == "" {
			for _, p := range d.Profiles {
				members = append(members, p.ID)
			}
		}
		if strings.TrimSpace(exitCountry) == "" && len(members) == 0 {
			s.mu.Unlock()
			s.setProblem("NO_PROFILE", "请先导入节点后再创建策略", nil)
			return
		}
		token := newID()
		groupID := "custom:" + token
		selected := ""
		if (kind == "select" || kind == "fixed") && len(members) > 0 {
			selected = members[0]
		}
		interval := 0
		probeURL := ""
		if kind == "url-test" || kind == "fallback" || kind == "load-balance" {
			interval = 180
			probeURL = d.Settings.ProbeURL
			if probeURL == "" {
				probeURL = "https://www.gstatic.com/generate_204"
			}
		}
		d.Groups = append(d.Groups, store.PolicyGroup{
			ID:          groupID,
			SourceID:    groupID,
			Name:        candidate,
			Type:        kind,
			ExitCountry: strings.TrimSpace(exitCountry),
			Members:     members,
			Selected:    selected,
			URL:         probeURL,
			Interval:    interval,
		})
		if err := s.store.Save(d); err != nil {
			s.mu.Unlock()
			s.setProblem("STORE_ERROR", "创建策略组失败", err)
			return
		}
		_ = s.Load()
		s.mu.Unlock()

		<-s.SetSceneOutbound(sceneID, configgen.PolicyTargetPrefix+groupID)
	})
}

// SetRoutingMode 独立于流量进入方式持久化出站选择。运行中的内核会在同一把
// 操作锁下重启，使选择立即生效；空闲应用保持空闲。
func (s *Service) SetRoutingMode(mode string) <-chan struct{} {
	done := make(chan struct{})
	started := false
	s.state.Update(func(sn *Snapshot) {
		if !sn.RoutingSaving {
			sn.RoutingSaving = true
			started = true
		}
	})
	if !started {
		close(done)
		return done
	}
	go func() {
		defer close(done)
		defer s.state.Update(func(sn *Snapshot) { sn.RoutingSaving = false })
		s.mu.Lock()
		defer s.mu.Unlock()
		switch mode {
		case "rule", "global", "direct":
		default:
			s.setProblem("SETTINGS_INVALID", "不支持的出站方式", nil)
			return
		}
		d, err := s.store.Load()
		if err != nil {
			s.setProblem("STORE_ERROR", "读取配置失败", err)
			return
		}
		if d.Settings.RoutingMode == mode {
			return
		}
		d.Settings.RoutingMode = mode
		if err := s.store.SetSettings(d.Settings); err != nil {
			s.setProblem("STORE_ERROR", "保存出站方式失败", err)
			return
		}
		snap := s.state.Snapshot()
		s.state.Update(func(sn *Snapshot) { sn.Settings.RoutingMode = mode })
		if snap.Phase != PhaseConnected {
			return
		}
		if err := s.disconnectLocked(); err != nil {
			return
		}
		s.state.SetPhase(PhaseConnecting, nil)
		_ = s.connectLocked(snap.Active)
	}()
	return done
}
