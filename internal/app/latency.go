package app

import (
	"context"
	"net/http"
	"time"

	"github.com/sbgayhub/vray/internal/app/probe"
	"github.com/sbgayhub/vray/internal/store"
)

// RunLatencyScheduler 按用户设置的分钟间隔（默认 5 分钟）在后台自动测量全部节点的建连延迟，
// 持续更新节点列表的「最近 10 次」延迟迷你图并持久化样本。
func (s *Service) RunLatencyScheduler(ctx context.Context) <-chan struct{} {
	return s.runAsync(func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		lastRun := time.Now()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				snap := s.state.Snapshot()
				if !snap.Settings.AutoLatencyTest || len(snap.Profiles) == 0 || s.Testing() {
					continue
				}
				mins := snap.Settings.LatencyIntervalMinutes
				if mins < probe.IntervalMinutesMin {
					mins = store.DefaultLatencyIntervalMinutes
				}
				if mins > probe.IntervalMinutesMax {
					mins = probe.IntervalMinutesMax
				}
				interval := time.Duration(mins) * time.Minute
				if manualAt := s.Prober().LastStartAt(); manualAt.After(lastRun) {
					lastRun = manualAt
				}
				if now.Sub(lastRun) < interval {
					continue
				}
				d, err := s.store.Load()
				if err != nil || d.Settings.AutoLatencyOff || len(d.Profiles) == 0 {
					continue
				}
				lastRun = now
				prober := s.proberForSettings(d.Settings)
				prober.Start(d.Profiles)
				done := make(chan struct{})
				go func() {
					prober.Wait()
					close(done)
				}()
				select {
				case <-ctx.Done():
					prober.Cancel()
					return
				case <-done:
				}
			}
		}
	})
}

// Prober 返回延迟探测器，首次使用时创建。
//
// 视图通过它读取结果，自己从不拨号，因为一帧绝不能阻塞。
// 重绘通过与状态相同的回调请求，因此结果落地后会在下一帧出现。
func (s *Service) Prober() *probe.Runner {
	s.viewMu.Lock()
	defer s.viewMu.Unlock()
	if s.prober == nil {
		s.prober = probe.New()
		s.prober.SetOnChange(s.state.notifier())
		s.prober.SetOnHistory(s.persistLatencyHistory)
		s.prober.HTTPClientForNode = func(ctx context.Context, prof store.Profile) (*http.Client, func(), error) {
			return s.clientForNode(ctx, viewOf(prof))
		}
	}
	return s.prober
}

func (s *Service) persistLatencyHistory(history map[string][]int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, err := s.store.Load()
	if err != nil {
		return
	}
	if d.LatencyHistory == nil {
		d.LatencyHistory = make(map[string][]int64, len(history))
	}
	for id, samples := range history {
		if len(samples) > 0 {
			d.LatencyHistory[id] = append([]int64(nil), samples...)
		}
	}
	_ = s.store.Save(d)
}

// LatencyHistory 返回全部节点最近最多 12 次延迟测试样本。
func (s *Service) LatencyHistory() map[string][]int64 {
	s.viewMu.RLock()
	p := s.prober
	s.viewMu.RUnlock()
	if p == nil {
		return nil
	}
	return p.History()
}

// LatencyHistoryOf 返回单个节点最近最多 12 次延迟测试样本。
func (s *Service) LatencyHistoryOf(id string) []int64 {
	s.viewMu.RLock()
	p := s.prober
	s.viewMu.RUnlock()
	if p == nil {
		return nil
	}
	return p.HistoryOf(id)
}

// proberForSettings 把用户配置应用到探测器。设置在每次启动测试时读取，
// 因此保存后无需重启应用，也不会影响正在进行的上一轮测试。
func (s *Service) proberForSettings(set store.Settings) *probe.Runner {
	timeoutMS := set.LatencyTimeoutMS
	if timeoutMS < probe.TimeoutMSMin || timeoutMS > probe.TimeoutMSMax {
		timeoutMS = store.DefaultSettings().LatencyTimeoutMS
	}
	prober := s.Prober()
	prober.SetLimits(set.LatencyConcurrency, time.Duration(timeoutMS)*time.Millisecond)
	prober.SetStealth(set.EffectiveStealth())
	prober.SetProbeURL(set.ProbeURL)
	return prober
}

// TestAll 探测所有已存储节点。
//
// 列表在返回前读取，因此紧接着等待本次运行的调用方（或测试）不会与
// 存储读取竞争而找不到运行记录。存储读取很廉价且已被上次 Load 缓存；
// 真正必须离开调用线程的是探测本身。
func (s *Service) TestAll() {
	d, err := s.store.Load()
	if err != nil {
		s.setProblem("STORE_ERROR", "读取配置失败", err)
		return
	}
	s.proberForSettings(d.Settings).Start(d.Profiles)
}

// CancelTest 停止测速运行。
func (s *Service) CancelTest() {
	s.viewMu.RLock()
	p := s.prober
	s.viewMu.RUnlock()
	if p != nil {
		p.Cancel()
	}
}

// Latencies 返回每个节点的探测结果，供列表绘制。
func (s *Service) Latencies() map[string]probe.Latency {
	s.viewMu.RLock()
	p := s.prober
	s.viewMu.RUnlock()
	if p == nil {
		return nil
	}
	return p.Results()
}

// Testing 返回是否有测速正在运行。
func (s *Service) Testing() bool {
	s.viewMu.RLock()
	p := s.prober
	s.viewMu.RUnlock()
	return p != nil && p.Running()
}
