package app

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/sbgayhub/vray/internal/core/configgen"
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
