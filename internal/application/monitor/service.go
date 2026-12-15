// Package monitor samples a router's runtime counters over time so an outage can be diagnosed afterwards.
package monitor

import (
	"context"
	"time"

	"github.com/sosalejandro/archer-opt/internal/domain/router"
	"github.com/sosalejandro/archer-opt/internal/ports"
)

// Events raised by the monitor itself (as opposed to router.DetectEvents).
const (
	EventUnresponsive = "router_unresponsive"
	EventRecovered    = "router_recovered"
)

// Sink receives every sample. Write must be safe to call from a single goroutine.
type Sink interface {
	Write(v any) error
}

// Sample is one monitoring record. Rates are bytes per second.
type Sample struct {
	Time           time.Time       `json:"time"`
	OK             bool            `json:"ok"`
	Error          string          `json:"error,omitempty"`
	UptimeTicks    int             `json:"uptime_ticks"`
	WANUp          bool            `json:"wan_up"`
	WANIP          string          `json:"wan_ip,omitempty"`
	InOctets       uint64          `json:"in_octets"`
	OutOctets      uint64          `json:"out_octets"`
	InBytesPerSec  float64         `json:"in_bytes_per_s"`
	OutBytesPerSec float64         `json:"out_bytes_per_s"`
	RouterOutRate  uint64          `json:"router_out_rate"`
	ClientCount    int             `json:"client_count"`
	Clients        []router.Client `json:"clients,omitempty"`
	Events         []string        `json:"events,omitempty"`
}

// Service polls a router and records samples.
type Service struct {
	gw       ports.TelemetryGateway
	sink     Sink
	password string
	now      func() time.Time
	sleep    func(ctx context.Context, d time.Duration) error

	loggedIn bool
	down     bool
	prev     *router.Telemetry
	prevAt   time.Time
}

// Option customises a Service (used for tests).
type Option func(*Service)

func WithClock(now func() time.Time) Option { return func(s *Service) { s.now = now } }

func WithSleep(f func(ctx context.Context, d time.Duration) error) Option {
	return func(s *Service) { s.sleep = f }
}

func NewService(gw ports.TelemetryGateway, sink Sink, password string, opts ...Option) *Service {
	s := &Service{gw: gw, sink: sink, password: password, now: time.Now, sleep: sleepCtx}
	for _, o := range opts {
		o(s)
	}
	return s
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// Tick takes one reading, writes the resulting sample to the sink and returns it.
func (s *Service) Tick(ctx context.Context) Sample {
	now := s.now()
	cur, err := s.read(ctx)
	var sample Sample
	if err != nil {
		sample = s.failed(now, err)
	} else {
		sample = s.succeeded(now, *cur)
	}
	_ = s.sink.Write(sample)
	return sample
}

func (s *Service) read(ctx context.Context) (*router.Telemetry, error) {
	if !s.loggedIn {
		if err := s.gw.Login(ctx, s.password); err != nil {
			return nil, err
		}
		s.loggedIn = true
	}
	tel, err := s.gw.ReadTelemetry(ctx)
	if err != nil {
		s.dropSession()
		return nil, err
	}
	return tel, nil
}

func (s *Service) dropSession() {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	s.gw.Logout(ctx)
	s.loggedIn = false
}

func (s *Service) failed(now time.Time, err error) Sample {
	sample := Sample{Time: now, OK: false, Error: err.Error()}
	if !s.down {
		sample.Events = []string{EventUnresponsive}
		s.down = true
	}
	return sample
}

func (s *Service) succeeded(now time.Time, cur router.Telemetry) Sample {
	sample := Sample{
		Time: now, OK: true,
		UptimeTicks: cur.UptimeTicks, WANUp: cur.WANUp, WANIP: cur.WANIP,
		InOctets: cur.InOctets, OutOctets: cur.OutOctets, RouterOutRate: cur.OutRate,
		ClientCount: len(cur.Clients),
	}
	if s.down {
		sample.Events = append(sample.Events, EventRecovered)
		s.down = false
	}
	if s.prev == nil {
		sample.Clients = cur.Clients
	} else {
		events := router.DetectEvents(*s.prev, cur)
		sample.Events = append(sample.Events, events...)
		secs := now.Sub(s.prevAt).Seconds()
		sample.InBytesPerSec = router.Rate(s.prev.InOctets, cur.InOctets, secs)
		sample.OutBytesPerSec = router.Rate(s.prev.OutOctets, cur.OutOctets, secs)
		if contains(events, router.EventClientsChanged) {
			sample.Clients = cur.Clients
		}
	}
	s.prev, s.prevAt = &cur, now
	return sample
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// Run samples every interval until maxSamples is reached (0 = unlimited) or ctx is cancelled.
// Cancellation is a normal stop and returns nil.
func (s *Service) Run(ctx context.Context, interval time.Duration, maxSamples int) error {
	defer func() {
		if s.loggedIn {
			s.dropSession()
		}
	}()
	for n := 1; ; n++ {
		s.Tick(ctx)
		if maxSamples > 0 && n >= maxSamples {
			return nil
		}
		if err := s.sleep(ctx, interval); err != nil {
			return nil
		}
	}
}
