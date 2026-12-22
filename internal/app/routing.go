package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/sbgayhub/vray/internal/app/policy"
	"github.com/sbgayhub/vray/internal/core/configgen"
	"github.com/sbgayhub/vray/internal/store"
)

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
