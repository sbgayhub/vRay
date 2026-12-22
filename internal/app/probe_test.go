package app

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sbgayhub/vray/internal/core/configgen"
	"github.com/sbgayhub/vray/internal/store"
)

// fakeConn 是一个只需实现 Close 的 net.Conn。
type fakeConn struct{ net.Conn }

func (fakeConn) Close() error { return nil }

type probeRoundTripper func(*http.Request) (*http.Response, error)

func (fn probeRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

type probeTrackingBody struct {
	closed chan struct{}
	once   sync.Once
}

func (b *probeTrackingBody) Read([]byte) (int, error) { return 0, io.EOF }

func (b *probeTrackingBody) Close() error {
	b.once.Do(func() { close(b.closed) })
	return nil
}

// newTestProber 返回带脚本化拨号器的探测器。
//
// 每个地址要么在固定“时间”后响应，要么失败；时钟由拨号器自身推进，因此测得的延迟是精确值而非区间。
func newTestProber(script map[string]struct {
	fail bool
	took time.Duration
}) (*Prober, *[]string) {
	p := NewProber()
	var mu sync.Mutex
	var dialled []string
	now := time.Unix(0, 0)
	p.Now = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}
	p.Dial = func(ctx context.Context, addr string) (net.Conn, error) {
		mu.Lock()
		dialled = append(dialled, addr)
		mu.Unlock()
		step, ok := script[addr]
		if !ok {
			return nil, errors.New("no route to host")
		}
		mu.Lock()
		now = now.Add(step.took)
		mu.Unlock()
		if step.fail {
			return nil, errors.New("connection refused")
		}
		return fakeConn{}, nil
	}
	return p, &dialled
}

func probeProfile(id, addr string, port int) store.Profile {
	return store.Profile{
		ID: id, Name: id, Protocol: store.ProtoVLESS,
		Address: addr, Port: port,
	}
}

// 探测成功会报告测得的时间，失败会报告原因。
func TestProberReportsLatencyAndFailure(t *testing.T) {
	p, _ := newTestProber(map[string]struct {
		fail bool
		took time.Duration
	}{
		"ok.example.com:443":   {took: 42 * time.Millisecond},
		"dead.example.com:443": {fail: true},
	})

	p.Start([]store.Profile{
		probeProfile("ok", "ok.example.com", 443),
		probeProfile("dead", "dead.example.com", 443),
	})
	p.Wait()

	if got := p.Result("ok"); got.State != LatencyOK || got.MS != 42 {
		t.Fatalf("ok node = %+v, want 42 ms", got)
	}
	if got := p.Result("dead"); got.State != LatencyFailed || got.Error == "" {
		t.Fatalf("dead node = %+v, want a failure with a reason", got)
	}
}

// 普通节点仍然探测 TCP 端点，不会被注入的 HTTP 探测通道接管。
func TestProberOrdinaryNodeKeepsTCPProbe(t *testing.T) {
	p, dialled := newTestProber(map[string]struct {
		fail bool
		took time.Duration
	}{
		"tcp.example.com:443": {took: 12 * time.Millisecond},
	})
	var httpCalls atomic.Int32
	p.HTTPClientForNode = func(context.Context, store.Profile) (*http.Client, func(), error) {
		httpCalls.Add(1)
		return nil, nil, errors.New("HTTP probe must not be used for ordinary nodes")
	}

	p.Start([]store.Profile{probeProfile("tcp", "tcp.example.com", 443)})
	p.Wait()

	if got := p.Result("tcp"); got.State != LatencyOK || got.MS != 12 {
		t.Fatalf("tcp node = %+v, want 12 ms", got)
	}
	if httpCalls.Load() != 0 {
		t.Fatalf("HTTP probe called %d times for an ordinary node", httpCalls.Load())
	}
	if got := *dialled; len(got) != 1 || got[0] != "tcp.example.com:443" {
		t.Fatalf("dialled = %v, want the node's TCP endpoint", got)
	}
}

// Hysteria2 不直拨 TCP 端口，而是经节点发出真实 HTTP GET；
// 延迟按请求开始至收到响应头的时间计算。
func TestProberHysteria2UsesProxyHTTPProbe(t *testing.T) {
	p := NewProber()
	var clockMu sync.Mutex
	now := time.Unix(100, 0)
	p.Now = func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return now
	}
	const target = "https://probe.example.test/generate_204"
	p.SetProbeURL(target)

	var dials atomic.Int32
	p.Dial = func(context.Context, string) (net.Conn, error) {
		dials.Add(1)
		return nil, errors.New("Hysteria2 must not dial TCP")
	}
	var cleanups atomic.Int32
	body := &probeTrackingBody{closed: make(chan struct{})}
	var requests atomic.Int32
	p.HTTPClientForNode = func(_ context.Context, prof store.Profile) (*http.Client, func(), error) {
		if prof.ID != "hy" || prof.Protocol != store.ProtoHysteria2 {
			return nil, nil, errors.New("wrong profile")
		}
		return &http.Client{Transport: probeRoundTripper(func(r *http.Request) (*http.Response, error) {
			requests.Add(1)
			if r.Method != http.MethodGet {
				t.Errorf("method = %s, want GET", r.Method)
			}
			if got := r.URL.String(); got != target {
				t.Errorf("target = %q, want %q", got, target)
			}
			if _, ok := r.Context().Deadline(); !ok {
				t.Error("probe request has no deadline")
			}
			if ua := r.Header.Get("User-Agent"); ua == "" || strings.Contains(strings.ToLower(ua), "go-http-client") {
				t.Errorf("probe User-Agent = %q, want disguised browser UA", ua)
			}
			clockMu.Lock()
			now = now.Add(37 * time.Millisecond)
			clockMu.Unlock()
			return &http.Response{
				StatusCode: http.StatusNoContent,
				Header:     make(http.Header),
				Body:       body,
				Request:    r,
			}, nil
		})}, func() { cleanups.Add(1) }, nil
	}

	p.Start([]store.Profile{{
		ID: "hy", Name: "hy", Protocol: store.ProtoHysteria2,
		Address: "hy.example.test", Port: 443,
	}})
	p.Wait()

	if got := p.Result("hy"); got.State != LatencyOK || got.MS != 37 {
		t.Fatalf("Hysteria2 result = %+v, want ok at 37 ms", got)
	}
	if dials.Load() != 0 {
		t.Fatalf("Hysteria2 made %d TCP dials, want 0", dials.Load())
	}
	if requests.Load() != 1 {
		t.Fatalf("HTTP requests = %d, want 1", requests.Load())
	}
	if cleanups.Load() != 1 {
		t.Fatalf("cleanup calls = %d, want 1", cleanups.Load())
	}
	select {
	case <-body.closed:
	default:
		t.Fatal("probe response body was not closed")
	}
}

// Hysteria2 的失败必须保留可诊断原因并脱敏，不能退回 skipped。
func TestProberHysteria2ReportsFailure(t *testing.T) {
	const secretUUID = "11111111-2222-3333-4444-555555555555"
	profile := store.Profile{
		ID: "hy", Name: "hy", Protocol: store.ProtoHysteria2,
		Address: "hy.example.test", Port: 443,
	}

	t.Run("transport error scrubbed", func(t *testing.T) {
		p := NewProber()
		var cleanups atomic.Int32
		p.HTTPClientForNode = func(context.Context, store.Profile) (*http.Client, func(), error) {
			return &http.Client{Transport: probeRoundTripper(func(*http.Request) (*http.Response, error) {
				return nil, errors.New("request vless://" + secretUUID + "@secret-node.example.test:443 failed\nsecond line")
			})}, func() { cleanups.Add(1) }, nil
		}
		p.Start([]store.Profile{profile})
		p.Wait()

		got := p.Result("hy")
		if got.State != LatencyFailed || got.Error == "" {
			t.Fatalf("result = %+v, want failed with a reason", got)
		}
		if strings.Contains(got.Error, secretUUID) || strings.Contains(got.Error, "secret-node.example.test") {
			t.Fatalf("error leaked credentials or host: %q", got.Error)
		}
		if strings.Contains(got.Error, "second line") {
			t.Fatalf("error was not trimmed: %q", got.Error)
		}
		if cleanups.Load() != 1 {
			t.Fatalf("cleanup calls = %d, want 1", cleanups.Load())
		}
	})

	t.Run("non-2xx status", func(t *testing.T) {
		p := NewProber()
		body := &probeTrackingBody{closed: make(chan struct{})}
		p.HTTPClientForNode = func(context.Context, store.Profile) (*http.Client, func(), error) {
			return &http.Client{Transport: probeRoundTripper(func(r *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: http.StatusBadGateway, Header: make(http.Header), Body: body, Request: r}, nil
			})}, func() {}, nil
		}
		p.Start([]store.Profile{profile})
		p.Wait()

		got := p.Result("hy")
		if got.State != LatencyFailed || !strings.Contains(got.Error, "502") {
			t.Fatalf("result = %+v, want failed 502", got)
		}
		select {
		case <-body.closed:
		default:
			t.Fatal("failed response body was not closed")
		}
	})

	t.Run("missing client", func(t *testing.T) {
		p := NewProber()
		p.Dial = func(context.Context, string) (net.Conn, error) {
			t.Error("Hysteria2 must not fall back to TCP dial")
			return fakeConn{}, nil
		}
		p.Start([]store.Profile{profile})
		p.Wait()

		got := p.Result("hy")
		if got.State != LatencyFailed || got.Error == "" {
			t.Fatalf("result = %+v, want failed when no HTTP path is configured", got)
		}
	})
}

// Hysteria2 的请求仍受单节点超时约束。
func TestProberHysteria2RespectsTimeout(t *testing.T) {
	p := NewProber()
	p.SetLimits(1, 50*time.Millisecond)
	p.HTTPClientForNode = func(context.Context, store.Profile) (*http.Client, func(), error) {
		return &http.Client{Transport: probeRoundTripper(func(r *http.Request) (*http.Response, error) {
			<-r.Context().Done()
			return nil, r.Context().Err()
		})}, func() {}, nil
	}

	start := time.Now()
	p.Start([]store.Profile{{
		ID: "hole", Name: "hole", Protocol: store.ProtoHysteria2,
		Address: "hole.example.test", Port: 443,
	}})
	p.Wait()
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("Hysteria2 probe took %s, the timeout did not apply", elapsed)
	}
	if got := p.Result("hole"); got.State != LatencyFailed {
		t.Fatalf("result = %+v, want failed", got)
	}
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
	if got.State != LatencyOK || got.MS < 0 || got.Error != "" {
		t.Fatalf("latency = %+v, want ok without error", got)
	}
}

// 结果逐个到达，因此列表会随着运行逐步填充。
//
// 如果只在结束时发布结果，大型订阅会让整个列表显示 pending 长达数分钟。
func TestProberPublishesEachResultAsItLands(t *testing.T) {
	p, _ := newTestProber(map[string]struct {
		fail bool
		took time.Duration
	}{
		"a:1": {took: time.Millisecond},
		"b:2": {took: time.Millisecond},
	})
	p.Timeout = time.Second

	var frames int
	var mu sync.Mutex
	p.SetOnChange(func() {
		mu.Lock()
		frames++
		mu.Unlock()
	})

	p.Start([]store.Profile{probeProfile("a", "a", 1), probeProfile("b", "b", 2)})
	p.Wait()

	mu.Lock()
	n := frames
	mu.Unlock()
	// 一次用于“全部 pending”，每个结果一次，运行结束一次。
	if n < 4 {
		t.Fatalf("repaints = %d, want at least 4 (pending, two results, done)", n)
	}
}

// 并发数必须真正限制同时在途的探测，而不是一次性启动所有节点。
func TestProberRunsAtConfiguredConcurrency(t *testing.T) {
	const concurrency = 3
	p := NewProber()
	p.SetLimits(concurrency, 2*time.Second)

	started := make(chan struct{}, 5)
	release := make(chan struct{})
	var active, peak atomic.Int32
	p.Dial = func(ctx context.Context, _ string) (net.Conn, error) {
		current := active.Add(1)
		for {
			previous := peak.Load()
			if current <= previous || peak.CompareAndSwap(previous, current) {
				break
			}
		}
		started <- struct{}{}
		select {
		case <-release:
		case <-ctx.Done():
		}
		active.Add(-1)
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return fakeConn{}, nil
	}

	profiles := make([]store.Profile, 5)
	for i := range profiles {
		profiles[i] = probeProfile(strconv.Itoa(i), "node"+strconv.Itoa(i), 443)
	}
	p.Start(profiles)
	for range concurrency {
		select {
		case <-started:
		case <-time.After(time.Second):
			t.Fatal("configured workers did not start")
		}
	}
	select {
	case <-started:
		t.Fatal("more dials started than the configured concurrency")
	default:
	}
	if got := active.Load(); got != concurrency {
		t.Fatalf("active dials = %d, want %d", got, concurrency)
	}

	close(release)
	p.Wait()
	if got := peak.Load(); got != concurrency {
		t.Fatalf("peak concurrency = %d, want %d", got, concurrency)
	}
	if got := len(p.Results()); got != len(profiles) {
		t.Fatalf("results = %d, want %d", got, len(profiles))
	}
}

// Cancel 停止运行，不留下仍在自旋的任务。
func TestProberCancelLeavesNothingPending(t *testing.T) {
	block := make(chan struct{})
	p := NewProber()
	p.Now = time.Now
	p.Dial = func(ctx context.Context, addr string) (net.Conn, error) {
		<-block // 自身永远不会响应
		return nil, errors.New("cancelled")
	}

	done := make(chan struct{})
	p.SetOnChange(func() {
		select {
		case <-done:
		default:
			close(done)
		}
	})

	p.Start([]store.Profile{probeProfile("slow", "slow.example.com", 443)})
	// 等到运行将其标记为 pending。
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && p.Result("slow").State != LatencyPending {
		time.Sleep(time.Millisecond)
	}

	p.Cancel()
	close(block)
	p.Wait()

	if p.Running() {
		t.Fatal("still running after Cancel")
	}
	if got := p.Result("slow"); got.State == LatencyPending {
		t.Fatalf("node still pending after Cancel: %+v", got)
	}
}

// 已取消的运行不得写入取代它的新运行。
//
// Cancel 会把结果设为 skipped；否则旧运行中迟到的结果在新 Start 之后落地，会用过期数据覆盖新运行的实时状态。
func TestProberStaleRunDoesNotOverwriteNewRun(t *testing.T) {
	release := make(chan struct{})
	p := NewProber()
	p.Now = time.Now
	first := true
	var mu sync.Mutex
	p.Dial = func(ctx context.Context, addr string) (net.Conn, error) {
		mu.Lock()
		was, first := first, false
		_ = was
		mu.Unlock()
		if first {
			<-release
			return nil, errors.New("stale")
		}
		return fakeConn{}, nil
	}

	p.Start([]store.Profile{probeProfile("n", "n.example.com", 443)})
	time.Sleep(20 * time.Millisecond)
	p.Cancel()
	close(release)
	// 让过期的 goroutine 完成探测并尝试发布。
	time.Sleep(20 * time.Millisecond)

	// 新运行获胜：现在发布的内容必须来自它。
	p.Start([]store.Profile{probeProfile("n", "n.example.com", 443)})
	p.Wait()
	if got := p.Result("n"); got.State != LatencyOK {
		t.Fatalf("node = %+v, want the second run's ok result", got)
	}
}

// 探测会超时，而不是在黑洞地址上永远挂起。
func TestProberRespectsTimeout(t *testing.T) {
	p := NewProber()
	p.Now = time.Now
	p.SetLimits(1, 50*time.Millisecond)
	p.Dial = func(ctx context.Context, addr string) (net.Conn, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}

	start := time.Now()
	p.Start([]store.Profile{probeProfile("hole", "hole.example.com", 443)})
	p.Wait()
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("probe took %s, the timeout did not apply", elapsed)
	}
	if got := p.Result("hole"); got.State != LatencyFailed {
		t.Fatalf("node = %+v, want a failure", got)
	}
}

// 对需要显示的状态，标签绝不能为空。
func TestLatencyLabel(t *testing.T) {
	cases := map[Latency]string{
		{State: LatencyPending}:    "…",
		{State: LatencyOK, MS: 88}: "88 ms",
		{State: LatencyFailed}:     "失败",
		{State: LatencySkipped}:    "—",
		{State: LatencyIdle}:       "",
	}
	for in, want := range cases {
		if got := LatencyLabel(in); got != want {
			t.Fatalf("LatencyLabel(%+v) = %q, want %q", in, got, want)
		}
	}
}

// 对真实监听器的真实探测会测出合理结果。
//
// 这是唯一接触网络栈的探测测试：它验证生产拨号器和超时设置已正确接入，而不只是验证脚本化实现。
func TestProberRealListener(t *testing.T) {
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

	p := NewProber()
	p.Start([]store.Profile{probeProfile("local", "127.0.0.1", port)})
	p.Wait()

	got := p.Result("local")
	if got.State != LatencyOK {
		t.Fatalf("local listener = %+v, want ok", got)
	}
	if got.MS < 0 || got.MS > 5000 {
		t.Fatalf("latency = %d ms, want a sane number", got.MS)
	}
}
