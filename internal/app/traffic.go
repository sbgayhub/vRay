package app

import (
	"context"
	"log/slog"
	"runtime/debug"
	"strings"
	"time"

	"github.com/sbgayhub/vray/internal/app/probe"
	"github.com/sbgayhub/vray/internal/app/telemetry"
	xcore "github.com/sbgayhub/vray/internal/core"
	"github.com/sbgayhub/vray/internal/core/apiclient"
	"github.com/sbgayhub/vray/internal/core/configgen"
	"github.com/sbgayhub/vray/internal/diag"
	"github.com/sbgayhub/vray/internal/store"
)

const (
	SampleVisible        = time.Second
	SampleHidden         = 3 * time.Second
	TrafficHistoryWindow = 30 * time.Second
	TrafficHistoryPoints = 31
)

// AttachStats 给服务注入计数源，连接后即可启动流量采样。启动时调用一次；
// 测试可跳过。
func (s *Service) AttachStats(src telemetry.StatsSource) {
	s.mu.Lock()
	s.stopSamplingLocked()
	s.closeStatsLocked()
	s.stats = src
	s.mu.Unlock()
}

// startSamplingLocked 为新连接启动流量采样。调用方持有 mu。
func (s *Service) startSamplingLocked() {
	if s.stats == nil {
		return
	}
	s.stopSamplingLocked()

	// 只读取代理出站的计数：那才是承载用户流量的隧道。累加所有出站会把
	// API 自身的回环字节也算作用户流量。
	names := []string{
		configgen.Name(configgen.ScopeOutbound, configgen.TagProxy, configgen.DirUplink),
		configgen.Name(configgen.ScopeOutbound, configgen.TagProxy, configgen.DirDownlink),
	}
	source := s.stats
	id := s.state.Snapshot().Active
	if len(s.policyCounterNodes) > 0 {
		names = []string{}
		for tag := range s.policyCounterNodes {
			names = append(
				names,
				configgen.Name(configgen.ScopeOutbound, tag, configgen.DirUplink),
				configgen.Name(configgen.ScopeOutbound, tag, configgen.DirDownlink),
			)
		}
		source = &policyCounterSource{StatsSource: s.stats, service: s, nodes: s.policyCounterNodes, last: map[string]int64{}}
		id = ""
	}
	previous := store.Transfer{}
	s.sampler = telemetry.NewSampler(source, names, func(t Traffic) {
		s.recordTraffic(id, &previous, t)
	})
	s.sampler.Start(s.sampleInterval())
}

func (s *Service) sampleInterval() time.Duration {
	if s.windowHidden.Load() {
		return SampleHidden
	}
	return SampleVisible
}

// SetWindowVisible 降低后台轮询频率。原生回调立即发布最新可见性；工作
// goroutine 不会因连接操作阻塞窗口，即使事件合并也会应用最新值。
func (s *Service) SetWindowVisible(visible bool) {
	if s.windowHidden.Swap(!visible) == !visible {
		return
	}
	go func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.sampler != nil {
			s.sampler.SetInterval(s.sampleInterval())
		}
	}()
}

// stopSamplingLocked 结束采样。调用方持有 mu。
func (s *Service) stopSamplingLocked() {
	if s.sampler != nil {
		s.sampler.Stop()
		s.sampler = nil
		if err := s.flushTrafficLocked(); err != nil {
			slog.Error("写入流量统计失败", "错误", err)
		}
	}
}

func (s *Service) closeStatsLocked() {
	if s.statsOwnedEngine {
		s.stats = nil
		s.statsOwnedEngine = false
	}
	if s.statsClient != nil {
		_ = s.statsClient.Close()
		if s.stats == s.statsClient {
			s.stats = nil
		}
		s.statsClient = nil
	}
}

// attachRealStatsLocked 优先使用同进程内核的内存计数器直读，仅在显式指定了 API 端口时回退到回环 gRPC 客户端。
func (s *Service) attachRealStatsLocked() {
	if s.apiPort == 0 {
		if inProc, ok := s.engine.(telemetry.StatsSource); ok {
			s.stats = inProc
			s.statsOwnedEngine = true
			return
		}
	}
	port := s.apiPortLocked()
	if port <= 0 {
		return
	}
	client := apiclient.New(port)
	if err := client.Connect(context.Background()); err != nil {
		slog.Error("连接统计 API 失败", "端口", port, "错误", err)
		return
	}
	s.stats = client
	s.statsClient = client
}

// TrafficPoint 是真实采样器的观测值，绝不是 UI 生成的值。
type TrafficPoint struct {
	At      time.Time `json:"at"`
	UpBps   int64     `json:"upBps"`
	DownBps int64     `json:"downBps"`
}

func (s *Service) recordTraffic(id string, previous *store.Transfer, traffic Traffic) {
	up := max(0, traffic.TotalUp-previous.Upload)
	down := max(0, traffic.TotalDown-previous.Download)
	previous.Upload, previous.Download = traffic.TotalUp, traffic.TotalDown
	if id != "" && (up > 0 || down > 0) {
		s.trafficDirty.Store(true)
	}
	s.state.Update(func(sn *Snapshot) {
		sn.Traffic = traffic
		if sn.Usage == nil {
			sn.Usage = make(map[string]store.Transfer)
		}
		if id != "" {
			usage := sn.Usage[id]
			usage.Upload += up
			usage.Download += down
			sn.Usage[id] = usage
		}
		now := time.Now()
		sn.History = append(sn.History, TrafficPoint{At: now, UpBps: traffic.UpBps, DownBps: traffic.DownBps})
		first := 0
		for first < len(sn.History) && now.Sub(sn.History[first].At) > TrafficHistoryWindow {
			first++
		}
		if len(sn.History)-first > TrafficHistoryPoints {
			first = len(sn.History) - TrafficHistoryPoints
		}
		if first > 0 {
			sn.History = append([]TrafficPoint(nil), sn.History[first:]...)
		}
	})
}

func (s *Service) flushTrafficLocked() error {
	if !s.trafficDirty.Swap(false) {
		return nil
	}
	d, err := s.store.Load()
	if err != nil {
		s.trafficDirty.Store(true)
		return err
	}
	d.Usage = s.state.Snapshot().Usage
	if err := s.store.Save(d); err != nil {
		s.trafficDirty.Store(true)
		return err
	}
	return nil
}

// FlushTraffic 在正常退出、内核拆除前调用。
func (s *Service) FlushTraffic() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sampler != nil {
		s.sampler.Stop()
		s.sampler = nil
	}
	s.closeStatsLocked()
	return s.flushTrafficLocked()
}

// 这个包装器归单个采样器所有。分组计数始终归属于实际承载流量的节点，
// 而不是先前选中的节点。
type policyCounterSource struct {
	telemetry.StatsSource
	service *Service
	nodes   map[string]string
	last    map[string]int64
	ready   bool
}

func (s *policyCounterSource) Counters(ctx context.Context, names []string, reset bool) (map[string]int64, error) {
	counters, err := s.StatsSource.Counters(ctx, names, reset)
	if err != nil {
		return nil, err
	}
	deltas := map[string]store.Transfer{}
	for name, value := range counters {
		parts := strings.Split(name, ">>>")
		if len(parts) != 4 {
			continue
		}
		id := s.nodes[parts[1]]
		if id == "" {
			continue
		}
		if s.ready {
			delta := max(0, value-s.last[name])
			usage := deltas[id]
			if parts[3] == "uplink" {
				usage.Upload += delta
			} else if parts[3] == "downlink" {
				usage.Download += delta
			}
			deltas[id] = usage
		}
		s.last[name] = value
	}
	s.ready = true
	if len(deltas) > 0 {
		for _, delta := range deltas {
			if delta.Upload > 0 || delta.Download > 0 {
				s.service.trafficDirty.Store(true)
				break
			}
		}
		s.service.state.Update(func(sn *Snapshot) {
			if sn.Usage == nil {
				sn.Usage = map[string]store.Transfer{}
			}
			for id, delta := range deltas {
				usage := sn.Usage[id]
				usage.Upload += delta.Upload
				usage.Download += delta.Download
				sn.Usage[id] = usage
			}
		})
	}
	return counters, nil
}

// Dashboard 是瞬时遥测，不会进入数据库。
type Dashboard struct {
	At               time.Time
	Memory           diag.MemoryStats
	Connections      int
	MemoryReleasing  bool
	MemoryReleasedAt time.Time
	PolicyExits      xcore.PolicyExits
	PolicySince      time.Time
}

// RefreshDashboard 由可见的首页按需驱动。内存采样不占用 UI 线程、
// 会合并请求，且不创建后台定时器。
func (s *Service) RefreshDashboard() {
	s.dashboardMu.Lock()
	s.state.mu.RLock()
	at := s.state.snap.Dashboard.At
	phase, since, group := s.state.snap.Phase, s.state.snap.Since, s.state.snap.Settings.ActiveGroup
	s.state.mu.RUnlock()
	if s.dashboardBusy || s.memoryRelease != nil || (!at.IsZero() && time.Since(at) < 2*time.Second) {
		s.dashboardMu.Unlock()
		return
	}
	s.dashboardBusy = true
	s.dashboardMu.Unlock()
	go func() {
		value := Dashboard{At: time.Now(), Memory: diag.ReadMemory(), Connections: s.ConnectionCount()}
		if phase == PhaseConnected && group != "" {
			if source, ok := s.engine.(interface{ PolicyExits() xcore.PolicyExits }); ok {
				value.PolicyExits = source.PolicyExits()
			}
		}
		s.state.Update(func(sn *Snapshot) {
			if value.At.After(sn.Dashboard.At) {
				sn.Dashboard.At = value.At
				sn.Dashboard.Memory = value.Memory
				sn.Dashboard.Connections = value.Connections
				if sn.Phase == phase && sn.Since.Equal(since) && sn.Settings.ActiveGroup == group {
					sn.Dashboard.PolicyExits = value.PolicyExits
					sn.Dashboard.PolicySince = since
				}
			}
		})
		s.dashboardMu.Lock()
		s.dashboardBusy = false
		s.dashboardMu.Unlock()
	}()
}

// ReleaseMemory 执行 GC 并把未使用的 Go 堆页归还操作系统。它只由显式
// 请求触发，从不周期执行；并发请求共享同一次运行。
func (s *Service) ReleaseMemory() <-chan struct{} {
	s.dashboardMu.Lock()
	if s.memoryRelease != nil {
		done := s.memoryRelease
		s.dashboardMu.Unlock()
		return done
	}
	done := make(chan struct{})
	s.memoryRelease = done
	s.dashboardMu.Unlock()
	s.state.Update(func(sn *Snapshot) { sn.Dashboard.MemoryReleasing = true })
	go func() {
		// FreeOSMemory 已包含 GC；再单独调用 runtime.GC 会收集两次。
		debug.FreeOSMemory()
		now, memory, connections := time.Now(), diag.ReadMemory(), s.ConnectionCount()
		s.state.Update(func(sn *Snapshot) {
			sn.Dashboard.At = now
			sn.Dashboard.Memory = memory
			sn.Dashboard.Connections = connections
			sn.Dashboard.MemoryReleasing = false
			sn.Dashboard.MemoryReleasedAt = now
		})
		s.dashboardMu.Lock()
		s.memoryRelease = nil
		close(done)
		s.dashboardMu.Unlock()
	}()
	return done
}

func (s *Service) ConnectionCount() int {
	if source, ok := s.engine.(interface{ ConnectionCount() int }); ok {
		return source.ConnectionCount()
	}
	return len(s.Connections())
}

func (s *Service) Latency(id string) probe.Latency {
	s.viewMu.RLock()
	p := s.prober
	s.viewMu.RUnlock()
	if p == nil {
		return probe.Latency{}
	}
	return p.Result(id)
}

// TestNode 只测量指定节点；现有的 TCP 端点探测不需要凭据。
func (s *Service) TestNode(id string) {
	if id == "" {
		return
	}
	go func() {
		d, err := s.store.Load()
		if err != nil {
			s.setProblem("STORE_ERROR", "读取配置失败", err)
			return
		}
		for _, profile := range d.Profiles {
			if profile.ID == id {
				s.proberForSettings(d.Settings).Start([]store.Profile{profile})
				return
			}
		}
		s.setProblem("NO_PROFILE", "找不到该节点", nil)
	}()
}

// Connections 读取瞬时连接元数据；它从不加载存储，也不持久化目标/来源地址。
func (s *Service) Connections() []xcore.Connection {
	if source, ok := s.engine.(interface{ Connections() []xcore.Connection }); ok {
		return source.Connections()
	}
	return nil
}
