package policy

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"

	"github.com/sbgayhub/vray/internal/core/configgen"
	"github.com/sbgayhub/vray/internal/store"
)

func MergeGroups(existing, incoming []store.PolicyGroup, sourceID string, nodes map[string]string) []store.PolicyGroup {
	result := []store.PolicyGroup{}
	old := map[string]store.PolicyGroup{}
	references := map[string]string{}
	for name, id := range nodes {
		references[name] = id
	}
	for _, g := range existing {
		if g.SourceID != sourceID {
			result = append(result, g)
		} else {
			old[g.ID] = g
		}
	}
	for _, g := range incoming {
		hash := sha256.Sum256([]byte(g.Name))
		references[g.Name] = "group:" + sourceID + ":" + hex.EncodeToString(hash[:8])
	}
	for _, g := range incoming {
		g.ID, g.SourceID = references[g.Name], sourceID
		members := []string{}
		for _, member := range g.Members {
			if id := references[member]; id != "" {
				members = append(members, id)
			} else if member == "DIRECT" || member == "REJECT" || member == "REJECT-DROP" {
				members = append(members, member)
			}
		}
		g.Members = members
		g.Selected = old[g.ID].Selected
		if !slices.Contains(members, g.Selected) {
			g.Selected = ""
			if len(members) > 0 {
				g.Selected = members[0]
			}
		}
		g.Pinned = old[g.ID].Pinned
		if g.Pinned != "" && !slices.Contains(members, g.Pinned) {
			g.Pinned = ""
		}
		result = append(result, g)
	}
	return result
}

func CloneGroups(groups []store.PolicyGroup) []store.PolicyGroup {
	out := make([]store.PolicyGroup, len(groups))
	for i := range groups {
		out[i] = groups[i]
		out[i].Members = append([]string(nil), groups[i].Members...)
	}
	return out
}

func Editable(g store.PolicyGroup) bool {
	return strings.HasPrefix(g.ID, "custom:") || strings.HasPrefix(g.SourceID, "local:")
}

func ValidGroupType(kind string) bool {
	switch kind {
	case "select", "fixed", "url-test", "least-load", "fallback", "load-balance":
		return true
	default:
		return false
	}
}

func BuiltinTarget(id string) bool {
	return id == "DIRECT" || id == "REJECT" || id == "REJECT-DROP"
}

func HasCycle(groups []store.PolicyGroup) bool {
	byID := make(map[string]store.PolicyGroup, len(groups))
	for _, group := range groups {
		byID[group.ID] = group
	}
	state := make(map[string]uint8, len(groups))
	var visit func(string) bool
	visit = func(id string) bool {
		if BuiltinTarget(id) {
			return false
		}
		if _, ok := byID[id]; !ok {
			return false
		}
		switch state[id] {
		case 1:
			return true
		case 2:
			return false
		}
		state[id] = 1
		for _, member := range byID[id].Members {
			if visit(member) {
				return true
			}
		}
		state[id] = 2
		return false
	}
	for id := range byID {
		if visit(id) {
			return true
		}
	}
	return false
}

// 手动分组中未选中的分支不会影响当前出站。自动分组依赖每个成员；
// visited 集合同时用于限制循环。
func DependsOn(groups []store.PolicyGroup, root, target string) bool {
	if root == "" {
		return false
	}
	byID := make(map[string]store.PolicyGroup, len(groups))
	for _, g := range groups {
		byID[g.ID] = g
	}
	seen := map[string]bool{}
	var visit func(string) bool
	visit = func(id string) bool {
		if id == target {
			return true
		}
		if seen[id] {
			return false
		}
		seen[id] = true
		g, ok := byID[id]
		if !ok {
			return false
		}
		if g.Type == "select" || g.Type == "fixed" {
			selected := g.Selected
			if selected == "" && len(g.Members) > 0 {
				selected = g.Members[0]
			}
			return visit(selected)
		}
		for _, member := range g.Members {
			if visit(member) {
				return true
			}
		}
		return false
	}
	return visit(root)
}

func RoutingDependsOn(d store.Data, groups []store.PolicyGroup, activeGroup, target string) bool {
	if DependsOn(groups, activeGroup, target) {
		return true
	}
	for _, ob := range d.Settings.SceneRoutes {
		if gid, ok := strings.CutPrefix(ob, configgen.PolicyTargetPrefix); ok && DependsOn(groups, gid, target) {
			return true
		}
	}
	for _, r := range d.Rules {
		if !r.Enabled {
			continue
		}
		if gid, ok := strings.CutPrefix(r.Outbound, configgen.PolicyTargetPrefix); ok && DependsOn(groups, gid, target) {
			return true
		}
	}
	return false
}

func ValidOutboundTarget(target string, d store.Data) bool {
	switch target {
	case configgen.TagDirect, configgen.TagProxy, configgen.TagBlock:
		return true
	}
	if gid, ok := strings.CutPrefix(target, configgen.PolicyTargetPrefix); ok && gid != "" {
		for _, g := range d.Groups {
			if g.ID == gid {
				return true
			}
		}
		return false
	}
	if nid, ok := strings.CutPrefix(target, configgen.NodeTargetPrefix); ok && nid != "" {
		for _, p := range d.Profiles {
			if p.ID == nid {
				return true
			}
		}
		return false
	}
	return false
}
