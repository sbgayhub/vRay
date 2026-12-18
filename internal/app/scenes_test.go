package app

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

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

func TestProberMaintainsRolling10LatencyHistoryAndPersists(t *testing.T) {
	svc, _ := newTestService(t)
	seedSceneTestProfile(t, svc, "p-jp", "tokyo-test-node")
	prober := svc.Prober()
	var seq int64
	now := time.Unix(1_700_000_000, 0)
	prober.Now = func() time.Time { return now }
	prober.Dial = func(_ context.Context, _ string) (net.Conn, error) {
		seq++
		if seq%5 == 0 {
			return nil, errors.New("i/o timeout")
		}
		now = now.Add(time.Duration(seq*10) * time.Millisecond)
		c1, c2 := net.Pipe()
		_ = c2.Close()
		return c1, nil
	}

	for range 15 {
		now = time.Unix(1_700_000_000, 0)
		svc.TestAll()
		prober.Wait()
	}

	profiles := svc.State().Snapshot().Profiles
	if len(profiles) == 0 {
		t.Fatal("expected seeded profile")
	}
	id := profiles[0].ID
	hist := svc.LatencyHistoryOf(id)
	if len(hist) != store.MaxLatencyHistory {
		t.Fatalf("history len = %d, want %d: %v", len(hist), store.MaxLatencyHistory, hist)
	}
	hasFailure := false
	hasSuccess := false
	for _, sample := range hist {
		if sample < 0 {
			hasFailure = true
		} else if sample > 0 {
			hasSuccess = true
		}
	}
	if !hasFailure || !hasSuccess {
		t.Fatalf("expected mixed success and failure samples in rolling history, got %v", hist)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		d, err := svc.store.Load()
		if err == nil && len(d.LatencyHistory[id]) == store.MaxLatencyHistory {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	d, err := svc.store.Load()
	if err != nil || len(d.LatencyHistory[id]) != store.MaxLatencyHistory {
		t.Fatalf("persisted LatencyHistory = %v (err=%v), want %d entries", d.LatencyHistory[id], err, store.MaxLatencyHistory)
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
	spec, target, ok := MatchSceneTarget(snap.Settings.SceneRoutes, "api.claude.ai", netip.Addr{}, false)
	if !ok || spec.ID != "ai" || target != aiTarget {
		t.Fatalf("MatchSceneTarget(api.claude.ai) = (%s, %s, %v)", spec.ID, target, ok)
	}
	compiled := CompileSceneRules(snap.Settings.SceneRoutes)
	if len(compiled) != 3 {
		t.Fatalf("CompileSceneRules count = %d, want 3 (ai, streaming, dev)", len(compiled))
	}

	// 验证整窗通透度与控件通透度独立保存
	<-svc.SaveAppearanceFull("dark", "acrylic", "#2563eb", 78, 25)
	got := svc.State().Snapshot().Settings
	if got.MaterialOpacity != 78 || got.WindowTranslucency != 25 {
		t.Fatalf("appearance translucencies = (ctrl=%d, win=%d), want (78, 25)", got.MaterialOpacity, got.WindowTranslucency)
	}
}

func TestAutomaticLatencySchedulerDefaultsTo5MinutesAndHonorsToggle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc, _ := newTestService(t)
		seedSceneTestProfile(t, svc, "p-auto", "日本 01")
		snap := svc.State().Snapshot()
		if !snap.Settings.AutoLatencyTest || snap.Settings.LatencyIntervalMinutes != 5 {
			t.Fatalf("default auto latency settings = (enabled=%v, mins=%d), want (true, 5)",
				snap.Settings.AutoLatencyTest, snap.Settings.LatencyIntervalMinutes)
		}

		var probes atomic.Int32
		prober := svc.Prober()
		prober.Dial = func(_ context.Context, _ string) (net.Conn, error) {
			probes.Add(1)
			c1, c2 := net.Pipe()
			_ = c2.Close()
			return c1, nil
		}

		ctx, cancel := context.WithCancel(t.Context())
		done := svc.RunLatencyScheduler(ctx)

		// 4 分钟时尚未到达默认 5 分钟间隔
		time.Sleep(4 * time.Minute)
		synctest.Wait()
		if probes.Load() != 0 {
			t.Fatalf("probed too early at 4m: count=%d", probes.Load())
		}

		// 满 5 分钟自动触发首轮测速并写入最近 10 次历史
		time.Sleep(time.Minute)
		synctest.Wait()
		if probes.Load() != 1 || len(svc.LatencyHistoryOf("p-auto")) != 1 {
			t.Fatalf("expected 1 scheduled probe at 5m, got probes=%d hist=%v",
				probes.Load(), svc.LatencyHistoryOf("p-auto"))
		}

		// 修改为每 3 分钟自动测速
		view := svc.State().Snapshot().Settings
		view.LatencyIntervalMinutes = 3
		<-svc.SaveSettings(view)
		time.Sleep(3 * time.Minute)
		synctest.Wait()
		if probes.Load() != 2 || len(svc.LatencyHistoryOf("p-auto")) != 2 {
			t.Fatalf("expected 2nd probe after updated 3m interval, got probes=%d", probes.Load())
		}

		// 关闭自动测速后不再触发
		view = svc.State().Snapshot().Settings
		view.AutoLatencyTest = false
		<-svc.SaveSettings(view)
		time.Sleep(10 * time.Minute)
		synctest.Wait()
		if probes.Load() != 2 {
			t.Fatalf("disabled auto latency still probed: count=%d", probes.Load())
		}

		cancel()
		<-done
	})
}

func TestEffectiveNodeCountryPrefersMeasuredAndInfersUnprobed(t *testing.T) {
	// 已测出口优先：防止名称写东京、实际出口在美国的漂移节点混入日本组
	if got := EffectiveNodeCountry("东京欺骗节点", "United States"); got != "US" {
		t.Fatalf("measured country overridden by name: got %q, want US", got)
	}
	// 未测出口回退按节点名称识别
	for name, want := range map[string]string{
		"【亚洲】香港 01 | IEPL": "HK",
		"🇯🇵 日本东京 VLESS":    "JP",
		"US-LAX-02 Native": "US",
		"Relay Unknown":    "",
	} {
		if got := EffectiveNodeCountry(name, ""); got != want {
			t.Fatalf("EffectiveNodeCountry(%q, empty) = %q, want %q", name, got, want)
		}
	}
}
