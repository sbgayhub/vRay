package configgen

import (
	"fmt"
	"strings"
)

const PolicyNodePrefix = "policy-node:"
const PolicyTargetPrefix = "policy:"
const NodeTargetPrefix = "node:"

type PolicyNode struct {
	ID       string
	Outbound Outbound
}
type PolicyGroup struct {
	ID, Name, Type, Selected, Pinned string
	Members                          []string
}
type PolicyLabel struct{ ID, Tag, Name, Protocol string }
type FallbackPolicy struct {
	Tag     string
	Members []string
}
type PolicyMetadata struct {
	Default   PolicyRoute       `json:"default"`
	Nodes     []PolicyLabel     `json:"nodes,omitempty"`
	Fallbacks []FallbackPolicy  `json:"fallbacks,omitempty"`
	Pins      map[string]string `json:"pins,omitempty"`
}

type PolicyRoute struct {
	GroupID, Tag, Kind, Fallback string
	Balanced                     bool
}
type policyBalancer struct {
	Tag         string   `json:"tag"`
	Selector    []string `json:"selector"`
	FallbackTag string   `json:"fallbackTag,omitempty"`
	Strategy    struct {
		Type string `json:"type"`
	} `json:"strategy"`
}
type policyTarget struct {
	tag      string
	kind     string
	balanced bool
	leaves   []string
}

func applyPolicies(cfg *config, in Input) error {
	if in.Settings.RoutingMode == "direct" {
		return nil
	}
	hasCustomRuleTargets := false
	for _, r := range cfg.Routing.Rules {
		if strings.HasPrefix(r.OutboundTag, PolicyTargetPrefix) || strings.HasPrefix(r.OutboundTag, NodeTargetPrefix) {
			hasCustomRuleTargets = true
			break
		}
	}
	hasTopLevelDialerProxy := in.Active.DialerProxy != ""
	if !hasTopLevelDialerProxy {
		for _, o := range in.Others {
			if o.DialerProxy != "" {
				hasTopLevelDialerProxy = true
				break
			}
		}
	}
	if in.ActivePolicy == "" && !hasCustomRuleTargets && !hasTopLevelDialerProxy {
		return nil
	}
	if in.ActivePolicy != "" || hasCustomRuleTargets {
		cfg.Policies = &PolicyMetadata{}
	}
	groups := map[string]PolicyGroup{}
	for _, g := range in.PolicyGroups {
		groups[g.ID] = g
	}
	nodes := map[string]Outbound{}
	for _, n := range in.PolicyNodes {
		nodes[n.ID] = n.Outbound
	}
	resolved := map[string]policyTarget{}
	visiting := map[string]bool{}
	included := map[string]bool{}
	var visit func(string) (policyTarget, error)
	visit = func(id string) (policyTarget, error) {
		if id == "DIRECT" {
			return policyTarget{tag: TagDirect, leaves: []string{TagDirect}}, nil
		}
		if id == "REJECT" || id == "REJECT-DROP" {
			return policyTarget{tag: TagBlock, leaves: []string{TagBlock}}, nil
		}
		if target, ok := resolved[id]; ok {
			return target, nil
		}
		if node, ok := nodes[id]; ok {
			if visiting[id] || len(visiting) > 64 {
				return policyTarget{}, fmt.Errorf("链式代理存在循环引用")
			}
			tag := PolicyNodePrefix + id
			if !included[id] {
				visiting[id] = true
				defer delete(visiting, id)
				if node.DialerProxy != "" {
					refID := normalizeDialerProxyID(node.DialerProxy)
					if _, isPolicyNode := nodes[refID]; isPolicyNode {
						dialTarget, err := visit(refID)
						if err != nil {
							return policyTarget{}, err
						}
						if !dialTarget.balanced {
							node.DialerProxy = dialTarget.tag
						}
					} else if _, isGroup := groups[refID]; isGroup {
						dialTarget, err := visit(refID)
						if err != nil {
							return policyTarget{}, err
						}
						if !dialTarget.balanced {
							node.DialerProxy = dialTarget.tag
						}
					}
				}
				cfg.Outbounds = append(cfg.Outbounds, buildProxy(tag, node, in.Settings))
				included[id] = true
				if cfg.Policies != nil {
					cfg.Policies.Nodes = append(cfg.Policies.Nodes, PolicyLabel{ID: id, Tag: tag, Name: node.Name, Protocol: node.Protocol})
				}
			}
			return policyTarget{tag: tag, leaves: []string{tag}}, nil
		}
		g, ok := groups[id]
		if !ok {
			return policyTarget{}, fmt.Errorf("策略组引用了不存在或不可连接的成员")
		}
		if visiting[id] || len(visiting) > 64 {
			return policyTarget{}, fmt.Errorf("策略组存在循环引用")
		}
		visiting[id] = true
		defer delete(visiting, id)
		if g.Type == "select" || g.Type == "fixed" {
			member := g.Selected
			if member == "" && len(g.Members) > 0 {
				member = g.Members[0]
			}
			target, err := visit(member)
			if err == nil {
				resolved[id] = target
			}
			return target, err
		}
		members := []string{}
		seen := map[string]bool{}
		for _, member := range g.Members {
			target, err := visit(member)
			if err != nil {
				continue
			}
			for _, leaf := range target.leaves {
				if !seen[leaf] && leaf != TagBlock {
					seen[leaf] = true
					members = append(members, leaf)
				}
			}
		}
		if len(members) == 0 {
			return policyTarget{}, fmt.Errorf("策略组没有可连接的成员")
		}
		b := policyBalancer{Tag: "policy:" + id, Selector: members, FallbackTag: members[0]}
		b.Strategy.Type = "roundRobin"
		switch g.Type {
		case "url-test":
			b.Strategy.Type = "leastPing"
		case "least-load":
			b.Strategy.Type = "leastLoad"
		}
		if g.Type == "fallback" && cfg.Policies != nil {
			cfg.Policies.Fallbacks = append(cfg.Policies.Fallbacks, FallbackPolicy{Tag: b.Tag, Members: members})
		}
		if g.Pinned != "" && cfg.Policies != nil {
			if pinnedTarget, pinErr := visit(g.Pinned); pinErr == nil && !pinnedTarget.balanced && seen[pinnedTarget.tag] {
				if cfg.Policies.Pins == nil {
					cfg.Policies.Pins = map[string]string{}
				}
				cfg.Policies.Pins[b.Tag] = pinnedTarget.tag
			}
		}
		cfg.Routing.Balancers = append(cfg.Routing.Balancers, b)
		target := policyTarget{tag: b.Tag, kind: g.Type, balanced: true, leaves: members}
		resolved[id] = target
		return target, nil
	}

	// 解析顶层 Active / Others 出站中的 DialerProxy：若指向 PolicyNodes 中的节点，
	// 自动将该跳板节点编入 Outbounds 并改写为对应出站 tag。
	initialCount := len(cfg.Outbounds)
	for i := 0; i < initialCount; i++ {
		ss := cfg.Outbounds[i].StreamSettings
		if ss == nil || ss.Sockopt == nil || ss.Sockopt.DialerProxy == "" {
			continue
		}
		refID := normalizeDialerProxyID(ss.Sockopt.DialerProxy)
		if _, isPolicyNode := nodes[refID]; isPolicyNode {
			dialTarget, err := visit(refID)
			if err != nil {
				return err
			}
			if !dialTarget.balanced {
				ss.Sockopt.DialerProxy = dialTarget.tag
			}
		}
	}

	var defaultTarget policyTarget
	hasDefaultPolicy := in.ActivePolicy != ""
	if hasDefaultPolicy {
		var err error
		defaultTarget, err = visit(in.ActivePolicy)
		if err != nil {
			return err
		}
		cfg.Policies.Default = PolicyRoute{GroupID: in.ActivePolicy, Tag: defaultTarget.tag, Kind: defaultTarget.kind, Balanced: defaultTarget.balanced}
		if len(defaultTarget.leaves) > 0 {
			cfg.Policies.Default.Fallback = defaultTarget.leaves[0]
		}
	}

	applyTargetToRule := func(r *routingRule, t policyTarget) {
		r.OutboundTag = ""
		r.BalancerTag = ""
		if t.balanced {
			r.BalancerTag = t.tag
		} else {
			r.OutboundTag = t.tag
		}
	}

	for i := range cfg.Routing.Rules {
		ob := cfg.Routing.Rules[i].OutboundTag
		switch {
		case strings.HasPrefix(ob, PolicyTargetPrefix):
			gid := strings.TrimPrefix(ob, PolicyTargetPrefix)
			t, err := visit(gid)
			if err != nil {
				return err
			}
			applyTargetToRule(&cfg.Routing.Rules[i], t)
		case strings.HasPrefix(ob, NodeTargetPrefix):
			nid := strings.TrimPrefix(ob, NodeTargetPrefix)
			t, err := visit(nid)
			if err != nil {
				return err
			}
			applyTargetToRule(&cfg.Routing.Rules[i], t)
		case ob == TagProxy && hasDefaultPolicy:
			applyTargetToRule(&cfg.Routing.Rules[i], defaultTarget)
		}
	}

	if hasDefaultPolicy {
		rule := routingRule{Type: "field", RuleTag: "policy-default", Network: "tcp,udp"}
		applyTargetToRule(&rule, defaultTarget)
		replaced := false
		for i := range cfg.Routing.Rules {
			if cfg.Routing.Rules[i].RuleTag == "mode-global" {
				cfg.Routing.Rules[i] = rule
				replaced = true
			}
		}
		if !replaced {
			cfg.Routing.Rules = append(cfg.Routing.Rules, rule)
		}
	}
	return nil
}
