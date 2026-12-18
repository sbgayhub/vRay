package app

import (
	"github.com/sbgayhub/vray/internal/store"
	"github.com/sbgayhub/vray/internal/suburl"
)

// ImportText parses share links or subscription content and saves the nodes.
// It returns immediately; the result appears in Snapshot.ImportAdded and ImportProblem.
func (s *Service) ImportText(text string) {
	s.Import(ImportInput{Text: text})
}

// importText executes the import; tests can call the surrounding service flow asynchronously.
func (s *Service) importText(text string) {
	if text == "" {
		s.setImport(0, "粘贴分享链接或订阅内容后再导入")
		return
	}

	res := suburl.ParseText(text)
	if len(res.Profiles) == 0 {
		msg := "没有可导入的节点"
		if len(res.Diagnostics) > 0 {
			msg = res.Diagnostics[0].Message
		}
		s.setImport(0, msg)
		return
	}

	// Credential-store I/O stays outside the service lock. Persist all profiles
	// in one read-modify-write under the lock rather than rewriting once per node.
	stored, policyNodes, err := s.prepareProfiles(res.Profiles, "")
	if err != nil {
		s.setImport(0, "保存节点失败："+TrimDetail(err.Error()))
		return
	}
	s.mu.Lock()
	d, err := s.store.Load()
	if err == nil {
		d.Profiles = append(d.Profiles, stored...)
		err = s.store.Save(d)
	}
	s.mu.Unlock()
	if err != nil {
		s.setImport(0, "保存节点失败："+TrimDetail(err.Error()))
		return
	}
	if len(res.Groups) > 0 {
		if err := s.appendGroups(res.Groups, "local:"+newID(), policyNodes); err != nil {
			s.setImport(len(res.Profiles), "保存策略组失败")
			return
		}
	}
	if err := s.Load(); err != nil {
		s.setImport(0, "读取配置失败："+TrimDetail(err.Error()))
		return
	}
	s.setImport(len(res.Profiles), "")
}

// prepareProfiles assigns IDs, stores credentials, and returns profiles ready
// for persistence plus the name-to-ID map used by subscription policy groups.
func (s *Service) prepareProfiles(profiles []store.Profile, sourceID string) ([]store.Profile, map[string]string, error) {
	stored := make([]store.Profile, 0, len(profiles))
	policyNodes := make(map[string]string, len(profiles))
	for i := range profiles {
		p := profiles[i]
		p.ID = newID()
		if sourceID != "" {
			p.SourceID = sourceID
		}
		policyNodes[p.Name] = p.ID
		p.RawOutbound = withoutOutboundSecret(p.RawOutbound)
		if p.SecretRef != "" {
			key := "profile/" + p.ID + "/secret"
			if err := s.secrets.Set(key, []byte(p.SecretRef)); err != nil {
				return nil, policyNodes, err
			}
			p.SecretRef = key
		}
		stored = append(stored, p)
	}
	return stored, policyNodes, nil
}

// appendGroups persists merged policy groups and refreshes the state snapshot.
func (s *Service) appendGroups(groups []store.PolicyGroup, sourceKey string, policyNodes map[string]string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, err := s.store.Load()
	if err == nil {
		d.Groups = mergePolicyGroups(d.Groups, groups, sourceKey, policyNodes)
		err = s.store.Save(d)
	}
	if err != nil {
		return err
	}
	return s.Load()
}
