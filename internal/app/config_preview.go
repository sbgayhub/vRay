package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/sbgayhub/vray/internal/core/configgen"
	"github.com/sbgayhub/vray/internal/stealth"
	"github.com/sbgayhub/vray/internal/store"
)

// effectiveStealthConfig 返回当前生效的抗审查伪装配置。
func (s *Service) effectiveStealthConfig() store.StealthConfig {
	if s.store != nil {
		if d, err := s.store.Load(); err == nil {
			return d.Settings.EffectiveStealth()
		}
	}
	return store.DefaultStealthConfig()
}

// PreviewXrayConfig 基于当前活动节点、设置、规则与策略组实时生成 Xray JSON 配置预览。
// section 支持 all / dns / inbounds / outbounds / routing / observatory；
// 当 redact 为 true 时先对完整配置执行脱敏，再提取分段（fail-closed）。
func (s *Service) PreviewXrayConfig(section string, redact bool) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, err := s.store.Load()
	if err != nil {
		return "", fmt.Errorf("读取配置失败：%w", err)
	}
	if len(d.Profiles) == 0 {
		return "", fmt.Errorf("暂无可用节点，无法生成配置预览")
	}

	findProfile := func(id string) *store.Profile {
		if id == "" {
			return nil
		}
		for i := range d.Profiles {
			if d.Profiles[i].ID == id {
				return &d.Profiles[i]
			}
		}
		return nil
	}

	prof := findProfile(s.state.Snapshot().Active)
	if prof == nil {
		prof = findProfile(d.Settings.ActiveProfile)
	}
	if prof == nil {
		prof = &d.Profiles[0]
	}

	secret, err := s.secretOfForOutbound(*prof)
	if err != nil {
		return "", fmt.Errorf("无法读取节点凭据：%w", err)
	}

	in := s.buildInputWithRulesWithPortAlloc(*prof, secret, d.Settings, d.Rules, false)
	needsPolicyEngine := d.Settings.ActiveGroup != ""
	if !needsPolicyEngine {
		for _, r := range in.Rules {
			if strings.HasPrefix(r.Outbound, configgen.PolicyTargetPrefix) || strings.HasPrefix(r.Outbound, configgen.NodeTargetPrefix) {
				needsPolicyEngine = true
				break
			}
		}
	}
	if needsPolicyEngine && d.Settings.RoutingMode != "direct" {
		if err := s.populatePolicyInputForPreview(&in, d); err != nil {
			return "", fmt.Errorf("准备策略组配置失败：%w", err)
		}
	}

	// 预览构建不发起网络请求获取服务器证书指纹；对未钉扎证书的 AllowInsecure 节点
	// 仅在预览用内存副本上临时关闭该标记，不修改持久化存储。
	if in.Active.AllowInsecure && in.Active.PinnedPeerCertSHA256 == "" {
		in.Active.AllowInsecure = false
	}
	for i := range in.PolicyNodes {
		if in.PolicyNodes[i].Outbound.AllowInsecure && in.PolicyNodes[i].Outbound.PinnedPeerCertSHA256 == "" {
			in.PolicyNodes[i].Outbound.AllowInsecure = false
		}
	}

	raw, diags, err := configgen.Build(in)
	if err != nil {
		if len(diags) > 0 {
			return "", fmt.Errorf("生成配置失败：%s", diags[0].Message)
		}
		return "", fmt.Errorf("生成配置失败：%w", err)
	}

	payload := raw
	if redact {
		payload, err = configgen.RedactJSON(raw)
		if err != nil {
			return "", fmt.Errorf("脱敏配置失败：%w", err)
		}
	}
	out, err := configgen.ExtractSectionJSON(payload, section)
	if err != nil {
		return "", fmt.Errorf("提取配置分段失败：%w", err)
	}
	return string(out), nil
}

// populatePolicyInputForPreview 在不发起网络请求的情况下为配置预览组装策略组与节点列表。
func (s *Service) populatePolicyInputForPreview(in *configgen.Input, d store.Data) error {
	groups := make(map[string]store.PolicyGroup, len(d.Groups))
	for _, g := range d.Groups {
		if strings.TrimSpace(g.ExitCountry) != "" {
			g.Members = filterMembersByExitCountry(g, d)
			if g.Selected != "" && !slices.Contains(g.Members, g.Selected) {
				g.Selected = ""
				if len(g.Members) > 0 {
					g.Selected = g.Members[0]
				}
			}
			if g.Pinned != "" && !slices.Contains(g.Members, g.Pinned) {
				g.Pinned = ""
			}
		}
		groups[g.ID] = g
		in.PolicyGroups = append(in.PolicyGroups, configgen.PolicyGroup{
			ID:       g.ID,
			Name:     g.Name,
			Type:     g.Type,
			Members:  g.Members,
			Selected: g.Selected,
			Pinned:   g.Pinned,
		})
	}
	nodes := make(map[string]store.Profile, len(d.Profiles))
	for _, p := range d.Profiles {
		nodes[p.ID] = p
	}
	needed := make(map[string]bool)
	visiting := make(map[string]bool)
	probeConfigured := false
	var collect func(string) error
	collect = func(id string) error {
		if id == "DIRECT" || id == "REJECT" || id == "REJECT-DROP" {
			return nil
		}
		if _, ok := nodes[id]; ok {
			needed[id] = true
			return nil
		}
		g, ok := groups[id]
		if !ok {
			return fmt.Errorf("策略组或成员已不存在")
		}
		if strings.TrimSpace(g.ExitCountry) != "" && len(g.Members) == 0 {
			return fmt.Errorf("未找到出口国家为 %q 的节点", g.ExitCountry)
		}
		if visiting[id] || len(visiting) > 64 {
			return fmt.Errorf("策略组存在循环引用")
		}
		visiting[id] = true
		defer delete(visiting, id)
		if g.Type == "select" || g.Type == "fixed" {
			member := g.Selected
			if member == "" && len(g.Members) > 0 {
				member = g.Members[0]
			}
			return collect(member)
		}
		if !probeConfigured {
			probeConfigured = true
			if looksLikeURL(g.URL) {
				in.Settings.ProbeURL = g.URL
			}
			if in.Settings.ProbeURL == "" {
				in.Settings.ProbeURL = "https://www.gstatic.com/generate_204"
			}
			in.Settings.ProbeInterval = fmt.Sprintf("%ds", max(30, min(86400, g.Interval)))
		}
		for _, member := range g.Members {
			if err := collect(member); err != nil {
				return err
			}
		}
		return nil
	}

	if d.Settings.ActiveGroup != "" {
		if err := collect(d.Settings.ActiveGroup); err != nil {
			return err
		}
	}
	for i := range in.Rules {
		ob := in.Rules[i].Outbound
		switch {
		case strings.HasPrefix(ob, configgen.PolicyTargetPrefix):
			gid := strings.TrimPrefix(ob, configgen.PolicyTargetPrefix)
			if _, exists := groups[gid]; !exists {
				in.Rules[i].Outbound = configgen.TagProxy
				continue
			}
			if err := collect(gid); err != nil {
				return err
			}
		case strings.HasPrefix(ob, configgen.NodeTargetPrefix):
			nid := strings.TrimPrefix(ob, configgen.NodeTargetPrefix)
			if _, exists := nodes[nid]; !exists {
				in.Rules[i].Outbound = configgen.TagProxy
				continue
			}
			if err := collect(nid); err != nil {
				return err
			}
		}
	}

	prepared := make([]configgen.PolicyNode, 0, len(needed))
	for _, profile := range d.Profiles {
		if !needed[profile.ID] {
			continue
		}
		secret, err := s.secretOfForOutbound(profile)
		if err != nil {
			continue
		}
		prepared = append(prepared, configgen.PolicyNode{
			ID:       profile.ID,
			Outbound: outboundOf(profile, secret),
		})
	}
	slices.SortFunc(prepared, func(a, b configgen.PolicyNode) int { return strings.Compare(a.ID, b.ID) })
	in.PolicyNodes = prepared
	in.ActivePolicy = d.Settings.ActiveGroup
	if d.Settings.ActiveGroup != "" && len(prepared) > 0 {
		in.Active = prepared[0].Outbound
	}
	return nil
}

// HeaderSnapshot 返回当前抗审查伪装配置生成的 HTTP/2 请求头与 TLS 伪装快照文本。
func (s *Service) HeaderSnapshot() string {
	return stealth.HeaderSnapshot(s.effectiveStealthConfig(), "")
}

// AuditStealthRisk 对当前抗审查伪装配置执行网关风控自检，返回是否安全及风险项说明。
func (s *Service) AuditStealthRisk() (bool, []string) {
	return stealth.AuditGatewayRisk(s.effectiveStealthConfig())
}
