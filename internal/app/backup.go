package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"strings"
	"time"

	"github.com/sbgayhub/vray/internal/core/configgen"
	"github.com/sbgayhub/vray/internal/store"
)

// BackupVersion 是当前配置备份格式版本。
const BackupVersion = 1

// BackupPayload 是配置导出与恢复的 JSON 负载。
// 出于安全隔离，备份绝不包含任何明文凭据（节点密钥、订阅地址、局域网密码或 API 密钥）。
// Rules / Groups / Sources 不使用 omitempty，以便区分“未包含该字段（nil）”与“显式空数组（[]）”。
type BackupPayload struct {
	Version         int                 `json:"version"`
	ExportedAt      time.Time           `json:"exportedAt"`
	IncludeProfiles bool                `json:"includeProfiles"`
	Settings        store.Settings      `json:"settings"`
	Rules           []store.Rule        `json:"rules"`
	Groups          []store.PolicyGroup `json:"groups"`
	Sources         []store.Source      `json:"sources"`
	Profiles        []store.Profile     `json:"profiles,omitempty"`
}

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

	groups := clonePolicyGroups(d.Groups)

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
			p.RawOutbound = sanitizeBackupRawOutbound(p.RawOutbound)
			profiles[i] = p
		}
	}

	payload := BackupPayload{
		Version:         BackupVersion,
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
	var payload BackupPayload
	if err := dec.Decode(&payload); err != nil {
		return fmt.Errorf("导入备份：解析 JSON 失败：%w", err)
	}
	var trailing any
	if err := dec.Decode(&trailing); err == nil {
		return fmt.Errorf("导入备份：包含多余的 JSON 数据")
	} else if err != io.EOF {
		return fmt.Errorf("导入备份：尾部数据无效：%w", err)
	}

	if payload.Version <= 0 || payload.Version > BackupVersion {
		return fmt.Errorf("导入备份：不支持的备份版本 %d（当前支持 1–%d）", payload.Version, BackupVersion)
	}

	if err := validateBackupPayload(payload); err != nil {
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
	prevGroups := clonePolicyGroups(d.Groups)
	prevProfiles := append([]store.Profile(nil), d.Profiles...)
	snap := s.state.Snapshot()
	wasConnected := snap.Phase == PhaseConnected
	connectedActive := snap.Active

	nextSettings := normalizeImportedSettings(payload.Settings, d.Settings)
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
		d.Groups = clonePolicyGroups(payload.Groups)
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
			p.RawOutbound = sanitizeBackupRawOutbound(p.RawOutbound)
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

		needsReconnect := coreSettingsChanged(prevSettings, d.Settings) ||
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

// sanitizeBackupRawOutbound 递归移除出站 JSON 中的明文凭据与敏感认证头；
// 若输入 JSON 畸形无法解析则按 fail-closed 返回 nil，防止明文泄漏。
func sanitizeBackupRawOutbound(raw json.RawMessage) json.RawMessage {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	var parsed any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil
	}
	stripSensitiveBackupValue(parsed)
	cleaned, err := json.Marshal(parsed)
	if err != nil {
		return nil
	}
	return cleaned
}

func stripSensitiveBackupValue(v any) {
	switch node := v.(type) {
	case map[string]any:
		for k, val := range node {
			lower := strings.ToLower(strings.TrimSpace(k))
			if isSensitiveBackupKey(lower) {
				delete(node, k)
				continue
			}
			stripSensitiveBackupValue(val)
			if lower == "headers" {
				if hdrMap, ok := val.(map[string]any); ok && len(hdrMap) == 0 {
					delete(node, k)
				}
			}
		}
	case []any:
		for _, elem := range node {
			stripSensitiveBackupValue(elem)
		}
	}
}

func isSensitiveBackupKey(lowerKey string) bool {
	switch lowerKey {
	case "secret",
		"presharedkey",
		"finalmaskparam",
		"password",
		"pass",
		"privatekey",
		"secretkey",
		"secretref",
		"urlref",
		"lanpassref",
		"authorization",
		"proxy-authorization",
		"cookie",
		"set-cookie":
		return true
	default:
		return false
	}
}

func validateBackupPayload(p BackupPayload) error {
	set := p.Settings
	if set.MixedPort != 0 && (set.MixedPort < 1 || set.MixedPort > 65535) {
		return fmt.Errorf("导入备份：本地端口 %d 超出 1–65535 范围", set.MixedPort)
	}
	if set.Mode != "" {
		switch set.Mode {
		case "system-proxy", "local-proxy", "tun":
		default:
			return fmt.Errorf("导入备份：不支持的模式 %q", set.Mode)
		}
	}
	if set.RoutingMode != "" {
		switch set.RoutingMode {
		case "rule", "global", "direct":
		default:
			return fmt.Errorf("导入备份：不支持的路由模式 %q", set.RoutingMode)
		}
	}
	if set.LogLevel != "" {
		switch set.LogLevel {
		case "debug", "info", "warning", "error", "none":
		default:
			return fmt.Errorf("导入备份：不支持的日志级别 %q", set.LogLevel)
		}
	}
	if set.ProbeURL != "" && !looksLikeURL(set.ProbeURL) {
		return fmt.Errorf("导入备份：探测地址无效")
	}
	if set.Theme != "" {
		switch set.Theme {
		case "system", "light", "dark":
		default:
			return fmt.Errorf("导入备份：不支持的主题 %q", set.Theme)
		}
	}
	if set.Material != "" {
		switch set.Material {
		case "none", "mica", "micaAlt", "acrylic", "liquidGlass":
		default:
			return fmt.Errorf("导入备份：不支持的窗口材质 %q", set.Material)
		}
	}
	if set.LatencyConcurrency != 0 && (set.LatencyConcurrency < LatencyConcurrencyMin || set.LatencyConcurrency > LatencyConcurrencyMax) {
		return fmt.Errorf("导入备份：测速并行数 %d 超出 %d–%d 范围", set.LatencyConcurrency, LatencyConcurrencyMin, LatencyConcurrencyMax)
	}
	if set.LatencyTimeoutMS != 0 && (set.LatencyTimeoutMS < LatencyTimeoutMSMin || set.LatencyTimeoutMS > LatencyTimeoutMSMax) {
		return fmt.Errorf("导入备份：测速超时 %d 毫秒超出 %d–%d 范围", set.LatencyTimeoutMS, LatencyTimeoutMSMin, LatencyTimeoutMSMax)
	}
	if set.LatencyIntervalMinutes != 0 && (set.LatencyIntervalMinutes < LatencyIntervalMinutesMin || set.LatencyIntervalMinutes > LatencyIntervalMinutesMax) {
		return fmt.Errorf("导入备份：自动测速间隔 %d 分钟超出 %d–%d 范围", set.LatencyIntervalMinutes, LatencyIntervalMinutesMin, LatencyIntervalMinutesMax)
	}

	var tun store.TunSettings
	if set.Tun != nil {
		tun = *set.Tun
	}
	var st store.StealthConfig
	if set.Stealth != nil {
		st = *set.Stealth
	}
	var dnsCfg store.DNSKernelConfig
	if set.DNS != nil {
		dnsCfg = *set.DNS
	}
	if msg := validateExtendedSettings(tun, st, dnsCfg); msg != "" {
		return fmt.Errorf("导入备份：%s", msg)
	}

	for _, src := range p.Sources {
		switch strings.TrimSpace(src.FetchMode) {
		case "", "auto", "direct", "proxy":
		default:
			return fmt.Errorf("导入备份：订阅 %q 的拉取模式 %q 无效", src.Name, src.FetchMode)
		}
		if inc := strings.TrimSpace(src.IncludeRegex); inc != "" {
			if _, err := regexp.Compile(inc); err != nil {
				return fmt.Errorf("导入备份：订阅 %q 的包含过滤正则无效：%w", src.Name, err)
			}
		}
		if exc := strings.TrimSpace(src.ExcludeRegex); exc != "" {
			if _, err := regexp.Compile(exc); err != nil {
				return fmt.Errorf("导入备份：订阅 %q 的排除过滤正则无效：%w", src.Name, err)
			}
		}
	}

	for _, r := range p.Rules {
		if problems := configgen.ValidateRule(toConfigRule(r)); len(problems) > 0 {
			return fmt.Errorf("导入备份：规则 %q 无效（%s：%s）", r.Name, problems[0].Value, problems[0].Message)
		}
	}
	return nil
}

func normalizeImportedSettings(imported, existing store.Settings) store.Settings {
	def := store.DefaultSettings()
	out := imported
	// 本地凭据引用与条款同意记录以本机状态为准。
	out.LANPassRef = existing.LANPassRef
	out.LookupKeyConfigured = existing.LookupKeyConfigured
	if out.TermsAcceptedVersion < existing.TermsAcceptedVersion {
		out.TermsAcceptedVersion = existing.TermsAcceptedVersion
		out.TermsAcceptedAt = existing.TermsAcceptedAt
	}
	if out.Mode == "" {
		out.Mode = def.Mode
	}
	if out.RoutingMode == "" {
		out.RoutingMode = def.RoutingMode
	}
	if out.MixedPort <= 0 || out.MixedPort > 65535 {
		out.MixedPort = def.MixedPort
	}
	if out.LogLevel == "" {
		out.LogLevel = def.LogLevel
	}
	if out.ProbeURL == "" {
		out.ProbeURL = def.ProbeURL
	}
	if out.Theme == "" {
		out.Theme = def.Theme
	}
	if out.Language == "" {
		out.Language = def.Language
	}
	if out.Accent == "" {
		out.Accent = def.Accent
	}
	if out.Material == "" {
		out.Material = def.Material
	}
	if out.MaterialOpacity == 0 {
		out.MaterialOpacity = store.DefaultMaterialOpacity
	} else if out.MaterialOpacity < store.MinMaterialOpacity {
		out.MaterialOpacity = store.MinMaterialOpacity
	} else if out.MaterialOpacity > store.MaxMaterialOpacity {
		out.MaterialOpacity = store.MaxMaterialOpacity
	}
	if out.LatencyIntervalMinutes <= 0 {
		out.LatencyIntervalMinutes = store.DefaultLatencyIntervalMinutes
	} else if out.LatencyIntervalMinutes > LatencyIntervalMinutesMax {
		out.LatencyIntervalMinutes = LatencyIntervalMinutesMax
	}
	if out.LatencyConcurrency <= 0 {
		out.LatencyConcurrency = def.LatencyConcurrency
	} else if out.LatencyConcurrency > LatencyConcurrencyMax {
		out.LatencyConcurrency = LatencyConcurrencyMax
	}
	if out.LatencyTimeoutMS <= 0 {
		out.LatencyTimeoutMS = def.LatencyTimeoutMS
	} else if out.LatencyTimeoutMS > LatencyTimeoutMSMax {
		out.LatencyTimeoutMS = LatencyTimeoutMSMax
	}
	out.LANUser = strings.TrimSpace(out.LANUser)
	return out
}
