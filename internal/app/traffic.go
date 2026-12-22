package app

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/sbgayhub/vray/internal/app/telemetry"
	"github.com/sbgayhub/vray/internal/core/apiclient"
	"github.com/sbgayhub/vray/internal/core/configgen"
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
