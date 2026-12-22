package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"time"

	"github.com/sbgayhub/vray/internal/app/backup"
	"github.com/sbgayhub/vray/internal/app/policy"
	"github.com/sbgayhub/vray/internal/app/prefs"
	"github.com/sbgayhub/vray/internal/store"
)

// ExportBackup 导出当前非机密配置（设置、路由规则、策略组、订阅元数据及可选节点元数据）。
// 该方法不读取凭据保管器，清空所有内部凭据引用键并递归剥离 RawOutbound 中的明文凭据与敏感认证头。
func (s *Service) ExportBackup(includeProfiles bool) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, err := s.store.Load()
	if err != nil {
		return nil, fmt.Errorf("导出备份：读取配置失败：%w", err)
	}

	settings := d.Settings
	settings.LANPassRef = ""
	settings.LookupKeyConfigured = false

	rules := make([]store.Rule, len(d.Rules))
	for i, r := range d.Rules {
		r.Domains = append([]string(nil), r.Domains...)
		r.IPs = append([]string(nil), r.IPs...)
		r.Sources = append([]string(nil), r.Sources...)
		r.Process = append([]string(nil), r.Process...)
		r.Networks = append([]string(nil), r.Networks...)
		rules[i] = r
	}

	groups := policy.CloneGroups(d.Groups)

	sources := make([]store.Source, len(d.Sources))
	for i, src := range d.Sources {
		src.URLRef = ""
		sources[i] = src
	}

	var profiles []store.Profile
	if includeProfiles {
		profiles = make([]store.Profile, len(d.Profiles))
		for i, p := range d.Profiles {
			p.SecretRef = ""
			p.RawOutbound = backup.SanitizeOutbound(p.RawOutbound)
			profiles[i] = p
		}
	}

	payload := backup.Payload{
		Version:         backup.Version,
		ExportedAt:      time.Now().UTC(),
		IncludeProfiles: includeProfiles,
		Settings:        settings,
		Rules:           rules,
		Groups:          groups,
		Sources:         sources,
		Profiles:        profiles,
	}
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("导出备份：编码 JSON 失败：%w", err)
	}
	return raw, nil
}

// ImportBackup 校验备份 JSON 与版本号，将设置、规则、策略组、订阅与可选节点原子写回存储并刷新快照。
func (s *Service) ImportBackup(raw []byte) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return fmt.Errorf("导入备份：备份内容为空")
	}

	dec := json.NewDecoder(bytes.NewReader(trimmed))
	var payload backup.Payload
	if err := dec.Decode(&payload); err != nil {
		return fmt.Errorf("导入备份：解析 JSON 失败：%w", err)
	}
	var trailing any
	if err := dec.Decode(&trailing); err == nil {
		return fmt.Errorf("导入备份：包含多余的 JSON 数据")
	} else if err != io.EOF {
		return fmt.Errorf("导入备份：尾部数据无效：%w", err)
	}

	if payload.Version <= 0 || payload.Version > backup.Version {
		return fmt.Errorf("导入备份：不支持的备份版本 %d（当前支持 1–%d）", payload.Version, backup.Version)
	}

	if err := backup.Validate(payload); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	d, err := s.store.Load()
	if err != nil {
		return fmt.Errorf("导入备份：读取当前配置失败：%w", err)
	}

	prevSettings := d.Settings
	prevRules := append([]store.Rule(nil), d.Rules...)
	prevGroups := policy.CloneGroups(d.Groups)
	prevProfiles := append([]store.Profile(nil), d.Profiles...)
	snap := s.state.Snapshot()
	wasConnected := snap.Phase == PhaseConnected
	connectedActive := snap.Active

	nextSettings := backup.NormalizeSettings(payload.Settings, d.Settings)
	d.Settings = nextSettings

	if payload.Rules != nil {
		nextRules := make([]store.Rule, len(payload.Rules))
		for i, r := range payload.Rules {
			r.Order = i
			r.Domains = append([]string(nil), r.Domains...)
			r.IPs = append([]string(nil), r.IPs...)
			r.Sources = append([]string(nil), r.Sources...)
			r.Process = append([]string(nil), r.Process...)
			r.Networks = append([]string(nil), r.Networks...)
			nextRules[i] = r
		}
		d.Rules = nextRules
	}

	if payload.Groups != nil {
		d.Groups = policy.CloneGroups(payload.Groups)
	}

	if payload.Sources != nil {
		existingURLRefs := make(map[string]string, len(d.Sources))
		for _, src := range d.Sources {
			if src.ID != "" && src.URLRef != "" {
				existingURLRefs[src.ID] = src.URLRef
			}
		}
		nextSources := make([]store.Source, len(payload.Sources))
		for i, src := range payload.Sources {
			src.URLRef = existingURLRefs[src.ID]
			nextSources[i] = src
		}
		d.Sources = nextSources
	}

	profilesRestored := payload.IncludeProfiles || len(payload.Profiles) > 0
	if profilesRestored {
		existingSecretRefs := make(map[string]string, len(d.Profiles))
		for _, p := range d.Profiles {
			if p.ID != "" && p.SecretRef != "" {
				existingSecretRefs[p.ID] = p.SecretRef
			}
		}
		nextProfiles := make([]store.Profile, len(payload.Profiles))
		for i, p := range payload.Profiles {
			p.SecretRef = existingSecretRefs[p.ID]
			p.RawOutbound = backup.SanitizeOutbound(p.RawOutbound)
			nextProfiles[i] = p
		}
		d.Profiles = nextProfiles
	}

	// 检查恢复后的活跃节点与活跃策略组是否仍存在，避免悬空引用。
	profileSet := make(map[string]store.Profile, len(d.Profiles))
	for _, p := range d.Profiles {
		profileSet[p.ID] = p
	}
	groupSet := make(map[string]bool, len(d.Groups))
	for _, g := range d.Groups {
		groupSet[g.ID] = true
	}
	if d.Settings.ActiveProfile != "" {
		if _, ok := profileSet[d.Settings.ActiveProfile]; !ok {
			d.Settings.ActiveProfile = ""
		}
	}
	if d.Settings.ActiveGroup != "" && !groupSet[d.Settings.ActiveGroup] {
		d.Settings.ActiveGroup = ""
	}

	if profilesRestored {
		for id := range d.NodeDetails {
			if _, ok := profileSet[id]; !ok {
				delete(d.NodeDetails, id)
			}
		}
		for id := range d.NodeSpeeds {
			if _, ok := profileSet[id]; !ok {
				delete(d.NodeSpeeds, id)
			}
		}
		for id := range d.LatencyHistory {
			if _, ok := profileSet[id]; !ok {
				delete(d.LatencyHistory, id)
			}
		}
	}

	if err := s.store.Save(d); err != nil {
		return fmt.Errorf("导入备份：写入存储失败：%w", err)
	}
	if profilesRestored && s.prober != nil {
		validIDs := make(map[string]bool, len(profileSet))
		for id := range profileSet {
			validIDs[id] = true
		}
		s.prober.PruneHistory(validIDs)
	}
	if err := s.Load(); err != nil {
		return fmt.Errorf("导入备份：刷新状态失败：%w", err)
	}

	if wasConnected {
		if _, exists := profileSet[connectedActive]; connectedActive != "" && !exists {
			if err := s.disconnectLocked(); err != nil {
				return fmt.Errorf("导入备份：原连接节点已移除，断开失败：%w", err)
			}
			s.state.Update(func(sn *Snapshot) {
				sn.Active = d.Settings.ActiveProfile
			})
			return nil
		}

		needsReconnect := prefs.CoreChanged(prevSettings, d.Settings) ||
			prevSettings.RoutingMode != d.Settings.RoutingMode ||
			prevSettings.ActiveGroup != d.Settings.ActiveGroup ||
			!reflect.DeepEqual(prevSettings.SceneRoutes, d.Settings.SceneRoutes) ||
			!reflect.DeepEqual(prevRules, d.Rules) ||
			!reflect.DeepEqual(prevGroups, d.Groups)
		if !needsReconnect && profilesRestored && connectedActive != "" {
			for _, prevProf := range prevProfiles {
				if prevProf.ID == connectedActive {
					nextProf := profileSet[connectedActive]
					if prevProf.Protocol != nextProf.Protocol ||
						prevProf.Address != nextProf.Address ||
						prevProf.Port != nextProf.Port ||
						prevProf.SecretRef != nextProf.SecretRef ||
						!bytes.Equal(prevProf.RawOutbound, nextProf.RawOutbound) {
						needsReconnect = true
					}
					break
				}
			}
		}
		if needsReconnect {
			if err := s.reconnectLocked(); err != nil {
				return fmt.Errorf("导入备份：配置已恢复，但重连内核失败：%w", err)
			}
		}
	}
	return nil
}
