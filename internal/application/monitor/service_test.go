package monitor_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sosalejandro/archer-opt/internal/application/monitor"
	"github.com/sosalejandro/archer-opt/internal/domain/router"
)

type fakeGateway struct {
	loginErr error
	readErr  error
	readings []router.Telemetry
	logins   int
	logouts  int
	reads    int
}

func (g *fakeGateway) Login(context.Context, string) error { g.logins++; return g.loginErr }
func (g *fakeGateway) Logout(context.Context)              { g.logouts++ }
func (g *fakeGateway) ReadTelemetry(context.Context) (*router.Telemetry, error) {
	g.reads++
	if g.readErr != nil {
		return nil, g.readErr
	}
	t := g.readings[0]
	if len(g.readings) > 1 {
		g.readings = g.readings[1:]
	}
	return &t, nil
}

type memSink struct{ samples []monitor.Sample }

func (m *memSink) Write(v any) error {
	m.samples = append(m.samples, v.(monitor.Sample))
	return nil
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func newService(gw *fakeGateway, sink *memSink, c *clock) *monitor.Service {
	return monitor.NewService(gw, sink, "pw", monitor.WithClock(c.now), monitor.WithSleep(func(ctx context.Context, d time.Duration) error {
		c.t = c.t.Add(d)
		return ctx.Err()
	}))
}

func tel(uptime int, in, out uint64, ips ...string) router.Telemetry {
	cs := make([]router.Client, 0, len(ips))
	for _, ip := range ips {
		cs = append(cs, router.Client{IP: ip})
	}
	return router.Telemetry{UptimeTicks: uptime, WANUp: true, InOctets: in, OutOctets: out, Clients: cs}
}

func TestTick_FirstSampleHasNoRatesAndListsClients(t *testing.T) {
	gw := &fakeGateway{readings: []router.Telemetry{tel(100, 1000, 5000, "192.168.0.2")}}
	sink := &memSink{}
	svc := newService(gw, sink, &clock{t: time.Unix(1000, 0)})
	s := svc.Tick(context.Background())
	if !s.OK || s.InBytesPerSec != 0 || s.OutBytesPerSec != 0 {
		t.Errorf("first sample must be ok with zero rates: %+v", s)
	}
	if s.ClientCount != 1 || len(s.Clients) != 1 {
		t.Errorf("first sample must list clients: %+v", s)
	}
	if len(sink.samples) != 1 {
		t.Errorf("sample must be written to the sink")
	}
}

func TestTick_ComputesRatesFromDeltas(t *testing.T) {
	c := &clock{t: time.Unix(1000, 0)}
	gw := &fakeGateway{readings: []router.Telemetry{tel(100, 1000, 5000, "a"), tel(110, 3000, 5500, "a")}}
	svc := newService(gw, &memSink{}, c)
	svc.Tick(context.Background())
	c.t = c.t.Add(10 * time.Second)
	s := svc.Tick(context.Background())
	if s.InBytesPerSec != 200 || s.OutBytesPerSec != 50 {
		t.Errorf("got in=%v out=%v; want 200 and 50", s.InBytesPerSec, s.OutBytesPerSec)
	}
	if len(s.Clients) != 0 {
		t.Errorf("client list must only be emitted when it changes: %+v", s.Clients)
	}
}

func TestTick_RebootEvent(t *testing.T) {
	c := &clock{t: time.Unix(1000, 0)}
	gw := &fakeGateway{readings: []router.Telemetry{tel(5000, 9, 9, "a"), tel(12, 1, 1, "a")}}
	svc := newService(gw, &memSink{}, c)
	svc.Tick(context.Background())
	s := svc.Tick(context.Background())
	if len(s.Events) != 1 || s.Events[0] != router.EventReboot {
		t.Errorf("want reboot event, got %v", s.Events)
	}
	if s.InBytesPerSec != 0 {
		t.Errorf("counters reset on reboot must not produce a negative or huge rate: %v", s.InBytesPerSec)
	}
}

func TestTick_UnresponsiveRouterAndRecovery(t *testing.T) {
	c := &clock{t: time.Unix(1000, 0)}
	gw := &fakeGateway{readings: []router.Telemetry{tel(100, 1, 1, "a")}}
	sink := &memSink{}
	svc := newService(gw, sink, c)
	svc.Tick(context.Background())

	gw.readErr = errors.New("context deadline exceeded")
	s := svc.Tick(context.Background())
	if s.OK || s.Error == "" {
		t.Fatalf("a failed read must be recorded as not ok with the error: %+v", s)
	}
	if len(s.Events) != 1 || s.Events[0] != monitor.EventUnresponsive {
		t.Errorf("want unresponsive event, got %v", s.Events)
	}
	if gw.logouts == 0 {
		t.Error("a failed read must drop the session so the next tick logs in again")
	}

	s = svc.Tick(context.Background())
	if s.OK || len(s.Events) != 0 {
		t.Errorf("staying down must not repeat the transition event: %+v", s)
	}

	gw.readErr = nil
	s = svc.Tick(context.Background())
	if !s.OK || len(s.Events) != 1 || s.Events[0] != monitor.EventRecovered {
		t.Errorf("want recovered event, got %+v", s)
	}
}

func TestTick_LoginFailureIsRecorded(t *testing.T) {
	gw := &fakeGateway{loginErr: errors.New("connection refused"), readings: []router.Telemetry{tel(1, 1, 1)}}
	s := newService(gw, &memSink{}, &clock{t: time.Unix(1, 0)}).Tick(context.Background())
	if s.OK || s.Error == "" {
		t.Errorf("login failure must be recorded: %+v", s)
	}
	if gw.reads != 0 {
		t.Error("must not read telemetry without a session")
	}
}

func TestRun_StopsAtMaxSamples(t *testing.T) {
	gw := &fakeGateway{readings: []router.Telemetry{tel(1, 1, 1)}}
	sink := &memSink{}
	svc := newService(gw, sink, &clock{t: time.Unix(1, 0)})
	if err := svc.Run(context.Background(), 5*time.Second, 3); err != nil {
		t.Fatal(err)
	}
	if len(sink.samples) != 3 {
		t.Errorf("got %d samples; want 3", len(sink.samples))
	}
	if gw.logouts == 0 {
		t.Error("Run must log out of the router when it finishes")
	}
}

func TestRun_StopsOnContextCancel(t *testing.T) {
	gw := &fakeGateway{readings: []router.Telemetry{tel(1, 1, 1)}}
	ctx, cancel := context.WithCancel(context.Background())
	svc := monitor.NewService(gw, &memSink{}, "pw", monitor.WithSleep(func(ctx context.Context, d time.Duration) error {
		cancel()
		return ctx.Err()
	}))
	if err := svc.Run(ctx, time.Second, 0); err != nil {
		t.Errorf("cancellation is a normal stop, got %v", err)
	}
}
