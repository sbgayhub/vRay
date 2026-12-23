package policies

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app"
	"github.com/sbgayhub/vray/internal/app/policy"
	"github.com/sbgayhub/vray/internal/app/probe"
	xcore "github.com/sbgayhub/vray/internal/core"
	"github.com/sbgayhub/vray/internal/store"
	"github.com/sbgayhub/vray/internal/ui/regions"
)

// Browser 保存策略组浏览器的筛选、导航与健康探测状态。
type Browser struct {
	GroupQuery, MemberQuery, MemberKind             string
	LastGroupQuery, LastMemberQuery, LastMemberKind string
	NavigationGroup                                 string
	SortLatency                                     bool
	Trail                                           []string
	Navigation, Members                             ui.ListState
	Health                                          map[string]xcore.PolicyHealth
	NextHealth                                      time.Time
	HealthSince                                     time.Time
	HealthGroup                                     string
	Pending                                         <-chan policyHealthResult
}

type policyHealthResult struct {
	since  time.Time
	group  string
	health map[string]xcore.PolicyHealth
}

// 对现有核心观察器进行一次合并的按需读取。UI 从不等待引擎操作，离开此页面后也不会再安排工作。
func (p *Page) refreshPolicyHealth(c *ui.Context, snap app.Snapshot, svc *app.Service) {
	b := &p.Browser
	if b.Pending != nil {
		select {
		case result := <-b.Pending:
			b.Pending = nil
			if result.since.Equal(snap.Since) && result.group == snap.Settings.ActiveGroup {
				b.Health = result.health
			}
		default:
		}
	}
	if !b.HealthSince.Equal(snap.Since) || b.HealthGroup != snap.Settings.ActiveGroup {
		b.Health, b.NextHealth = nil, time.Time{}
		b.HealthSince, b.HealthGroup = snap.Since, snap.Settings.ActiveGroup
	}
	if snap.Phase != app.PhaseConnected || snap.Settings.ActiveGroup == "" {
		b.Health = nil
		return
	}
	c.After(2 * time.Second)
	if b.Pending != nil {
		c.After(100 * time.Millisecond)
	}
	if b.Pending != nil || c.Now().Before(b.NextHealth) {
		return
	}
	b.NextHealth = c.Now().Add(2 * time.Second)
	done := make(chan policyHealthResult, 1)
	b.Pending = done
	since, group := snap.Since, snap.Settings.ActiveGroup
	go func() {
		done <- policyHealthResult{since: since, group: group, health: svc.PolicyHealth()}
	}()
}

type policyIndex struct {
	groups  map[string]store.PolicyGroup
	nodes   map[string]app.ProfileView
	sources map[string]string
	used    map[string]bool
}

func indexPolicies(snap app.Snapshot) policyIndex {
	index := policyIndex{
		groups:  make(map[string]store.PolicyGroup, len(snap.Groups)),
		nodes:   make(map[string]app.ProfileView, len(snap.Profiles)),
		sources: make(map[string]string, len(snap.Sources)),
		used:    map[string]bool{},
	}
	for _, g := range snap.Groups {
		index.groups[g.ID] = g
	}
	for _, p := range snap.Profiles {
		index.nodes[p.ID] = p
	}
	for _, source := range snap.Sources {
		index.sources[source.ID] = source.Name
	}
	queue := []string{snap.Settings.ActiveGroup}
	for _, target := range snap.Settings.SceneRoutes {
		if gid, ok := strings.CutPrefix(target, "policy:"); ok && gid != "" {
			queue = append(queue, gid)
		}
	}
	for _, rule := range snap.Rules {
		if !rule.Enabled {
			continue
		}
		if gid, ok := strings.CutPrefix(rule.Outbound, "policy:"); ok && gid != "" {
			queue = append(queue, gid)
		}
	}
	for len(queue) > 0 {
		id := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		g, ok := index.groups[id]
		if !ok || index.used[id] {
			continue
		}
		index.used[id] = true
		if g.Type == "select" || g.Type == "fixed" {
			queue = append(queue, Selection(g))
		} else if g.Pinned != "" {
			queue = append(queue, g.Pinned)
		} else {
			queue = append(queue, EffectiveMembers(snap, g)...)
		}
	}
	return index
}

// EffectiveMembers 返回策略组在考虑 ExitCountry 出口国家锁定后的实际候选成员列表。
func EffectiveMembers(snap app.Snapshot, g store.PolicyGroup) []string {
	target := strings.TrimSpace(g.ExitCountry)
	if target == "" {
		return g.Members
	}
	nameByID := make(map[string]string, len(snap.Profiles))
	for _, p := range snap.Profiles {
		nameByID[p.ID] = p.Name
	}
	var out []string
	if len(g.Members) == 0 {
		for _, p := range snap.Profiles {
			effCountry := policy.EffectiveNodeCountry(p.Name, snap.NodeDetails[p.ID].Country)
			if policy.MatchExitCountry(effCountry, target) {
				out = append(out, p.ID)
			}
		}
		return out
	}
	for _, id := range g.Members {
		effCountry := policy.EffectiveNodeCountry(nameByID[id], snap.NodeDetails[id].Country)
		if policy.MatchExitCountry(effCountry, target) {
			out = append(out, id)
		}
	}
	return out
}

var countryNameHints = map[string][]string{
	"JP": {"tokyo", "osaka", "japan", "tyo", "osa", "日本", "东京", "大阪"},
	"HK": {"hong kong", "hongkong", "hkg", "香港"},
	"SG": {"singapore", "sgp", "新加坡", "狮城"},
	"US": {"america", "los angeles", "san jose", "seattle", "lax", "sjc", "美国", "洛杉矶", "圣何塞"},
	"KR": {"seoul", "korea", "icn", "韩国", "首尔"},
	"TW": {"taipei", "taiwan", "tpe", "台湾", "台北"},
	"GB": {"london", "britain", "lon", "英国", "伦敦"},
	"DE": {"frankfurt", "germany", "fra", "德国", "法兰克福"},
}

// excludedDriftNodes 找出名称疑似目标国家、但实测出口 IP 落在其他国家而被自动拦截剔除的漂移节点。
func excludedDriftNodes(snap app.Snapshot, g store.PolicyGroup) []app.ProfileView {
	code := regions.Code(g.ExitCountry)
	hints := countryNameHints[code]
	if code == "UN" || len(hints) == 0 {
		return nil
	}
	var drifted []app.ProfileView
	check := func(p app.ProfileView) {
		info := snap.NodeDetails[p.ID]
		if info.IP == "" || info.Country == "" || policy.MatchExitCountry(info.Country, g.ExitCountry) {
			return
		}
		lower := strings.ToLower(p.Name)
		for _, kw := range hints {
			if strings.Contains(lower, kw) {
				drifted = append(drifted, p)
				return
			}
		}
	}
	if len(g.Members) == 0 {
		for _, p := range snap.Profiles {
			check(p)
		}
		return drifted
	}
	byID := make(map[string]app.ProfileView, len(snap.Profiles))
	for _, p := range snap.Profiles {
		byID[p.ID] = p
	}
	for _, id := range g.Members {
		if p, ok := byID[id]; ok {
			check(p)
		}
	}
	return drifted
}

// index 返回当前状态的策略索引，并按状态版本号缓存。
//
// 组页与编辑弹窗每帧各调一次 indexPolicies（建 4 个 map 加一次 BFS）；
// 索引只取决于已提交的快照，而版本号在任何状态变更时递增，因此空闲帧
// 可以直接复用上一次的结果。
func (p *Page) index(svc *app.Service, snap app.Snapshot) policyIndex {
	ver := svc.State().Version()
	if ver == p.indexVer && p.indexCache.groups != nil {
		return p.indexCache
	}
	index := indexPolicies(snap)
	p.indexVer, p.indexCache = ver, index
	return index
}

func (index policyIndex) name(id string) string {
	if p, ok := index.nodes[id]; ok {
		return p.Name
	}
	if g, ok := index.groups[id]; ok {
		return g.Name
	}
	if id == "DIRECT" {
		return "DIRECT"
	}
	if id == "REJECT" || id == "REJECT-DROP" {
		return "REJECT"
	}
	return "成员已移除"
}

// Selection 返回策略组当前选中的成员；未设置时回退到首个成员。
func Selection(g store.PolicyGroup) string {
	if g.Selected != "" {
		return g.Selected
	}
	if len(g.Members) > 0 {
		return g.Members[0]
	}
	return ""
}

func (index policyIndex) path(id string) []string {
	path := []string{}
	seen := map[string]bool{}
	for range 64 {
		g, ok := index.groups[id]
		if !ok || (g.Type != "select" && g.Type != "fixed") {
			break
		}
		if seen[id] {
			path = append(path, "循环引用")
			break
		}
		seen[id] = true
		id = Selection(g)
		path = append(path, index.name(id))
	}
	return path
}

func (p *Page) openPolicy(id string, nested bool) {
	if id == p.SelectedGroup {
		return
	}
	if nested {
		if at := slices.Index(p.Browser.Trail, id); at >= 0 {
			p.Browser.Trail = p.Browser.Trail[:at]
		} else if len(p.Browser.Trail) < 32 {
			p.Browser.Trail = append(p.Browser.Trail, p.SelectedGroup)
		}
	} else {
		p.Browser.Trail = nil
	}
	p.SelectedGroup = id
	p.Browser.MemberQuery, p.Browser.MemberKind = "", ""
	p.Browser.Members.ScrollTo(0, ui.Start)
}

func (index policyIndex) filterGroups(groups []store.PolicyGroup, query string) []store.PolicyGroup {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return groups
	}
	result := []store.PolicyGroup{}
	for _, g := range groups {
		if strings.Contains(strings.ToLower(g.Name+" "+index.sources[g.SourceID]), q) {
			result = append(result, g)
		}
	}
	return result
}

func (b *Browser) filterMembers(snap app.Snapshot, index policyIndex, g store.PolicyGroup, latencies map[string]probe.Latency) []string {
	q := strings.ToLower(strings.TrimSpace(b.MemberQuery))
	pool := EffectiveMembers(snap, g)
	result := make([]string, 0, len(pool))
	for _, id := range pool {
		_, isGroup := index.groups[id]
		_, isNode := index.nodes[id]
		if b.MemberKind == "groups" && !isGroup {
			continue
		}
		if b.MemberKind == "nodes" && !isNode {
			continue
		}
		p := index.nodes[id]
		info := snap.NodeDetails[id]
		search := index.name(id) + " " + p.Protocol + " " + p.Address + " " + index.sources[p.SourceID] + " " + info.IP + " " + info.Country
		if q == "" || strings.Contains(strings.ToLower(search), q) {
			result = append(result, id)
		}
	}
	if b.SortLatency {
		slices.SortStableFunc(result, func(a, bid string) int {
			am, aok := b.delay(a, latencies)
			bm, bok := b.delay(bid, latencies)
			if aok && !bok {
				return -1
			}
			if bok && !aok {
				return 1
			}
			if !aok && !bok {
				return 0
			}
			if am < bm {
				return -1
			}
			if am > bm {
				return 1
			}
			return 0
		})
	}
	return result
}

func (b *Browser) delay(id string, latencies map[string]probe.Latency) (int64, bool) {
	if health, ok := b.Health[id]; ok {
		return health.Delay, health.Alive
	}
	latency := latencies[id]
	return latency.MS, latency.State == probe.OK
}

// DashboardExits 返回与当前状态匹配、可供仪表盘展示的策略出口信息。
func DashboardExits(snap app.Snapshot) xcore.PolicyExits {
	if snap.Phase == app.PhaseConnected && snap.Dashboard.PolicySince.Equal(snap.Since) &&
		snap.Dashboard.PolicyExits.GroupID == snap.Settings.ActiveGroup {
		return snap.Dashboard.PolicyExits
	}
	return xcore.PolicyExits{}
}
