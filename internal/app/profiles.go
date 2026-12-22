package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/sbgayhub/vray/internal/core/configgen"
	"github.com/sbgayhub/vray/internal/qr"
	"github.com/sbgayhub/vray/internal/store"
	"github.com/sbgayhub/vray/internal/suburl"
)

// ProfileEdit 是节点可编辑的部分，由编辑对话框收集。
type ProfileEdit struct {
	ID       string
	Name     string
	Address  string
	Port     int
	Favorite bool

	// UpdateAdvanced 为 true 时将下方抗审查与链式跳板字段无损更新到 RawOutbound。
	UpdateAdvanced       bool
	DialerProxy          string
	FinalMask            string
	FinalMaskParam       string
	FragmentMode         string
	Mldsa65Verify        string
	PinnedPeerCertSHA256 string
	ECHConfigList        string
}

// EditProblem 是一个无法保存的字段，以用户需要修复的控件为键。对话框把
// 消息渲染在该控件下方并禁用保存，从而在进入存储前拦截坏节点。
type EditProblem struct {
	Field   string // 字段：name | address | port | publicKey
	Message string
}

// EditProblems 返回编辑内容相对已存储节点的全部问题。空结果表示可以保存。
//
// 公钥不可编辑：它来自分享链接并保存在出站配置中。缺少公钥的 REALITY
// 节点根本无法连接，因此对话框没有有用的补救办法；诚实的做法是拒绝
// 保存并说明原因，而不是存下一个稍后以 TLS 错误失败的节点。
func EditProblems(e ProfileEdit, stored store.Profile) []EditProblem {
	var out []EditProblem
	if strings.TrimSpace(e.Name) == "" {
		out = append(out, EditProblem{"name", "名称不能为空"})
	}
	if strings.TrimSpace(e.Address) == "" {
		out = append(out, EditProblem{"address", "地址不能为空"})
	}
	if e.Port <= 0 || e.Port > 65535 {
		out = append(out, EditProblem{"port", "端口需在 1–65535 之间"})
	}
	if strings.EqualFold(string(stored.Protocol), "vless") {
		var o configgen.Outbound
		if len(stored.RawOutbound) > 0 {
			_ = json.Unmarshal(stored.RawOutbound, &o)
		}
		if o.Security == "reality" && strings.TrimSpace(o.PublicKey) == "" {
			out = append(out, EditProblem{"publicKey", "REALITY 节点缺少公钥（pbk），无法连接"})
		}
	}
	return out
}

// SaveProfile 把节点可编辑字段写回存储。
//
// 只改动这些字段：节点的协议、凭据和出站细节来自分享链接或订阅；
// 用手工表单重写它们，正是把可用节点变成坏节点的方式。
func (s *Service) SaveProfile(e ProfileEdit) {
	go func() {
		s.mu.Lock()
		defer s.mu.Unlock()

		d, err := s.store.Load()
		if err != nil {
			s.setProblem("STORE_ERROR", "读取配置失败", err)
			return
		}
		idx := -1
		for i := range d.Profiles {
			if d.Profiles[i].ID == e.ID {
				idx = i
				break
			}
		}
		if idx < 0 {
			s.setProblem("NO_PROFILE", "找不到该节点", nil)
			return
		}

		p := d.Profiles[idx]
		p.Name = e.Name
		p.Address = e.Address
		p.Port = e.Port
		p.Favorite = e.Favorite
		p.UpdatedAt = time.Now()
		if e.UpdateAdvanced {
			var ob configgen.Outbound
			if len(p.RawOutbound) > 0 {
				_ = json.Unmarshal(p.RawOutbound, &ob)
			}
			ob.Name = e.Name
			ob.Protocol = string(p.Protocol)
			ob.Address = e.Address
			ob.Port = e.Port
			ob.Secret = ""
			ob.DialerProxy = strings.TrimSpace(e.DialerProxy)
			ob.FinalMask = strings.TrimSpace(e.FinalMask)
			ob.FinalMaskParam = strings.TrimSpace(e.FinalMaskParam)
			ob.FragmentMode = strings.TrimSpace(e.FragmentMode)
			ob.Mldsa65Verify = strings.TrimSpace(e.Mldsa65Verify)
			ob.PinnedPeerCertSHA256 = strings.TrimSpace(e.PinnedPeerCertSHA256)
			ob.ECHConfigList = strings.TrimSpace(e.ECHConfigList)
			if encoded, err := json.Marshal(ob); err == nil {
				p.RawOutbound = encoded
			}
		}
		p.RawOutbound = withoutOutboundSecret(p.RawOutbound)
		if err := s.store.PutProfile(p); err != nil {
			s.setProblem("STORE_ERROR", "保存节点失败", err)
			return
		}
		if err := s.Load(); err != nil {
			s.setProblem("STORE_ERROR", "读取配置失败", err)
		}
	}()
}

// SetProfileFavorite 切换节点的收藏星标状态并写回存储。
func (s *Service) SetProfileFavorite(id string, favorite bool) <-chan struct{} {
	return s.runAsync(func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		d, err := s.store.Load()
		if err != nil {
			s.setProblem("STORE_ERROR", "读取配置失败", err)
			return
		}
		for i := range d.Profiles {
			if d.Profiles[i].ID == id {
				if d.Profiles[i].Favorite == favorite {
					return
				}
				p := d.Profiles[i]
				p.Favorite = favorite
				p.UpdatedAt = time.Now()
				if err := s.store.PutProfile(p); err != nil {
					s.setProblem("STORE_ERROR", "保存节点失败", err)
					return
				}
				_ = s.Load()
				return
			}
		}
	})
}

// ShareLink 读取指定节点及其凭据，编码为通用分享链接。
func (s *Service) ShareLink(profileID string) (string, error) {
	p, err := s.store.GetProfile(profileID)
	if err != nil {
		return "", fmt.Errorf("找不到该节点：%w", err)
	}
	secret, err := s.secretOfForOutbound(p)
	if err != nil {
		return "", fmt.Errorf("无法读取节点凭据：%w", err)
	}
	link, err := suburl.EncodeOutbound(outboundOf(p, secret))
	if err != nil {
		return "", fmt.Errorf("生成分享链接失败：%w", err)
	}
	return link, nil
}

// ShareQRMatrix 将指定节点的分享链接编码为二维码布尔矩阵（true 为深色模块）。
func (s *Service) ShareQRMatrix(profileID string) ([][]bool, error) {
	link, err := s.ShareLink(profileID)
	if err != nil {
		return nil, err
	}
	matrix, err := qr.Encode(link)
	if err != nil {
		return nil, fmt.Errorf("生成节点二维码失败：%w", err)
	}
	return matrix, nil
}

// CleanAndDedupeProfiles 按 protocol|address:port 清理重复节点，始终保护当前活动节点，
// 并保留每个去重键的首个节点（若活动节点在该去重键中，则保留活动节点）。返回被移除的重复节点数。
func (s *Service) CleanAndDedupeProfiles() (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, err := s.store.Load()
	if err != nil {
		return 0, fmt.Errorf("读取节点列表失败：%w", err)
	}
	if len(d.Profiles) <= 1 {
		return 0, nil
	}

	activeID := s.state.Snapshot().Active
	if activeID == "" {
		activeID = d.Settings.ActiveProfile
	}
	dedupeKey := func(p store.Profile) string {
		return fmt.Sprintf("%s|%s:%d",
			strings.ToLower(strings.TrimSpace(string(p.Protocol))),
			strings.ToLower(strings.TrimSpace(p.Address)),
			p.Port,
		)
	}

	activeKey := ""
	if activeID != "" {
		for _, p := range d.Profiles {
			if p.ID == activeID {
				activeKey = dedupeKey(p)
				break
			}
		}
	}

	seen := make(map[string]string, len(d.Profiles))
	if activeKey != "" {
		seen[activeKey] = activeID
	}

	kept := make([]store.Profile, 0, len(d.Profiles))
	keptRefs := make(map[string]bool, len(d.Profiles))
	dropped := make(map[string]string) // droppedID -> survivorID
	droppedRefs := make([]string, 0)

	for _, p := range d.Profiles {
		key := dedupeKey(p)
		if p.ID == activeID {
			kept = append(kept, p)
			if p.SecretRef != "" {
				keptRefs[p.SecretRef] = true
			}
			continue
		}
		if survivorID, exists := seen[key]; exists {
			dropped[p.ID] = survivorID
			if p.SecretRef != "" {
				droppedRefs = append(droppedRefs, p.SecretRef)
			}
			continue
		}
		seen[key] = p.ID
		kept = append(kept, p)
		if p.SecretRef != "" {
			keptRefs[p.SecretRef] = true
		}
	}

	removedDup := len(dropped)
	if removedDup == 0 {
		return 0, nil
	}

	d.Profiles = kept
	if survivor, ok := dropped[d.Settings.ActiveProfile]; ok {
		d.Settings.ActiveProfile = survivor
	}
	for k, ob := range d.Settings.SceneRoutes {
		if nid, ok := strings.CutPrefix(ob, configgen.NodeTargetPrefix); ok {
			if survivor, isDropped := dropped[nid]; isDropped {
				d.Settings.SceneRoutes[k] = configgen.NodeTargetPrefix + survivor
			}
		}
	}
	for i := range d.Rules {
		if nid, ok := strings.CutPrefix(d.Rules[i].Outbound, configgen.NodeTargetPrefix); ok {
			if survivor, isDropped := dropped[nid]; isDropped {
				d.Rules[i].Outbound = configgen.NodeTargetPrefix + survivor
			}
		}
	}
	for i := range d.Groups {
		g := &d.Groups[i]
		nextMembers := make([]string, 0, len(g.Members))
		for _, m := range g.Members {
			if survivor, isDropped := dropped[m]; isDropped {
				m = survivor
			}
			if !slices.Contains(nextMembers, m) {
				nextMembers = append(nextMembers, m)
			}
		}
		g.Members = nextMembers
		if survivor, isDropped := dropped[g.Selected]; isDropped {
			g.Selected = survivor
		}
		if survivor, isDropped := dropped[g.Pinned]; isDropped {
			g.Pinned = survivor
		}
	}

	if err := s.store.Save(d); err != nil {
		return 0, fmt.Errorf("保存去重后的节点列表失败：%w", err)
	}
	for _, ref := range droppedRefs {
		if ref != "" && !keptRefs[ref] {
			_ = s.secrets.Delete(ref)
		}
	}
	if err := s.Load(); err != nil {
		return removedDup, fmt.Errorf("刷新节点列表失败：%w", err)
	}
	return removedDup, nil
}

// ProfileShareLink 读取节点凭据并导出通用分享链接。仅在用户点击复制分享链接时后台调用，不进入快照。
func (s *Service) ProfileShareLink(id string) <-chan string {
	out := make(chan string, 1)
	go func() {
		defer close(out)
		p, err := s.store.GetProfile(id)
		if err != nil {
			s.setProblem("NO_PROFILE", "找不到该节点", err)
			return
		}
		secret, err := s.secretOf(p)
		if err != nil {
			s.setProblem("SECRET_ERROR", "无法读取节点凭据", err)
			return
		}
		link, err := suburl.EncodeOutbound(outboundOf(p, secret))
		if err != nil {
			s.setProblem("SHARE_ERROR", err.Error(), nil)
			return
		}
		out <- link
	}()
	return out
}

// DeleteProfiles 删除节点及其凭据。
func (s *Service) DeleteProfiles(ids []string) {
	go func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		snap := s.state.Snapshot()
		for _, id := range ids {
			if id == snap.Active && snap.Phase == PhaseConnected {
				s.setProblem("NODE_IN_USE", "请先断开当前节点再删除", nil)
				return
			}
		}

		d, err := s.store.Load()
		if err != nil {
			s.setProblem("STORE_ERROR", "读取配置失败", err)
			return
		}
		drop := make(map[string]bool, len(ids))
		for _, id := range ids {
			drop[id] = true
		}
		kept := make([]store.Profile, 0, len(d.Profiles))
		refs := []string{}
		for _, profile := range d.Profiles {
			if drop[profile.ID] {
				refs = append(refs, profile.SecretRef)
			} else {
				kept = append(kept, profile)
			}
		}
		d.Profiles = kept
		if drop[d.Settings.ActiveProfile] {
			d.Settings.ActiveProfile = ""
		}
		for k, ob := range d.Settings.SceneRoutes {
			if nid, ok := strings.CutPrefix(ob, configgen.NodeTargetPrefix); ok && drop[nid] {
				delete(d.Settings.SceneRoutes, k)
			}
		}
		for i := range d.Rules {
			if nid, ok := strings.CutPrefix(d.Rules[i].Outbound, configgen.NodeTargetPrefix); ok && drop[nid] {
				d.Rules[i].Outbound = configgen.TagProxy
			}
		}
		// 先提交列表与选中项，再移除凭据。
		if err := s.store.Save(d); err != nil {
			s.setProblem("STORE_ERROR", "删除节点失败", err)
			return
		}
		for _, ref := range refs {
			if ref != "" {
				_ = s.secrets.Delete(ref)
			}
		}
		if err := s.Load(); err != nil {
			s.setProblem("STORE_ERROR", "读取配置失败", err)
		}
	}()
}
