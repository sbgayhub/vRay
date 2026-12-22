package probe

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sbgayhub/vray/internal/app/prefs"
	"github.com/sbgayhub/vray/internal/diag"
	"github.com/sbgayhub/vray/internal/stealth"
	"github.com/sbgayhub/vray/internal/store"
)

// State 表示单个节点探测所处的状态。
type State string

// 探测状态。pending 画成转圈，failed 画成短横并在悬停时显示原因，
// 列表因此不会默默显示空白。
const (
	Idle    State = ""
	Pending State = "pending"
	OK      State = "ok"
	Failed  State = "failed"
	Skipped State = "skipped"
)

// Latency 是单个节点的探测结果。
type Latency struct {
	State State  `json:"state"`
	MS    int64  `json:"ms,omitempty"`
	Error string `json:"error,omitempty"`
}

// Dialer 向 addr 建立 TCP 连接。测试会替换它；生产环境使用真实网络。
type Dialer func(ctx context.Context, addr string) (net.Conn, error)

// HTTPClientFunc 为指定节点提供经该节点发起 HTTP 请求的客户端。
// 返回的 cleanup 必须在请求结束后执行；测试可注入本地客户端。
type HTTPClientFunc func(ctx context.Context, prof store.Profile) (*http.Client, func(), error)

// 延迟测试的配置范围。设置页与服务端都使用这些边界，避免把任意大的
// 并发数或超时写进配置。
const (
	ConcurrencyMin     = 1
	ConcurrencyMax     = 64
	TimeoutMSMin       = 1
	TimeoutMSMax       = 60_000
	IntervalMinutesMin = 1
	IntervalMinutesMax = 1440
)

// Runner 测量节点可达性与连接耗时。
//
// 普通节点向节点自己的地址和端口发起 TCP 连接，这个数字的含义是
// “该端点多久接受连接”，用于快速找出死节点。Hysteria2 运行在 QUIC/UDP 上，
// 不能通过 TCP 端口判断可用性，因此经由该节点向固定轻量 HTTP 目标发起真实
// GET 请求，以请求开始至收到响应头的时间作为代理延迟（HTTP TTFB）。
//
// 普通节点的 TCP 端口探测刻意不尝试 TLS 或 REALITY 握手：错误的 SNI 或公钥
// 会把可用节点报成死节点，那比诚实的“端口有响应”更令人困惑。Hysteria2 的
// HTTP 探测则经由节点实际建立完整代理连接并请求目标地址，其耗时包含该代理
// 路径上的连接与响应头等待，不代表单独的 QUIC 握手时间。
type Runner struct {
	// Dial 与 Now 可注入，测试因此能获得确定的时间。
	Dial Dialer
	Now  func() time.Time
	// HTTPClientForNode 为需要真实 HTTP 请求的协议提供经节点转发的客户端。
	// 生产环境由 Service 绑定到 clientForNode；测试可注入本地 mock。
	HTTPClientForNode HTTPClientFunc

	// Concurrency 限制同时探测的节点数；Timeout 限制单个节点的探测时长。
	Concurrency int
	Timeout     time.Duration

	mu       sync.Mutex
	stealth  store.StealthConfig
	probeURL string
	results  map[string]Latency
	history  map[string][]int64
	// generation 防止已取消的运行写入更新的运行：取消后立即重新开始时，
	// 旧运行的残余任务不得覆盖新结果。
	generation  uint64
	running     bool
	lastStartAt time.Time
	cancel      context.CancelFunc
	onChange    func()
	onHistory   func(map[string][]int64)
	done        chan struct{}
}

// New 返回使用真实网络的探测器。
func New() *Runner {
	concurrency, timeout := normalizedProbeLimits(0, 0)
	return &Runner{
		Dial: func(ctx context.Context, addr string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "tcp", addr)
		},
		Now:         time.Now,
		Concurrency: concurrency,
		Timeout:     timeout,
		stealth:     store.DefaultStealthConfig(),
		probeURL:    store.DefaultSettings().ProbeURL,
		results:     map[string]Latency{},
		history:     map[string][]int64{},
	}
}

// SetStealth 更新延迟探测请求使用的抗审查伪装配置。
func (p *Runner) SetStealth(cfg store.StealthConfig) {
	p.mu.Lock()
	p.stealth = prefs.CloneStealth(cfg)
	p.mu.Unlock()
}

// SetProbeURL 更新 Hysteria2 经节点请求的轻量 HTTP 探测目标。
// 空值或非 http(s) 地址回退到默认的 204 端点。
func (p *Runner) SetProbeURL(raw string) {
	raw = strings.TrimSpace(raw)
	if !prefs.IsHTTPURL(raw) {
		raw = store.DefaultSettings().ProbeURL
	}
	p.mu.Lock()
	p.probeURL = raw
	p.mu.Unlock()
}

func (p *Runner) probeTargetURL() string {
	p.mu.Lock()
	target := p.probeURL
	p.mu.Unlock()
	if !prefs.IsHTTPURL(target) {
		return store.DefaultSettings().ProbeURL
	}
	return target
}

// NewHTTPRequest 构造应用了 probe 作用域伪装请求头的 HTTP 探测请求，避免暴露 Go 默认客户端指纹。
func (p *Runner) NewHTTPRequest(ctx context.Context, targetURL string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	cfg := prefs.CloneStealth(p.stealth)
	p.mu.Unlock()
	if prefs.IsZeroStealth(cfg) {
		cfg = store.DefaultStealthConfig()
	}
	stealth.ApplyHTTPHeaders(req, cfg, stealth.ScopeProbe)
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", prefs.UserAgent)
	}
	return req, nil
}

// SetLimits 更新下一次运行使用的并发数与单节点超时。非法值回退到默认值，
// 过大的并发数会被限制在支持的上限内。
func (p *Runner) SetLimits(concurrency int, timeout time.Duration) {
	concurrency, timeout = normalizedProbeLimits(concurrency, timeout)
	p.mu.Lock()
	p.Concurrency = concurrency
	p.Timeout = timeout
	p.mu.Unlock()
}

// SetOnChange 注册请求重绘的回调。
func (p *Runner) SetOnChange(fn func()) {
	p.mu.Lock()
	p.onChange = fn
	p.mu.Unlock()
}

// Result 返回单个节点的延迟。
func (p *Runner) Result(id string) Latency {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.results[id]
}

// Results 返回全部结果的副本。
func (p *Runner) Results() map[string]Latency {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make(map[string]Latency, len(p.results))
	for k, v := range p.results {
		out[k] = v
	}
	return out
}

// Running 返回是否有运行正在进行。
func (p *Runner) Running() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.running
}

// LastStartAt 返回最近一次启动测速的时间（用于定时自动测速避让刚执行过的手动测速）。
func (p *Runner) LastStartAt() time.Time {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.lastStartAt
}

// Start 探测 list 中的每个节点，并在每个结果落地时报告。
//
// 使用有上限的 worker pool，而不是为每个节点创建一个 goroutine。结果仍
// 逐个到达，列表会边测边填。运行期间再次启动会重启本次运行，这正是按钮
// 应有的语义。
func (p *Runner) Start(list []store.Profile) {
	p.mu.Lock()
	if p.cancel != nil {
		p.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel = cancel
	p.generation++
	gen := p.generation
	p.running = true
	p.lastStartAt = time.Now()
	concurrency, timeout := normalizedProbeLimits(p.Concurrency, p.Timeout)
	done := make(chan struct{})
	p.done = done
	// 先把所有节点标为 pending，让列表显示排队情况。
	for _, prof := range list {
		p.results[prof.ID] = Latency{State: Pending}
	}
	p.mu.Unlock()
	p.notify()

	go p.run(ctx, list, gen, done, concurrency, timeout)
}

// run 执行一次延迟测试。任务通过无缓冲通道分发给固定数量的 worker，
// 因此连接数有明确上限，也不会因为节点很多而创建同等数量的 goroutine。
func (p *Runner) run(
	ctx context.Context,
	list []store.Profile,
	gen uint64,
	done chan struct{},
	concurrency int,
	timeout time.Duration,
) {
	defer close(done)
	defer func() {
		p.mu.Lock()
		if p.generation == gen {
			p.running = false
		}
		p.mu.Unlock()
		p.notify()
	}()

	workers := min(concurrency, len(list))
	if workers == 0 {
		return
	}

	jobs := make(chan store.Profile)
	var recorded atomicBool
	var wg sync.WaitGroup
	wg.Add(workers)
	for range workers {
		go func() {
			defer wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case prof, ok := <-jobs:
					if !ok || ctx.Err() != nil {
						return
					}
					res := p.probeOne(ctx, prof, timeout)
					if p.publish(gen, prof.ID, res) {
						if res.State == OK || res.State == Failed {
							recorded.setTrue()
						}
						p.notify()
					}
				}
			}
		}()
	}

feed:
	for _, prof := range list {
		select {
		case jobs <- prof:
		case <-ctx.Done():
			break feed
		}
	}
	close(jobs)
	wg.Wait()

	if recorded.isTrue() {
		p.mu.Lock()
		fn := p.onHistory
		var snap map[string][]int64
		if fn != nil && len(p.history) > 0 {
			snap = make(map[string][]int64, len(p.history))
			for id, samples := range p.history {
				if len(samples) > 0 {
					snap[id] = append([]int64(nil), samples...)
				}
			}
		}
		p.mu.Unlock()
		if fn != nil && len(snap) > 0 {
			fn(snap)
		}
	}
}

type atomicBool struct {
	mu sync.Mutex
	v  bool
}

func (b *atomicBool) setTrue()     { b.mu.Lock(); b.v = true; b.mu.Unlock() }
func (b *atomicBool) isTrue() bool { b.mu.Lock(); defer b.mu.Unlock(); return b.v }

// publish 只让当前代的任务写入结果，防止取消后的迟到结果覆盖新一轮运行。
func (p *Runner) publish(gen uint64, id string, result Latency) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.generation != gen {
		return false
	}
	p.results[id] = result
	if p.history == nil {
		p.history = map[string][]int64{}
	}
	switch result.State {
	case OK:
		sample := max(int64(0), result.MS)
		hist := append(p.history[id], sample)
		if len(hist) > store.MaxLatencyHistory {
			hist = hist[len(hist)-store.MaxLatencyHistory:]
		}
		p.history[id] = hist
	case Failed:
		hist := append(p.history[id], -1)
		if len(hist) > store.MaxLatencyHistory {
			hist = hist[len(hist)-store.MaxLatencyHistory:]
		}
		p.history[id] = hist
	}
	return true
}

// Cancel 停止运行，并把仍在排队的节点标为跳过，避免它们永远转圈。
func (p *Runner) Cancel() {
	p.mu.Lock()
	if p.cancel != nil {
		p.cancel()
		p.cancel = nil
	}
	p.generation++
	for id, r := range p.results {
		if r.State == Pending {
			p.results[id] = Latency{State: Skipped, Error: "已取消"}
		}
	}
	p.running = false
	p.mu.Unlock()
	p.notify()
}

// Wait 阻塞到当前运行结束。测试使用它；UI 不使用，因为阻塞会冻结一帧。
func (p *Runner) Wait() {
	p.mu.Lock()
	done, running := p.done, p.running
	p.mu.Unlock()
	if running && done != nil {
		<-done
	}
}

// notify 在锁外请求重绘。
func (p *Runner) notify() {
	p.mu.Lock()
	fn := p.onChange
	p.mu.Unlock()
	if fn != nil {
		fn()
	}
}

// probeOne 测量一个节点。
func (p *Runner) probeOne(ctx context.Context, prof store.Profile, timeout time.Duration) Latency {
	if prof.Protocol == store.ProtoHysteria2 || prof.Protocol == "hysteria" {
		return p.probeHTTP(ctx, prof, timeout)
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	addr := net.JoinHostPort(prof.Address, strconv.Itoa(prof.Port))
	start := p.Now()

	dial := p.Dial
	if dial == nil {
		dial = New().Dial
	}
	conn, err := dial(ctx, addr)
	if err != nil {
		return Latency{State: Failed, Error: diag.TrimDetail(err.Error())}
	}
	conn.Close()

	ms := p.Now().Sub(start).Milliseconds()
	if ms < 0 {
		// 注入的时钟若倒退，不能输出负延迟；报告零而不是无意义的数值。
		ms = 0
	}
	return Latency{State: OK, MS: ms}
}

// probeHTTP 通过节点发出真实 HTTP GET，并测量请求开始至收到响应头的耗时。
// 它不读取响应正文，避免把测速变成下载；非 2xx 响应与请求错误都报告失败。
func (p *Runner) probeHTTP(ctx context.Context, prof store.Profile, timeout time.Duration) Latency {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := p.NewHTTPRequest(ctx, p.probeTargetURL())
	if err != nil {
		return Latency{State: Failed, Error: probeErrorDetail(err)}
	}
	clientForNode := p.HTTPClientForNode
	if clientForNode == nil {
		return Latency{State: Failed, Error: "未配置节点 HTTP 探测通道"}
	}
	client, cleanup, err := clientForNode(ctx, prof)
	if cleanup != nil {
		defer cleanup()
	}
	if err != nil {
		return Latency{State: Failed, Error: probeErrorDetail(err)}
	}
	if client == nil {
		return Latency{State: Failed, Error: "节点 HTTP 探测通道不可用"}
	}

	start := p.Now()
	resp, err := client.Do(req)
	ms := p.Now().Sub(start).Milliseconds()
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	if err != nil {
		return Latency{State: Failed, Error: probeErrorDetail(err)}
	}
	if resp == nil {
		return Latency{State: Failed, Error: "HTTP 探测未返回响应"}
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return Latency{State: Failed, Error: fmt.Sprintf("HTTP 探测返回 %d", resp.StatusCode)}
	}
	if ms < 0 {
		ms = 0
	}
	return Latency{State: OK, MS: ms}
}

func probeErrorDetail(err error) string {
	if err == nil {
		return ""
	}
	return diag.ScrubErrorDetail(err.Error())
}

// normalizedProbeLimits 返回可安全用于运行的限制值。默认值来自存储设置，
// 保证新建的探测器与设置页显示的值一致。
func normalizedProbeLimits(concurrency int, timeout time.Duration) (int, time.Duration) {
	defaults := store.DefaultSettings()
	if concurrency <= 0 {
		concurrency = defaults.LatencyConcurrency
	}
	if concurrency > ConcurrencyMax {
		concurrency = ConcurrencyMax
	}
	if timeout <= 0 {
		timeout = time.Duration(defaults.LatencyTimeoutMS) * time.Millisecond
	}
	if maxTimeout := time.Duration(TimeoutMSMax) * time.Millisecond; timeout > maxTimeout {
		timeout = maxTimeout
	}
	return concurrency, timeout
}

// Label 是节点行展示单个探测结果的文字。
func Label(l Latency) string {
	switch l.State {
	case Pending:
		return "…"
	case OK:
		return strconv.FormatInt(l.MS, 10) + " ms"
	case Failed:
		return "失败"
	case Skipped:
		return "—"
	default:
		return ""
	}
}
