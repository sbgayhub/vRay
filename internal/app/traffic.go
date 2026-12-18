package app

import (
	"time"

	"github.com/sbgayhub/vray/internal/app/telemetry"
)

// StatsSource reads traffic counters. The telemetry package owns the sampler
// implementation; this alias preserves the app-facing service API.
type StatsSource = telemetry.StatsSource

// Sampler is the app-facing alias for the traffic sampler.
type Sampler = telemetry.Sampler

const (
	SampleVisible        = time.Second
	SampleHidden         = 3 * time.Second
	TrafficHistoryWindow = 30 * time.Second
	TrafficHistoryPoints = 31
)

// NewSampler constructs the telemetry sampler while preserving the historical
// app package entry point used by the service and callers.
func NewSampler(src StatsSource, names []string, onTraffic func(Traffic)) *Sampler {
	if onTraffic == nil {
		return telemetry.NewSampler(src, names, nil)
	}
	return telemetry.NewSampler(src, names, func(t telemetry.Traffic) {
		onTraffic(Traffic(t))
	})
}

func directionOf(name string) string { return telemetry.CounterDirection(name) }
