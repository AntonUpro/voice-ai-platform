package audiosocket

import (
	"context"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/session"
)

type metrics struct {
	ready               atomic.Bool
	mu                  sync.Mutex
	totals              Stats
	response, interrupt window
}

type Stats struct {
	Calls, Active, Peak, Rejected, Errors, ModelFailures int
	Response, Interrupt                                  Latency
}

type Latency struct {
	Count                int
	P50Millis, P95Millis float64
}

// Bound memory independently of uptime. Percentiles use the last 1024 observations.
type window struct {
	samples [1024]time.Duration
	count   int
}

func (w *window) add(d time.Duration) {
	w.samples[w.count%len(w.samples)] = d
	w.count++
}

func (w *window) snapshot() Latency {
	if w.count == 0 {
		return Latency{}
	}
	v := slices.Clone(w.samples[:min(w.count, len(w.samples))])
	slices.Sort(v)
	quantile := func(p int) float64 { return float64(v[(len(v)*p-1)/100]) / float64(time.Millisecond) }
	return Latency{w.count, quantile(50), quantile(95)}
}

func (m *metrics) Ready() bool { return m.ready.Load() }

func (m *metrics) Snapshot() Stats {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := m.totals
	out.Response = m.response.snapshot()
	out.Interrupt = m.interrupt.snapshot()
	return out
}

func (m *metrics) reject() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.totals.Rejected++
}

func (m *metrics) begin() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.totals.Calls++
	m.totals.Active++
	m.totals.Peak = max(m.totals.Peak, m.totals.Active)
}

func (m *metrics) end(err error, failed bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.totals.Active--
	if err != nil {
		m.totals.Errors++
	}
	if failed {
		m.totals.ModelFailures++
	}
}

// Time the local stop and first successful write, excluding the opening question.
type observed struct {
	*Media
	stats *metrics
	// Run starts the next writer only after the previous writer stops.
	final time.Time
}

func (o *observed) Write(ctx context.Context, b []byte) error {
	if err := o.Media.Write(ctx, b); err != nil {
		return err
	}
	if !o.final.IsZero() {
		elapsed := time.Since(o.final)
		o.stats.mu.Lock()
		o.stats.response.add(elapsed)
		o.stats.mu.Unlock()
		o.final = time.Time{}
	}
	return nil
}

func (m *metrics) run(ctx context.Context, s session.Session, media *Media) (session.Result, error) {
	o := &observed{Media: media, stats: m}
	s.OnInterrupt = func(d time.Duration) {
		m.mu.Lock()
		m.interrupt.add(d)
		m.mu.Unlock()
	}
	s.OnFinal = func(at time.Time) { o.final = at }
	return s.Run(ctx, o)
}
