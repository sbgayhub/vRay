package configgen

import (
	"bytes"
	"testing"

	routingSession "github.com/xtls/xray-core/app/router/session"
	xnet "github.com/xtls/xray-core/common/net"
	"github.com/xtls/xray-core/common/session"
	"github.com/xtls/xray-core/core"
)

func TestRoutingModesUseRealRouterAndPreserveLocalRoutes(t *testing.T) {
	for _, mode := range []string{"", "rule", "global", "direct"} {
		t.Run(mode, func(t *testing.T) {
			in := systemProxyInput()
			in.Settings.RoutingMode = mode
			in.Rules = append(in.Rules, Rule{
				ID: "special", Domains: []string{"full:special.example"}, Outbound: TagDirect,
			})
			raw, _, err := Build(in)
			if err != nil {
				t.Fatal(err)
			}
			if mode == "direct" && bytes.Contains(raw, []byte("observatory")) {
				t.Fatal("direct routing still probes the proxy in the background")
			}
			cfg, err := core.LoadConfig("json", bytes.NewReader(raw))
			if err != nil {
				t.Fatal(err)
			}
			instance, err := core.New(cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer instance.Close()
			ads, special := TagBlock, TagDirect
			if mode == "global" {
				ads, special = TagProxy, TagProxy
			} else if mode == "direct" {
				ads = TagDirect
			}
			for _, tc := range []struct{ host, inbound, want string }{
				{"ads.example.com", TagInSocks, ads},
				{"special.example", TagInSocks, special},
				{"10.1.2.3", TagInSocks, TagDirect},
				{"8.8.8.8", TagInAPI, TagAPI},
				{"8.8.8.8", TagInDNS, TagDirect},
			} {
				ctx := &routingSession.Context{
					Inbound: &session.Inbound{Tag: tc.inbound},
					Outbound: &session.Outbound{
						Target: xnet.TCPDestination(xnet.ParseAddress(tc.host), 443),
					},
				}
				route, err := instance.Router.PickRoute(ctx)
				if err != nil {
					t.Fatalf("%s: %v", tc.host, err)
				}
				if got := route.GetOutboundTag(); got != tc.want {
					t.Fatalf("%s/%s routed to %s, want %s", tc.inbound, tc.host, got, tc.want)
				}
			}
		})
	}
}

func TestDevNetOverlayProtectsLocalAndMeshInGlobalModeAndLoadsInXray(t *testing.T) {
	in := systemProxyInput()
	in.Settings.RoutingMode = "global"
	in.DevNet = &DevNetOverlay{
		Domains:       []string{"full:localhost", "domain:local", "domain:test", "domain:ts.net"},
		IPs:           []string{"100.64.0.0/10", "fd7a:115c:a1e0::/48"},
		LocalDNS:      []string{"domain:local", "domain:test"},
		MeshDNSServer: "100.100.100.100",
		MeshDNSDomain: []string{"domain:ts.net"},
	}
	// 用户显式指定某个 ts.net 子域走代理时，优先级应高于开发者网络直连叠加层
	in.Rules = []Rule{
		{ID: "remote-bastion", Name: "跳板机", Domains: []string{"full:bastion.corp.ts.net"}, Outbound: TagProxy},
	}
	everyBuildLoads(t, in)
	raw, _, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	idxOverride := bytes.Index(raw, []byte(`"rule-remote-bastion"`))
	idxDevDom := bytes.Index(raw, []byte(`"devnet-domains"`))
	idxGlobal := bytes.Index(raw, []byte(`"mode-global"`))
	if idxOverride < 0 || idxDevDom < 0 || idxGlobal < 0 || !(idxOverride < idxDevDom && idxDevDom < idxGlobal) {
		t.Fatalf("wrong rule priority order (override=%d devnet=%d global=%d):\n%s", idxOverride, idxDevDom, idxGlobal, text)
	}
}

func TestRoutingModeRejectsUnknownValue(t *testing.T) {
	in := systemProxyInput()
	in.Settings.RoutingMode = "other"
	if _, _, err := Build(in); err == nil {
		t.Fatal("unknown mode was accepted")
	}
}

func TestMultiPolicyAndFixedNodeSceneRoutingInRealXrayRouter(t *testing.T) {
	jpNode := realityNode()
	jpNode.Name, jpNode.Address = "Tokyo-01", "jp.example.com"
	usNode := realityNode()
	usNode.Name, usNode.Address = "US-Fixed-01", "us.example.com"
	sgNode := realityNode()
	sgNode.Name, sgNode.Address = "SG-Dev-01", "sg.example.com"
	hkNode := realityNode()
	hkNode.Name, hkNode.Address = "HK-Fast-01", "hk.example.com"

	in := systemProxyInput()
	in.Active = hkNode
	in.ActivePolicy = "g-auto"
	in.PolicyNodes = []PolicyNode{
		{ID: "jp1", Outbound: jpNode},
		{ID: "us1", Outbound: usNode},
		{ID: "sg1", Outbound: sgNode},
		{ID: "hk1", Outbound: hkNode},
	}
	in.PolicyGroups = []PolicyGroup{
		{ID: "g-us-fixed", Name: "美国固定出口", Type: "fixed", Members: []string{"us1"}, Selected: "us1"},
		{ID: "g-dev-select", Name: "开发手动选择", Type: "select", Members: []string{"sg1", "hk1"}, Selected: "sg1"},
		{ID: "g-auto", Name: "全局最低延迟", Type: "url-test", Members: []string{"hk1", "sg1"}},
	}
	in.Rules = []Rule{
		{ID: "scene-streaming", Name: "流媒体", Domains: []string{"domain:youtube.com", "domain:netflix.com"}, Outbound: "node:jp1"},
		{ID: "scene-ai", Name: "AI 服务", Domains: []string{"domain:openai.com", "domain:claude.ai"}, Outbound: "policy:g-us-fixed"},
		{ID: "scene-dev", Name: "开发服务", Domains: []string{"domain:github.com", "domain:npmjs.org"}, Outbound: "policy:g-dev-select"},
		{ID: "cn-direct", Name: "国内直连", Domains: []string{"domain:bilibili.com"}, Outbound: TagDirect},
	}

	raw, diags, err := Build(in)
	if err != nil {
		t.Fatalf("Build multi-policy scene routing: %v (diags=%+v)", err, diags)
	}
	cfg, err := core.LoadConfig("json", bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("LoadConfig: %v\n%s", err, raw)
	}
	inst, err := core.New(cfg)
	if err != nil {
		t.Fatalf("core.New: %v", err)
	}
	defer inst.Close()

	for _, tc := range []struct {
		host string
		want []string
	}{
		{"www.youtube.com", []string{PolicyNodePrefix + "jp1"}},
		{"api.openai.com", []string{PolicyNodePrefix + "us1"}},
		{"registry.npmjs.org", []string{PolicyNodePrefix + "sg1"}},
		{"bilibili.com", []string{TagDirect}},
		{"news.ycombinator.com", []string{PolicyNodePrefix + "hk1", PolicyNodePrefix + "sg1"}},
	} {
		ctx := &routingSession.Context{
			Inbound:  &session.Inbound{Tag: TagInSocks},
			Outbound: &session.Outbound{Target: xnet.TCPDestination(xnet.ParseAddress(tc.host), 443)},
		}
		route, err := inst.Router.PickRoute(ctx)
		if err != nil {
			t.Fatalf("PickRoute(%s): %v", tc.host, err)
		}
		got := route.GetOutboundTag()
		matched := false
		for _, w := range tc.want {
			if got == w {
				matched = true
				break
			}
		}
		if !matched {
			t.Fatalf("%s routed to %q, want one of %v", tc.host, got, tc.want)
		}
	}
}
