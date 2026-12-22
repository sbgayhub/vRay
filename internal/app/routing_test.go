package app

import (
	"bytes"
	"errors"
	"net/netip"
	"testing"

	"github.com/sbgayhub/vray/internal/app/policy"
	"github.com/sbgayhub/vray/internal/store"
)

func seedSceneTestProfile(t *testing.T, svc *Service, id, name string) {
	t.Helper()
	if err := svc.store.PutProfile(store.Profile{
		ID:       id,
		Name:     name,
		Protocol: store.ProtoVLESS,
		Address:  "127.0.0.1",
		Port:     443,
	}); err != nil {
		t.Fatalf("PutProfile: %v", err)
	}
	if err := svc.Load(); err != nil {
		t.Fatalf("Load: %v", err)
	}
}

func TestSceneRoutingAndCreateAndBindPolicy(t *testing.T) {
	svc, _ := newTestService(t)
	seedSceneTestProfile(t, svc, "p-jp", "tokyo-test-node")
	profiles := svc.State().Snapshot().Profiles
	if len(profiles) == 0 {
		t.Fatal("expected seeded profile")
	}
	jpID := profiles[0].ID

	// 1. 流媒体直接绑定固定节点
	<-svc.SetSceneOutbound("streaming", "node:"+jpID)
	// 2. AI 服务一键创建并绑定「美国固定出口」策略
	<-svc.CreateAndBindScenePolicy("ai", "美国固定出口", "fixed", "US")
	// 3. 开发服务一键创建并绑定「开发手动选择」策略
	<-svc.CreateAndBindScenePolicy("dev", "开发手动选择", "select", "")
	// 4. 其他流量一键创建并绑定「全局最低延迟」策略
	<-svc.CreateAndBindScenePolicy("default", "全局最低延迟", "url-test", "")

	snap := svc.State().Snapshot()
	if snap.Settings.SceneRoutes["streaming"] != "node:"+jpID {
		t.Fatalf("streaming route = %q, want node:%s", snap.Settings.SceneRoutes["streaming"], jpID)
	}
	aiTarget := snap.Settings.SceneRoutes["ai"]
	devTarget := snap.Settings.SceneRoutes["dev"]
	if aiTarget == "" || devTarget == "" || snap.Settings.ActiveGroup == "" {
		t.Fatalf("expected ai/dev/default policies bound, got routes=%+v activeGroup=%q",
			snap.Settings.SceneRoutes, snap.Settings.ActiveGroup)
	}

	// 验证场景域名/IP 模拟匹配与编译
	spec, target, ok := policy.MatchSceneTarget(snap.Settings.SceneRoutes, "api.claude.ai", netip.Addr{}, false)
	if !ok || spec.ID != "ai" || target != aiTarget {
		t.Fatalf("MatchSceneTarget(api.claude.ai) = (%s, %s, %v)", spec.ID, target, ok)
	}
	compiled := policy.CompileSceneRules(snap.Settings.SceneRoutes)
	if len(compiled) != 3 {
		t.Fatalf("CompileSceneRules count = %d, want 3 (ai, streaming, dev)", len(compiled))
	}

	// 验证控件通透度保存
	<-svc.SaveAppearanceWithOpacity("dark", "acrylic", "#2563eb", 78)
	got := svc.State().Snapshot().Settings
	if got.MaterialOpacity != 78 {
		t.Fatalf("appearance MaterialOpacity = %d, want 78", got.MaterialOpacity)
	}
}

func TestRoutingModePersistsWithoutStartingIdleCore(t *testing.T) {
	svc, engine := newTestService(t)
	awaitOperation(t, svc.SetRoutingMode("global"))
	d, err := svc.store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if d.Settings.RoutingMode != "global" || d.Settings.Mode != "system-proxy" || engine.Running() {
		t.Fatalf("inbound and outbound settings confused: %+v", d.Settings)
	}
	// 普通设置保存必须保留独立编辑的路由设置。
	v := svc.state.Snapshot().Settings
	v.LogLevel, v.RoutingMode = "error", ""
	awaitOperation(t, svc.SaveSettings(v))
	if err := svc.Load(); err != nil {
		t.Fatal(err)
	}
	if sn := svc.state.Snapshot(); sn.Settings.RoutingMode != "global" || sn.RoutingSaving {
		t.Fatalf("routing choice was lost: %+v", sn.Settings)
	}
	awaitOperation(t, svc.SetRoutingMode("invalid"))
	d, _ = svc.store.Load()
	if d.Settings.RoutingMode != "global" || svc.state.Snapshot().Problem == nil {
		t.Fatal("invalid choice changed the saved setting")
	}
}

func TestRoutingModeRestartsConnectedCoreAndRetainsNode(t *testing.T) {
	svc, engine := newTestService(t)
	if err := svc.AddTestProfile(testProfile(), "11111111-2222-3333-4444-555555555555"); err != nil {
		t.Fatal(err)
	}
	svc.Connect("p1")
	waitPhase(t, svc, PhaseConnected)
	for _, mode := range []string{"global", "direct", "rule"} {
		awaitOperation(t, svc.SetRoutingMode(mode))
		sn := svc.state.Snapshot()
		if sn.Phase != PhaseConnected || sn.Active != "p1" || sn.RoutingSaving {
			t.Fatalf("restart failed: %+v", sn)
		}
		if mode != "rule" && !bytes.Contains(engine.Config(), []byte("mode-"+mode)) {
			t.Fatalf("core did not receive routing mode %s", mode)
		}
	}
	starts, stops := engine.Counts()
	if starts != 4 || stops != 3 {
		t.Fatalf("unexpected lifecycle: starts=%d stops=%d", starts, stops)
	}
	awaitOperation(t, svc.SetRoutingMode("rule"))
	if next, _ := engine.Counts(); next != starts {
		t.Fatal("selecting the current mode restarted the core")
	}
	svc.Disconnect()
	waitPhase(t, svc, PhaseIdle)
}

func TestRoutingRestartFailureIsVisible(t *testing.T) {
	svc, engine := newTestService(t)
	if err := svc.AddTestProfile(testProfile(), "11111111-2222-3333-4444-555555555555"); err != nil {
		t.Fatal(err)
	}
	svc.Connect("p1")
	waitPhase(t, svc, PhaseConnected)
	engine.FailStart(errors.New("fixture startup failure"))
	awaitOperation(t, svc.SetRoutingMode("direct"))
	sn := svc.state.Snapshot()
	if sn.Phase != PhaseFailed || sn.Problem == nil || sn.Problem.Code != "CORE_START_FAILED" || sn.RoutingSaving {
		t.Fatalf("restart failure hidden: %+v", sn)
	}
}
