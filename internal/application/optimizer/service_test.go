package optimizer_test

import (
	"context"
	"errors"
	"testing"

	"github.com/sosalejandro/archer-opt/internal/application/optimizer"
	"github.com/sosalejandro/archer-opt/internal/domain/router"
	"github.com/sosalejandro/archer-opt/internal/domain/wifi"
	"github.com/sosalejandro/archer-opt/internal/ports"
)

type fakeGateway struct {
	state      *router.State
	loginErr   error
	applyErr   error
	applied    []router.Change
	loggedIn   bool
	loggedOut  bool
}

func (f *fakeGateway) Login(_ context.Context, _ string) error {
	if f.loginErr != nil {
		return f.loginErr
	}
	f.loggedIn = true
	return nil
}

func (f *fakeGateway) Logout(_ context.Context) { f.loggedOut = true }

func (f *fakeGateway) ReadState(_ context.Context) (*router.State, error) {
	return f.state, nil
}

func (f *fakeGateway) ApplyChange(_ context.Context, ch router.Change) error {
	if f.applyErr != nil {
		return f.applyErr
	}
	f.applied = append(f.applied, ch)
	return nil
}

type fakeScanner struct {
	res *wifi.ScanResult
	err error
}

func (f *fakeScanner) Scan(_ context.Context) (*wifi.ScanResult, error) {
	return f.res, f.err
}

func sampleState() *router.State {
	return &router.State{
		Model:       "Archer C64 v1.0",
		WANLinkMode: router.Link100MF,
		WiFi2G: router.WLANConfig{
			Enabled: true, Channel: 6, Width: router.Width20MHz, Mode: router.Mode2GGN, TxPower: router.PowerHigh, AirtimeFairness: true,
		},
		WiFi5G: router.WLANConfig{
			Enabled: true, Channel: 44, Width: router.Width80MHz, Mode: router.Mode5GNAC, TxPower: router.PowerHigh, MUMIMO: true, AirtimeFairness: true,
		},
		DHCP:    router.DHCPConfig{LeaseMinutes: 1440, DNSPrimary: "8.8.8.8", DNSSecondary: "1.1.1.1"},
		Network: router.NetworkConfig{IGMPSnooping: true, HWNAT: true, QoSEnabled: false},
	}
}

func sampleOpts(st *router.State) ports.ReconcileOptions {
	return ports.ReconcileOptions{
		Password: "secret",
		Desired: router.DesiredState{
			WiFi2G:  st.WiFi2G,
			WiFi5G:  st.WiFi5G,
			DHCP:    st.DHCP,
			Network: st.Network,
		},
		ScanEnabled:         true,
		AutoChannel2G:       true,
		AutoChannel5G:       true,
		MinScoreImprovement: 2.0,
		Candidates2G:        []int{1, 6, 11},
		Candidates5G:        []int{36, 44, 149, 157},
	}
}

func TestReconcile_SwitchesCongestedChannelsDynamically(t *testing.T) {
	st := sampleState()
	gw := &fakeGateway{state: st}
	sc := &fakeScanner{
		res: &wifi.ScanResult{
			Current: &wifi.Network{Band: wifi.Band5G, Channel: 44, Width: 80, Signal: -48, Current: true},
			Neighbors: []wifi.Network{
				// Heavy congestion around 2.4G ch 6 & 7 -> should switch to ch 1 or 11
				{Band: wifi.Band2G, Channel: 6, Width: 20, Signal: -55}, // own radio (excluded)
				{Band: wifi.Band2G, Channel: 6, Width: 20, Signal: -58},
				{Band: wifi.Band2G, Channel: 7, Width: 20, Signal: -60},
				// Heavy congestion on 5G ch 44 -> should switch to ch 149 or 157
				{Band: wifi.Band5G, Channel: 44, Width: 80, Signal: -60},
			},
		},
	}

	svc := optimizer.NewService(gw, sc)
	rep, err := svc.Reconcile(context.Background(), sampleOpts(st))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !gw.loggedIn || !gw.loggedOut {
		t.Errorf("expected login and deferred logout, got loggedIn=%v loggedOut=%v", gw.loggedIn, gw.loggedOut)
	}
	if len(rep.Applied) != 2 {
		t.Fatalf("expected 2 applied changes (2.4G + 5G), got %d: %+v", len(rep.Applied), rep.Applied)
	}
	if rep.Applied[0].Kind != router.ChangeWiFi2G || rep.Applied[0].WLAN.Channel != 1 {
		t.Errorf("expected 2.4G switch to ch 1, got %+v", rep.Applied[0])
	}
	if rep.Applied[1].Kind != router.ChangeWiFi5G || (rep.Applied[1].WLAN.Channel != 149 && rep.Applied[1].WLAN.Channel != 157) {
		t.Errorf("expected 5G switch to ch 149/157, got %+v", rep.Applied[1])
	}
}

func TestReconcile_DryRunPlansWithoutApplying(t *testing.T) {
	st := sampleState()
	gw := &fakeGateway{state: st}
	opts := sampleOpts(st)
	opts.ScanEnabled = false
	opts.DryRun = true
	opts.Desired.DHCP.LeaseMinutes = 720

	svc := optimizer.NewService(gw, nil)
	rep, err := svc.Reconcile(context.Background(), opts)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(rep.Planned) != 1 {
		t.Fatalf("expected 1 planned change, got %d", len(rep.Planned))
	}
	if len(rep.Applied) != 0 || len(gw.applied) != 0 {
		t.Errorf("dry-run must not apply changes, got applied=%d", len(gw.applied))
	}
}

func TestReconcile_ScannerFailureFallsBackToYAML(t *testing.T) {
	st := sampleState()
	gw := &fakeGateway{state: st}
	sc := &fakeScanner{err: errors.New("airport unavailable")}
	opts := sampleOpts(st)
	opts.Desired.WiFi2G.Channel = 11 // static YAML fallback

	svc := optimizer.NewService(gw, sc)
	rep, err := svc.Reconcile(context.Background(), opts)
	if err != nil {
		t.Fatalf("scanner error should degrade gracefully, got: %v", err)
	}
	if rep.ScanWarning == "" {
		t.Error("expected ScanWarning to be populated")
	}
	if len(rep.Applied) != 1 || rep.Applied[0].WLAN.Channel != 11 {
		t.Errorf("expected fallback to static YAML channel 11, got %+v", rep.Applied)
	}
}
