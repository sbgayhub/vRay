package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sbgayhub/vray/internal/app/probe"
	"github.com/sbgayhub/vray/internal/core/configgen"
	"github.com/sbgayhub/vray/internal/store"
)

type directRoutingConfig struct {
	Policies         json.RawMessage `json:"vrayPolicies"`
	Observatory      json.RawMessage `json:"observatory"`
	BurstObservatory json.RawMessage `json:"burstObservatory"`
	Outbounds        []struct {
		Tag string `json:"tag"`
	} `json:"outbounds"`
	Routing struct {
		Balancers []json.RawMessage `json:"balancers"`
		Rules     []struct {
			RuleTag     string `json:"ruleTag"`
			OutboundTag string `json:"outboundTag"`
			BalancerTag string `json:"balancerTag"`
		} `json:"rules"`
	} `json:"routing"`
}

func requireDirectPolicyFreeConfig(t *testing.T, raw []byte, target string) {
	t.Helper()
	var cfg directRoutingConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatalf("decode config: %v\n%s", err, raw)
	}
	if len(cfg.Policies) > 0 {
		t.Fatalf("direct mode config contains policy metadata: %s", cfg.Policies)
	}
	if len(cfg.Routing.Balancers) > 0 {
		t.Fatalf("direct mode config contains policy balancers: %+v", cfg.Routing.Balancers)
	}
	if len(cfg.Observatory) > 0 || len(cfg.BurstObservatory) > 0 {
		t.Fatal("direct mode config enabled a background probe")
	}
	for _, outbound := range cfg.Outbounds {
		if strings.HasPrefix(outbound.Tag, configgen.PolicyNodePrefix) {
			t.Fatalf("direct mode config contains policy node outbound %q", outbound.Tag)
		}
	}
	foundDirect := false
	for _, rule := range cfg.Routing.Rules {
		if rule.OutboundTag == target || rule.BalancerTag == target || rule.RuleTag == "rule-rule-1" {
			t.Fatalf("direct mode config emitted rule target %q: %+v", target, rule)
		}
		if rule.RuleTag == "mode-direct" {
			foundDirect = rule.OutboundTag == configgen.TagDirect
		}
	}
	if !foundDirect {
		t.Fatalf("direct mode config is missing the mode-direct fallback rule: %s", raw)
	}
}

func seedDirectRuleService(t *testing.T, outbound string) (*Service, *FakeEngine) {
	t.Helper()
	svc, engine := newTestService(t)
	active := testProfile()
	active.ID, active.Name = "p1", "active-node"
	if err := svc.AddTestProfile(active, "11111111-2222-3333-4444-555555555555"); err != nil {
		t.Fatal(err)
	}
	referenced := testProfile()
	referenced.ID, referenced.Name, referenced.Address = "p2", "referenced-node", "referenced.example.com"
	if err := svc.AddTestProfile(referenced, ""); err != nil {
		t.Fatal(err)
	}
	d, err := svc.store.Load()
	if err != nil {
		t.Fatal(err)
	}
	d.Settings.RoutingMode = "direct"
	d.Settings.ActiveProfile = active.ID
	d.Groups = []store.PolicyGroup{{
		ID: "cycle", Name: "循环组", Type: "select",
		Members: []string{"cycle"}, Selected: "cycle",
	}}
	d.Rules = []store.Rule{{
		ID: "rule-1", Name: "目标规则", Enabled: true,
		Domains: []string{"domain:target.example"}, Outbound: outbound,
	}}
	if err := svc.store.Save(d); err != nil {
		t.Fatal(err)
	}
	if err := svc.Load(); err != nil {
		t.Fatal(err)
	}
	return svc, engine
}

func TestDirectRoutingModeSkipsPolicyPreparationForRuleTargets(t *testing.T) {
	for _, tt := range []struct {
		name     string
		outbound string
	}{
		{name: "policy rule", outbound: configgen.PolicyTargetPrefix + "cycle"},
		{name: "node rule", outbound: configgen.NodeTargetPrefix + "p2"},
	} {
		t.Run(tt.name+"/connect", func(t *testing.T) {
			svc, engine := seedDirectRuleService(t, tt.outbound)
			if err := svc.connectForTest("p1"); err != nil {
				t.Fatalf("direct connect failed for %s: %v", tt.outbound, err)
			}
			t.Cleanup(func() { _ = svc.disconnectLocked() })
			snap := svc.State().Snapshot()
			if snap.Phase != PhaseConnected || !engine.Running() {
				t.Fatalf("phase = %s, running = %v, want connected (problem %+v)", snap.Phase, engine.Running(), snap.Problem)
			}
			if len(svc.policyCounterNodes) != 0 {
				t.Fatalf("direct connect prepared policy counter nodes: %v", svc.policyCounterNodes)
			}
			requireDirectPolicyFreeConfig(t, engine.Config(), tt.outbound)
		})
		t.Run(tt.name+"/preview", func(t *testing.T) {
			svc, _ := seedDirectRuleService(t, tt.outbound)
			preview, err := svc.PreviewXrayConfig("all", false)
			if err != nil {
				t.Fatalf("direct preview failed for %s: %v", tt.outbound, err)
			}
			requireDirectPolicyFreeConfig(t, []byte(preview), tt.outbound)
		})
	}
}

func connectedPolicyService(t *testing.T, active string) (*Service, *FakeEngine) {
	t.Helper()
	svc, engine := newTestService(t)
	for _, id := range []string{"p1", "p2", "p3"} {
		p := testProfile()
		p.ID = id
		if err := svc.AddTestProfile(p, "uuid"); err != nil {
			t.Fatal(err)
		}
	}
	d, err := svc.store.Load()
	if err != nil {
		t.Fatal(err)
	}
	d.Groups = []store.PolicyGroup{
		{ID: "root", Type: "select", Selected: "left", Members: []string{"left", "right"}},
		{ID: "left", Type: "select", Selected: "p1", Members: []string{"p1", "p2", "p3"}},
		{ID: "right", Type: "select", Selected: "p2", Members: []string{"p1", "p2", "p3"}},
		{ID: "auto", Type: "url-test", Members: []string{"left", "right"}},
	}
	d.Settings.ActiveGroup = active
	if err := svc.store.Save(d); err != nil {
		t.Fatal(err)
	}
	if err := svc.Load(); err != nil {
		t.Fatal(err)
	}
	if err := svc.connectForTest("p1"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.disconnectLocked() })
	return svc, engine
}

func TestPolicyChangesOnlyReconnectWhenEffectiveOutboundChanges(t *testing.T) {
	svc, engine := connectedPolicyService(t, "root")
	for _, operation := range []struct {
		group, member string
		activate      bool
	}{
		{group: "root", activate: true},
		{group: "left", member: "p1"},
		{group: "right", member: "p3"},
	} {
		awaitOperation(t, svc.SetPolicy(operation.group, operation.member, operation.activate))
	}
	if starts, stops := engine.Counts(); starts != 1 || stops != 0 {
		t.Fatalf("unchanged or inactive policies interrupted the connection: %d/%d", starts, stops)
	}
	awaitOperation(t, svc.SetPolicy("left", "p2", false))
	if starts, stops := engine.Counts(); starts != 2 || stops != 1 {
		t.Fatalf("selected nested group did not reconnect exactly once: %d/%d", starts, stops)
	}
	if snap := svc.state.Snapshot(); snap.Settings.ActiveGroup != "root" || snap.Phase != PhaseConnected {
		t.Fatal("changing a nested choice replaced the default group")
	}
	awaitOperation(t, svc.SetPolicy("right", "", true))
	awaitOperation(t, svc.SetPolicy("right", "", true))
	if starts, stops := engine.Counts(); starts != 3 || stops != 2 {
		t.Fatalf("re-selecting the same default interrupted the connection: %d/%d", starts, stops)
	}
}

func TestAutomaticPolicyDependsOnAllBranches(t *testing.T) {
	svc, engine := connectedPolicyService(t, "auto")
	awaitOperation(t, svc.SetPolicy("right", "p3", false))
	if starts, stops := engine.Counts(); starts != 2 || stops != 1 {
		t.Fatal("automatic group did not apply its nested member change")
	}
}

func TestPolicyChoicesInDirectModeDoNotReconnect(t *testing.T) {
	svc, engine := connectedPolicyService(t, "root")
	if err := svc.disconnectLocked(); err != nil {
		t.Fatal(err)
	}
	d, err := svc.store.Load()
	if err != nil {
		t.Fatal(err)
	}
	d.Settings.RoutingMode = "direct"
	if err := svc.store.Save(d); err != nil {
		t.Fatal(err)
	}
	if err := svc.Load(); err != nil {
		t.Fatal(err)
	}
	if err := svc.connectForTest("p1"); err != nil {
		t.Fatal(err)
	}
	starts, stops := engine.Counts()
	awaitOperation(t, svc.SetPolicy("left", "p2", false))
	awaitOperation(t, svc.SetPolicy("right", "", true))
	if nextStarts, nextStops := engine.Counts(); nextStarts != starts || nextStops != stops {
		t.Fatal("saved policy choices interrupted a direct connection")
	}
}

func TestPolicyProbeDeduplicatesMembersAndProbesHysteria2ViaHTTP(t *testing.T) {
	svc, _ := newTestService(t)
	for _, id := range []string{"p1", "p2", "hy"} {
		p := testProfile()
		p.ID = id
		p.Address = id + ".invalid"
		if id == "hy" {
			p.Protocol = store.ProtoHysteria2
		}
		if err := svc.AddTestProfile(p, "secret"); err != nil {
			t.Fatal(err)
		}
	}
	d, _ := svc.store.Load()
	d.Groups = []store.PolicyGroup{
		{ID: "root", Type: "select", Members: []string{"p1", "child", "hy"}},
		{ID: "child", Type: "select", Members: []string{"p1", "p2", "hy", "root"}},
	}
	if err := svc.store.Save(d); err != nil {
		t.Fatal(err)
	}
	if err := svc.Load(); err != nil {
		t.Fatal(err)
	}
	addresses := make(chan string, 4)
	httpProbes := make(chan string, 4)
	runner := svc.Prober()
	runner.Dial = func(_ context.Context, address string) (net.Conn, error) {
		addresses <- address
		a, b := net.Pipe()
		_ = b.Close()
		return a, nil
	}
	runner.HTTPClientForNode = func(_ context.Context, prof store.Profile) (*http.Client, func(), error) {
		httpProbes <- prof.ID + ":" + string(prof.Protocol)
		return &http.Client{Transport: sourceRoundTrip(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusNoContent,
				Header:     make(http.Header),
				Body:       http.NoBody,
				Request:    r,
			}, nil
		})}, func() {}, nil
	}
	awaitOperation(t, svc.TestPolicy("root"))
	runner.Wait()
	close(addresses)
	close(httpProbes)
	got := make(map[string]bool, 2)
	dials := 0
	for address := range addresses {
		got[address] = true
		dials++
	}
	if dials != 2 || len(got) != 2 || !got["p1.invalid:443"] || !got["p2.invalid:443"] {
		t.Fatalf("TCP probes = %d %v, want p1/p2 once each", dials, got)
	}
	var probes []string
	for entry := range httpProbes {
		probes = append(probes, entry)
	}
	if len(probes) != 1 || probes[0] != "hy:hysteria2" {
		t.Fatalf("HTTP probes = %v, want deduplicated Hysteria2 only", probes)
	}
	for _, id := range []string{"p1", "p2", "hy"} {
		if result := runner.Result(id); result.State != probe.OK {
			t.Fatalf("probe result for %s = %+v, want ok", id, result)
		}
	}
	if svc.State().Snapshot().Settings.ActiveGroup != "" {
		t.Fatal("probing changed the active policy")
	}
}

func TestPolicyProbeLimitCountsAllProtocols(t *testing.T) {
	svc, _ := newTestService(t)
	d, err := svc.store.Load()
	if err != nil {
		t.Fatal(err)
	}
	profiles := make([]store.Profile, 0, 257)
	members := make([]string, 0, 257)
	for i := range 257 {
		id := fmt.Sprintf("p%d", i)
		p := testProfile()
		p.ID, p.Name, p.Address = id, id, id+".invalid"
		if i%2 == 0 {
			p.Protocol = store.ProtoHysteria2
		}
		profiles = append(profiles, p)
		members = append(members, id)
	}
	d.Profiles = profiles
	d.Groups = []store.PolicyGroup{{ID: "root", Type: "select", Members: members}}
	if err := svc.store.Save(d); err != nil {
		t.Fatal(err)
	}
	if err := svc.Load(); err != nil {
		t.Fatal(err)
	}
	runner := svc.Prober()
	runner.Dial = func(context.Context, string) (net.Conn, error) {
		t.Error("oversized group must not dial")
		return nil, fmt.Errorf("unexpected dial")
	}
	runner.HTTPClientForNode = func(context.Context, store.Profile) (*http.Client, func(), error) {
		t.Error("oversized group must not probe HTTP")
		return nil, nil, fmt.Errorf("unexpected HTTP probe")
	}
	awaitOperation(t, svc.TestPolicy("root"))
	if got := svc.State().Snapshot().GroupResult; !strings.Contains(got, "256") || strings.Contains(got, "TCP") {
		t.Fatalf("GroupResult = %q, want protocol-neutral 256 limit message", got)
	}
	if runner.Running() {
		t.Fatal("oversized group started a probe run")
	}
}

func TestSubscriptionGroupsPersistSelectionsAndRemoveWithSource(t *testing.T) {
	const body = `proxies:
  - {name: A, type: vless, server: 127.0.0.1, port: 443, uuid: 11111111-2222-3333-4444-555555555555}
  - {name: B, type: vless, server: 127.0.0.1, port: 444, uuid: 11111111-2222-3333-4444-555555555555}
proxy-groups:
  - {name: Main, type: select, proxies: [A, B, DIRECT]}
`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(body)) }))
	defer server.Close()
	svc, _ := newTestService(t)
	before := svc.state.Snapshot().Version
	svc.Import(ImportInput{Text: server.URL})
	sn := waitImport(t, svc, before)
	if len(sn.Groups) != 1 || len(sn.Groups[0].Members) != 3 {
		t.Fatalf("groups not imported: %+v", sn.Groups)
	}
	g := sn.Groups[0]
	member := g.Members[1]
	awaitOperation(t, svc.SetPolicy(g.ID, member, true))
	if svc.state.Snapshot().Settings.ActiveGroup != g.ID {
		t.Fatal("default group was not persisted")
	}
	d, err := svc.store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if d.Groups[0].Selected != member || d.Settings.ActiveGroup != g.ID {
		t.Fatal("saved selection missing")
	}
	awaitOperation(t, svc.RefreshSource(g.SourceID))
	sn = svc.state.Snapshot()
	if sn.Groups[0].ID != g.ID || sn.Groups[0].Selected != member {
		t.Fatal("refresh lost stable group/node references")
	}
	clone := sn
	clone.Groups[0].Members[0] = "corrupt"
	if svc.state.Snapshot().Groups[0].Members[0] == "corrupt" {
		t.Fatal("snapshot leaked group members")
	}
	awaitOperation(t, svc.DeleteSource(g.SourceID, false))
	d, _ = svc.store.Load()
	if len(d.Groups) != 0 || d.Settings.ActiveGroup != "" || len(d.Profiles) != 2 {
		t.Fatal("group cleanup damaged retained nodes")
	}
}

func TestPolicyCycleDoesNotHang(t *testing.T) {
	svc, _ := newTestService(t)
	d, _ := svc.store.Load()
	d.Groups = []store.PolicyGroup{{ID: "a", Type: "select", Members: []string{"b"}, Selected: "b"}, {ID: "b", Type: "select", Members: []string{"a"}, Selected: "a"}}
	d.Settings.ActiveGroup = "a"
	if err := svc.store.Save(d); err != nil {
		t.Fatal(err)
	}
	if err := svc.AddTestProfile(testProfile(), "uuid"); err != nil {
		t.Fatal(err)
	}
	svc.Connect("p1")
	waitPhase(t, svc, PhaseFailed)
	if p := svc.state.Snapshot().Problem; p == nil || p.Code != "POLICY_INVALID" {
		t.Fatal("cycle was not rejected")
	}
}

func TestCustomPolicyGroupCreateEditDeleteAndReconnect(t *testing.T) {
	svc, engine := newTestService(t)
	for _, id := range []string{"p1", "p2", "p3"} {
		profile := testProfile()
		profile.ID = id
		profile.Name = id
		if err := svc.AddTestProfile(profile, "uuid"); err != nil {
			t.Fatal(err)
		}
	}

	awaitOperation(t, svc.SavePolicyGroup(PolicyGroupEdit{
		Name: "固定日本出口", Type: "url-test", URL: "https://example.com/generate_204",
		Interval: 120, Members: []string{"p1", "p2"},
	}))
	snap := svc.state.Snapshot()
	if len(snap.Groups) != 1 {
		t.Fatalf("custom group not created: %+v", snap.Groups)
	}
	group := snap.Groups[0]
	if group.ID == "" || group.SourceID == "" || group.Type != "url-test" ||
		group.Interval != 120 || group.URL != "https://example.com/generate_204" {
		t.Fatalf("custom group fields = %+v", group)
	}
	if !strings.HasPrefix(group.ID, "custom:") || !strings.HasPrefix(group.SourceID, "custom:") {
		t.Fatalf("custom group lacks a persistent namespace: %+v", group)
	}

	awaitOperation(t, svc.SavePolicyGroup(PolicyGroupEdit{
		ID: group.ID, Name: "日本容灾", Type: "fallback", Interval: 30,
		Members: []string{"p3", "p2", "p1"},
	}))
	snap = svc.state.Snapshot()
	if len(snap.Groups) != 1 || snap.Groups[0].Name != "日本容灾" ||
		snap.Groups[0].Type != "fallback" || fmt.Sprint(snap.Groups[0].Members) != "[p3 p2 p1]" {
		t.Fatalf("custom group edit lost order or type: %+v", snap.Groups)
	}

	awaitOperation(t, svc.SavePolicyGroup(PolicyGroupEdit{
		Name: "子策略", Type: "select", Members: []string{"p1"}, Selected: "p1",
	}))
	snap = svc.state.Snapshot()
	child := snap.Groups[1]
	if child.ID == "" || !strings.HasPrefix(child.ID, "custom:") {
		t.Fatalf("second custom group not created: %+v", snap.Groups)
	}

	d, err := svc.store.Load()
	if err != nil {
		t.Fatal(err)
	}
	for i := range d.Groups {
		if d.Groups[i].ID == group.ID {
			d.Groups[i].Members = []string{child.ID, "p2"}
		}
	}
	d.Settings.ActiveGroup = group.ID
	if err := svc.store.Save(d); err != nil {
		t.Fatal(err)
	}
	if err := svc.Load(); err != nil {
		t.Fatal(err)
	}
	if err := svc.connectForTest("p1"); err != nil {
		t.Fatal(err)
	}
	starts, stops := engine.Counts()
	awaitOperation(t, svc.DeletePolicyGroup(child.ID))
	snap = svc.state.Snapshot()
	if len(snap.Groups) != 1 || fmt.Sprint(snap.Groups[0].Members) != "[p2]" {
		t.Fatalf("delete did not remove nested references: %+v", snap.Groups)
	}
	if nextStarts, nextStops := engine.Counts(); nextStarts != starts+1 || nextStops != stops+1 {
		t.Fatalf("deleting an active-path group reconnect count = %d/%d, want %d/%d",
			nextStarts, nextStops, starts+1, stops+1)
	}
	if snap.Phase != PhaseConnected {
		t.Fatalf("connection did not recover after deleting a nested group: %+v", snap.Problem)
	}
}

func TestPolicyGroupEditorRejectsCyclesAndReadOnlyGroups(t *testing.T) {
	svc, _ := newTestService(t)
	profile := testProfile()
	profile.ID = "p1"
	if err := svc.AddTestProfile(profile, "uuid"); err != nil {
		t.Fatal(err)
	}
	awaitOperation(t, svc.SavePolicyGroup(PolicyGroupEdit{
		Name: "A", Type: "select", Members: []string{"p1"}, Selected: "p1",
	}))
	awaitOperation(t, svc.SavePolicyGroup(PolicyGroupEdit{
		Name: "B", Type: "select", Members: []string{"p1"}, Selected: "p1",
	}))
	snap := svc.state.Snapshot()
	a, b := snap.Groups[0], snap.Groups[1]
	awaitOperation(t, svc.SavePolicyGroup(PolicyGroupEdit{
		ID: a.ID, Name: "A", Type: "select", Members: []string{b.ID}, Selected: b.ID,
	}))
	awaitOperation(t, svc.SavePolicyGroup(PolicyGroupEdit{
		ID: b.ID, Name: "B", Type: "select", Members: []string{a.ID}, Selected: a.ID,
	}))
	if got := svc.state.Snapshot().GroupResult; !strings.Contains(got, "循环") {
		t.Fatalf("cycle error = %q", got)
	}

	d, err := svc.store.Load()
	if err != nil {
		t.Fatal(err)
	}
	d.Groups = []store.PolicyGroup{{
		ID: "group:subscription", SourceID: "subscription", Name: "订阅组", Type: "select",
		Members: []string{"p1"}, Selected: "p1",
	}}
	if err := svc.store.Save(d); err != nil {
		t.Fatal(err)
	}
	if err := svc.Load(); err != nil {
		t.Fatal(err)
	}
	awaitOperation(t, svc.SavePolicyGroup(PolicyGroupEdit{
		ID: "group:subscription", Name: "改名", Type: "select",
		Members: []string{"p1"}, Selected: "p1",
	}))
	if got := svc.state.Snapshot().GroupResult; !strings.Contains(got, "订阅") {
		t.Fatalf("read-only group error = %q", got)
	}
	awaitOperation(t, svc.DeletePolicyGroup("group:subscription"))
	if got := svc.state.Snapshot().GroupResult; !strings.Contains(got, "订阅") {
		t.Fatalf("read-only delete error = %q", got)
	}
}

func TestCustomPolicyGroupsSurviveSubscriptionRefresh(t *testing.T) {
	const body = `proxies:
  - {name: A, type: vless, server: 127.0.0.1, port: 443, uuid: 11111111-2222-3333-4444-555555555555}
  - {name: B, type: vless, server: 127.0.0.1, port: 444, uuid: 11111111-2222-3333-4444-555555555555}
proxy-groups:
  - {name: Subscription group, type: select, proxies: [A, B]}
`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()
	svc, _ := newTestService(t)
	before := svc.state.Snapshot().Version
	svc.Import(ImportInput{Text: server.URL})
	snap := waitImport(t, svc, before)
	sourceID := snap.Groups[0].SourceID
	members := append([]string(nil), snap.Profiles[0].ID, snap.Profiles[1].ID)
	awaitOperation(t, svc.SavePolicyGroup(PolicyGroupEdit{
		Name: "Custom auto", Type: "url-test", Members: members,
	}))
	customID := ""
	for _, group := range svc.state.Snapshot().Groups {
		if strings.HasPrefix(group.ID, "custom:") {
			customID = group.ID
			break
		}
	}
	if customID == "" {
		t.Fatal("custom group was not created")
	}
	awaitOperation(t, svc.RefreshSource(sourceID))
	var found bool
	for _, group := range svc.state.Snapshot().Groups {
		if group.ID == customID && group.Name == "Custom auto" && fmt.Sprint(group.Members) == fmt.Sprint(members) {
			found = true
		}
	}
	if !found {
		t.Fatalf("subscription refresh overwrote the custom group: %+v", svc.state.Snapshot().Groups)
	}
}

func TestExitCountryPolicyFiltersNodesByMeasuredExitAndSupportsStrategies(t *testing.T) {
	svc, _ := newTestService(t)
	for _, n := range []struct {
		id, name, country, ip string
	}{
		{"jp1", "Tokyo 01", "Japan", "103.152.220.41"},
		{"jp2", "Osaka 02", "日本", "133.242.10.20"},
		{"us1", "Fake Tokyo (Actually US)", "United States", "142.171.88.12"},
	} {
		p := testProfile()
		p.ID, p.Name = n.id, n.name
		if err := svc.AddTestProfile(p, "secret"); err != nil {
			t.Fatal(err)
		}
		d, err := svc.store.Load()
		if err != nil {
			t.Fatal(err)
		}
		if d.NodeDetails == nil {
			d.NodeDetails = map[string]store.NodeIPInfo{}
		}
		d.NodeDetails[n.id] = store.NodeIPInfo{IP: n.ip, Country: n.country}
		if err := svc.store.Save(d); err != nil {
			t.Fatal(err)
		}
	}
	if err := svc.Load(); err != nil {
		t.Fatal(err)
	}

	// 创建一个固定出口国家为“日本”的最低延迟策略组，无需手选成员即可自动筛选出 jp1、jp2 并剔除实测在美国的“假东京”节点
	awaitOperation(t, svc.SavePolicyGroup(PolicyGroupEdit{
		Name: "日本固定出口组", Type: "url-test", ExitCountry: "日本",
	}))
	groups := svc.State().Snapshot().Groups
	if len(groups) != 1 || groups[0].ExitCountry != "日本" {
		t.Fatalf("saved country group = %+v", groups)
	}
	awaitOperation(t, svc.SetPolicy(groups[0].ID, "", true))
	if err := svc.connectForTest("jp1"); err != nil {
		t.Fatalf("connect with country-locked policy failed: %v", err)
	}
	if _, hasJP1 := svc.policyCounterNodes[configgen.PolicyNodePrefix+"jp1"]; !hasJP1 {
		t.Fatalf("jp1 missing from active policy nodes: %v", svc.policyCounterNodes)
	}
	if _, hasJP2 := svc.policyCounterNodes[configgen.PolicyNodePrefix+"jp2"]; !hasJP2 {
		t.Fatalf("jp2 missing from active policy nodes: %v", svc.policyCounterNodes)
	}
	if _, hasUS := svc.policyCounterNodes[configgen.PolicyNodePrefix+"us1"]; hasUS {
		t.Fatalf("US exit node leaked into Japan country-locked group: %v", svc.policyCounterNodes)
	}
}
