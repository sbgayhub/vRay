package telemetry

import (
	"context"
	"strings"
	"sync"
	"time"
)

// Traffic contains rates and totals reported by the sampler.
type Traffic struct {
	UpBps     int64
	DownBps   int64
	TotalUp   int64
	TotalDown int64
}

// StatsSource reads cumulative traffic counters.
type StatsSource interface {
	Counters(ctx context.Context, names []string, reset bool) (map[string]int64, error)
}

// Sampler converts cumulative byte counters into transfer rates.
type Sampler struct {
	mu     sync.Mutex
	src    StatsSource
	names  []string
	last   map[string]int64
	lastAt time.Time
	out    func(Traffic)

	totalUp, totalDown int64
	stop               chan struct{}
	done               chan struct{}
	interval           time.Duration
	intervalChanged    chan struct{}
}

// NewSampler returns a sampler that reports rates to onTraffic.
func NewSampler(src StatsSource, names []string, onTraffic func(Traffic)) *Sampler {
	return &Sampler{
		src:   src,
		names: append([]string(nil), names...),
		last:  map[string]int64{},
		out:   onTraffic,
	}
}

// Start begins sampling at interval. Repeated calls do nothing.
func (s *Sampler) Start(interval time.Duration) {
	s.mu.Lock()
	if s.stop != nil {
		s.mu.Unlock()
		return
	}
	stop, done := make(chan struct{}), make(chan struct{})
	s.stop, s.done = stop, done
	s.interval = interval
	changed := make(chan struct{}, 1)
	s.intervalChanged = changed
	s.last = map[string]int64{}
	s.lastAt = time.Time{}
	s.totalUp, s.totalDown = 0, 0
	s.mu.Unlock()

	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		s.sample()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				s.sample()
			case <-changed:
				s.mu.Lock()
				next := s.interval
				s.mu.Unlock()
				ticker.Reset(next)
			}
		}
	}()
}

// SetInterval changes the sampling interval without resetting its baseline.
func (s *Sampler) SetInterval(interval time.Duration) {
	if interval <= 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.interval == interval {
		return
	}
	s.interval = interval
	select {
	case s.intervalChanged <- struct{}{}:
	default:
	}
}

// Stop ends sampling and waits for the loop to exit. It is safe to call repeatedly.
func (s *Sampler) Stop() {
	s.mu.Lock()
	stop, done := s.stop, s.done
	s.stop, s.done = nil, nil
	s.mu.Unlock()
	if stop == nil {
		return
	}
	close(stop)
	<-done
}

// Running reports whether the sampling loop is active.
func (s *Sampler) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stop != nil
}

// Interval returns the currently configured sampling interval.
func (s *Sampler) Interval() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.interval
}

func (s *Sampler) sample() {
	s.mu.Lock()
	src, names, out := s.src, s.names, s.out
	s.mu.Unlock()
	if src == nil || len(names) == 0 {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	now := time.Now()
	counters, err := src.Counters(ctx, names, false)
	if err != nil {
		return
	}

	s.mu.Lock()
	prev, prevAt := s.last, s.lastAt
	s.last, s.lastAt = counters, now
	if prevAt.IsZero() {
		s.mu.Unlock()
		return
	}
	elapsed := now.Sub(prevAt).Seconds()
	if elapsed <= 0 {
		s.mu.Unlock()
		return
	}

	var result Traffic
	for _, name := range names {
		delta := counters[name] - prev[name]
		if delta < 0 {
			delta = 0
		}
		switch CounterDirection(name) {
		case "uplink":
			result.UpBps += int64(float64(delta) / elapsed)
			result.TotalUp += delta
		case "downlink":
			result.DownBps += int64(float64(delta) / elapsed)
			result.TotalDown += delta
		}
	}
	s.totalUp += result.TotalUp
	s.totalDown += result.TotalDown
	result.TotalUp, result.TotalDown = s.totalUp, s.totalDown
	s.mu.Unlock()

	// The callback may update application state and notify the UI; never call it under the sampler lock.
	if out != nil {
		out(result)
	}
}

// CounterDirection extracts the direction suffix from a counter name.
func CounterDirection(name string) string {
	switch {
	case strings.HasSuffix(name, "uplink"):
		return "uplink"
	case strings.HasSuffix(name, "downlink"):
		return "downlink"
	default:
		return ""
	}
}
