package app

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sbgayhub/vray/internal/app/probe"
	"github.com/sbgayhub/vray/internal/core/configgen"
	"github.com/sbgayhub/vray/internal/store"
)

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

// Service 把 Hysteria2 探测绑定到 clientForNode，并使用保存的探测地址。
func TestServiceHysteria2ProbeUsesClientForNodeAndConfiguredTarget(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/generate_204" {
			t.Errorf("request path = %q, want /generate_204", r.URL.Path)
		}
		if r.Header.Get("User-Agent") == "" || strings.Contains(strings.ToLower(r.Header.Get("User-Agent")), "go-http-client") {
			t.Errorf("User-Agent = %q, want disguised browser UA", r.Header.Get("User-Agent"))
		}
		requests.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	svc, _ := newTestService(t)
	profile := store.Profile{
		ID: "hy", Name: "hy", Protocol: store.ProtoHysteria2,
		Address: "hy.example.test", Port: 443,
	}
	if err := svc.AddTestProfile(profile, "hy-secret"); err != nil {
		t.Fatal(err)
	}
	d, err := svc.store.Load()
	if err != nil {
		t.Fatal(err)
	}
	d.Settings.ProbeURL = server.URL + "/generate_204"
	if err := svc.store.Save(d); err != nil {
		t.Fatal(err)
	}
	if err := svc.Load(); err != nil {
		t.Fatal(err)
	}

	var clients, cleanups atomic.Int32
	svc.nodeClient = func(_ context.Context, node configgen.Outbound) (*http.Client, func(), error) {
		clients.Add(1)
		if node.Address != profile.Address || node.Protocol != "hysteria2" {
			t.Errorf("node outbound address=%q protocol=%q, want the selected Hysteria2 node", node.Address, node.Protocol)
		}
		if node.Secret != "hy-secret" {
			t.Error("node outbound did not carry the resolved profile secret")
		}
		return server.Client(), func() { cleanups.Add(1) }, nil
	}

	svc.TestAll()
	svc.Prober().Wait()

	if requests.Load() != 1 {
		t.Fatalf("probe HTTP requests = %d, want 1", requests.Load())
	}
	if clients.Load() != 1 || cleanups.Load() != 1 {
		t.Fatalf("clientForNode calls = %d, cleanups = %d, want 1/1", clients.Load(), cleanups.Load())
	}
	got := svc.Latencies()["hy"]
	if got.State != probe.OK || got.MS < 0 || got.Error != "" {
		t.Fatalf("latency = %+v, want ok without error", got)
	}
}
