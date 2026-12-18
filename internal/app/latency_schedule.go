package app

import (
	"context"
	"time"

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
				if mins < LatencyIntervalMinutesMin {
					mins = store.DefaultLatencyIntervalMinutes
				}
				if mins > LatencyIntervalMinutesMax {
					mins = LatencyIntervalMinutesMax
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
