package ui

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app"
	"github.com/sbgayhub/vray/internal/app/probe"
	"github.com/sbgayhub/vray/internal/store"
)

type probeUITransport func(*http.Request) (*http.Response, error)

func (fn probeUITransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

func waitForLatencyState(t *testing.T, svc *app.Service, id string, want probe.State) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if got := svc.Latency(id); got.State == want {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("latency state for %s = %+v, want %s", id, svc.Latency(id), want)
}

// 节点页提供测速按钮，运行期间它会变为取消按钮：死节点列表必须可以中断。
func TestNodesTestButtonToggles(t *testing.T) {
	r, svc := newRoot(t)
	r.cur, r.route = PageNodes, pageRoutes[PageNodes].ID

	tr := ui.NewTester(r.View, 960, 640)
	tr.Frame()
	if !tr.HasText("延迟测速") {
		t.Fatal("the test button is missing")
	}
	if tr.HasText("取消延迟测速") {
		t.Fatal("the cancel label shows before a run starts")
	}

	// 启动一次无法完成的测速，以便观察取消状态。
	p := svc.Prober()
	p.Dial = func(ctx context.Context, addr string) (net.Conn, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	p.Timeout = time.Minute
	svc.TestAll()
	defer svc.CancelTest()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && !svc.Testing() {
		time.Sleep(time.Millisecond)
	}
	if !svc.Testing() {
		t.Fatal("the run never started")
	}

	tr.Frame()
	if !tr.HasText("取消延迟测速") {
		t.Fatal("the cancel label is missing while a run is in flight")
	}
}

// Hysteria2 可以从详情抽屉手动发起实际代理延迟测试，成功与失败状态正常显示，
// 不再出现“跳过 TCP 测速”的占位文案。
func TestHysteria2DrawerAllowsProxyLatencyProbeAndShowsStates(t *testing.T) {
	for _, width := range []int{760, 1120} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/generate_204" {
					t.Errorf("request path = %q, want /generate_204", r.URL.Path)
				}
				w.WriteHeader(http.StatusNoContent)
			}))
			defer server.Close()

			svc, _ := app.NewFake(t.TempDir())
			profile := store.Profile{
				ID: "hy", Name: "hy-node", Protocol: store.ProtoHysteria2,
				Address: "hy.example.com", Port: 443,
			}
			if err := svc.AddTestProfile(profile, "secret"); err != nil {
				t.Fatal(err)
			}
			if err := svc.Load(); err != nil {
				t.Fatal(err)
			}
			view := svc.State().Snapshot().Settings
			view.ProbeURL = server.URL + "/generate_204"
			<-svc.SaveSettings(view)

			prober := svc.Prober()
			prober.HTTPClientForNode = func(context.Context, store.Profile) (*http.Client, func(), error) {
				return server.Client(), func() {}, nil
			}

			r := NewRoot(svc)
			r.cur, r.route = PageNodes, pageRoutes[PageNodes].ID
			tr := ui.NewTester(r.View, width, 820)
			tr.Frame()
			if tr.HasText("QUIC") || tr.HasText("跳过") {
				t.Fatal("Hysteria2 row still renders the skipped TCP placeholder")
			}
			if !tr.HasText("未测速") {
				t.Fatal("untested Hysteria2 row is not shown as untested")
			}
			if err := tr.Click("hy-node"); err != nil {
				t.Fatal(err)
			}
			tr.Frame()
			if !tr.HasText("代理延迟 (HTTP TTFB)") {
				t.Fatal("Hysteria2 drawer does not identify the HTTP TTFB probe")
			}
			button, ok := tr.Find("测延迟")
			drawer, drawerOK := tr.Find("节点详情抽屉")
			if !ok || !drawerOK || button.W <= 0 || button.X < drawer.X || button.X+button.W > drawer.X+drawer.W {
				t.Fatalf("Hysteria2 latency button is missing or outside the drawer: button=%+v drawer=%+v", button, drawer)
			}

			if err := tr.Click("测延迟"); err != nil {
				t.Fatal(err)
			}
			waitForLatencyState(t, svc, "hy", probe.OK)
			tr.Frame()
			if !tr.HasText("ms") {
				t.Fatal("successful Hysteria2 proxy latency is not shown")
			}
			if tr.HasText("跳过") || tr.HasText("QUIC (跳过 TCP 测速)") {
				t.Fatal("successful Hysteria2 result still shows the skipped placeholder")
			}

			prober.HTTPClientForNode = func(context.Context, store.Profile) (*http.Client, func(), error) {
				return &http.Client{Transport: probeUITransport(func(r *http.Request) (*http.Response, error) {
					return &http.Response{
						StatusCode: http.StatusBadGateway,
						Header:     make(http.Header),
						Body:       io.NopCloser(strings.NewReader("")),
						Request:    r,
					}, nil
				})}, func() {}, nil
			}
			if err := tr.Click("测延迟"); err != nil {
				t.Fatal(err)
			}
			waitForLatencyState(t, svc, "hy", probe.Failed)
			tr.Frame()
			if !tr.HasText("失败") {
				t.Fatal("failed Hysteria2 proxy latency is not shown as failed")
			}
			if tr.HasText("跳过") {
				t.Fatal("failed Hysteria2 result falls back to a skipped label")
			}
		})
	}
}

// 普通协议仍以“建连延迟”标识 TCP 端点探测，不误称为代理延迟。
func TestNodeDrawerKeepsConnectionLatencyLabelForOrdinaryProtocol(t *testing.T) {
	r, _ := newRoot(t)
	r.cur, r.route = PageNodes, pageRoutes[PageNodes].ID
	tr := ui.NewTester(r.View, 960, 720)
	tr.Frame()
	if err := tr.Click("tokyo"); err != nil {
		t.Fatal(err)
	}
	tr.Frame()
	if !tr.HasText("建连延迟") {
		t.Fatal("ordinary node drawer is missing the connection latency label")
	}
	if tr.HasText("代理延迟") || tr.HasText("HTTP TTFB") {
		t.Fatal("ordinary node drawer is mislabeled as proxy latency")
	}
	if _, ok := tr.Find("测延迟"); !ok {
		t.Fatal("ordinary node manual latency button is missing")
	}
}

// 测速完成后在行内显示数值，失败则显示文字。
func TestNodesShowsLatency(t *testing.T) {
	svc, _ := app.NewFake(t.TempDir())
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer l.Close()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()

	port := l.Addr().(*net.TCPAddr).Port
	ok := store.Profile{
		ID: "ok", Name: "live", Protocol: store.ProtoVLESS,
		Address: "127.0.0.1", Port: port,
	}
	if err := svc.AddTestProfile(ok, "uuid"); err != nil {
		t.Fatalf("AddTestProfile: %v", err)
	}
	if err := svc.Load(); err != nil {
		t.Fatalf("Load: %v", err)
	}

	svc.TestAll()
	svc.Prober().Wait()

	if got := svc.Latencies()["ok"]; got.State != probe.OK {
		t.Fatalf("probe = %+v, want ok against a live listener", got)
	}

	r := NewRoot(svc)
	r.cur, r.route = PageNodes, pageRoutes[PageNodes].ID
	tr := ui.NewTester(r.View, 960, 640)
	tr.Frame()
	if !tr.HasText("ms") {
		t.Fatal("the measured latency is not drawn in the row")
	}
}

// 测速失败时会用文字说明，因此该行永远不会为空。
func TestNodesShowsFailedLatency(t *testing.T) {
	svc, _ := app.NewFake(t.TempDir())
	p := store.Profile{
		ID: "dead", Name: "dead", Protocol: store.ProtoVLESS,
		// 回环地址上的端口 1 会拒绝连接，因此测速会在本地快速失败。
		Address: "127.0.0.1", Port: 1,
	}
	if err := svc.AddTestProfile(p, "uuid"); err != nil {
		t.Fatalf("AddTestProfile: %v", err)
	}
	if err := svc.Load(); err != nil {
		t.Fatalf("Load: %v", err)
	}

	svc.Prober().Timeout = 500 * time.Millisecond
	svc.TestAll()
	svc.Prober().Wait()

	if got := svc.Latencies()["dead"]; got.State != probe.Failed {
		t.Fatalf("probe = %+v, want failed", got)
	}

	r := NewRoot(svc)
	r.cur, r.route = PageNodes, pageRoutes[PageNodes].ID
	tr := ui.NewTester(r.View, 960, 640)
	tr.Frame()
	if !tr.HasText("失败") {
		t.Fatal("a failed probe is not shown as a word")
	}
}

// REALITY 节点在整个“导入到存储”路径中保留其传输配置，
// 这使延迟测速和连接对地址的判断保持一致。
func TestNodesRowUsesStoredOutbound(t *testing.T) {
	svc, _ := app.NewFake(t.TempDir())
	p := store.Profile{
		ID: "r", Name: "reality", Protocol: store.ProtoVLESS,
		Address: "jp.example.com", Port: 443,
		RawOutbound: json.RawMessage(`{"security":"reality","publicKey":"PUBKEY","network":"grpc"}`),
	}
	if err := svc.AddTestProfile(p, "uuid"); err != nil {
		t.Fatalf("AddTestProfile: %v", err)
	}
	if err := svc.Load(); err != nil {
		t.Fatalf("Load: %v", err)
	}

	r := NewRoot(svc)
	r.cur, r.route = PageNodes, pageRoutes[PageNodes].ID
	tr := ui.NewTester(r.View, 960, 640)
	tr.Frame()
	if err := tr.Click("reality"); err != nil {
		t.Fatal(err)
	}
	tr.Frame()
	if !tr.HasText("jp.example.com") {
		t.Fatal("the detail drawer does not show the stored address")
	}
}
