package optimizer

import (
	"context"
	"fmt"

	"github.com/sosalejandro/archer-opt/internal/domain/router"
	"github.com/sosalejandro/archer-opt/internal/domain/wifi"
	"github.com/sosalejandro/archer-opt/internal/ports"
)

// Service is the application use case orchestrating spectrum analysis and router reconciliation.
type Service struct {
	gateway ports.RouterGateway
	scanner ports.WiFiScanner
}

var _ ports.Reconciler = (*Service)(nil)

func NewService(gateway ports.RouterGateway, scanner ports.WiFiScanner) *Service {
	return &Service{
		gateway: gateway,
		scanner: scanner,
	}
}

func (s *Service) ScanOnly(ctx context.Context, candidates2G, candidates5G []int) (*wifi.ScanResult, []wifi.ChannelScore, []wifi.ChannelScore, error) {
	if s.scanner == nil {
		return nil, nil, nil, fmt.Errorf("wifi scanner adapter is not configured")
	}
	scan, err := s.scanner.Scan(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	s2 := wifi.Score2G(scan.Neighbors, candidates2G)
	s5 := wifi.Score5G(scan.Neighbors, candidates5G)
	return scan, s2, s5, nil
}

func (s *Service) Reconcile(ctx context.Context, opts ports.ReconcileOptions) (*ports.ReconcileReport, error) {
	report := &ports.ReconcileReport{
		DryRun:     opts.DryRun,
		StatusOnly: opts.StatusOnly,
	}

	if opts.ScanEnabled && s.scanner != nil {
		scan, err := s.scanner.Scan(ctx)
		if err != nil {
			report.ScanWarning = fmt.Sprintf("wifi scan failed (%v); falling back to static YAML channels", err)
		} else {
			report.Scan = scan
		}
	}

	if err := s.gateway.Login(ctx, opts.Password); err != nil {
		return report, fmt.Errorf("router login: %w", err)
	}
	defer s.gateway.Logout(ctx)

	cur, err := s.gateway.ReadState(ctx)
	if err != nil {
		return report, fmt.Errorf("router read state: %w", err)
	}
	report.CurrentState = cur

	if opts.StatusOnly {
		return report, nil
	}

	desired := opts.Desired

	if report.Scan != nil && opts.AutoChannel2G {
		neighbors2G := report.Scan.Neighbors
		if report.Scan.Current == nil || report.Scan.Current.Band != wifi.Band2G {
			neighbors2G = wifi.ExcludeOwnRadio(neighbors2G, wifi.Band2G, cur.WiFi2G.Channel)
		}
		scores2G := wifi.Score2G(neighbors2G, opts.Candidates2G)
		dec := wifi.PickChannel(wifi.Band2G, scores2G, cur.WiFi2G.Channel, opts.MinScoreImprovement)
		report.Decision2G = &dec
		desired.WiFi2G.Channel = dec.ChosenChannel
	}

	if report.Scan != nil && opts.AutoChannel5G {
		neighbors5G := report.Scan.Neighbors
		if report.Scan.Current == nil || report.Scan.Current.Band != wifi.Band5G {
			neighbors5G = wifi.ExcludeOwnRadio(neighbors5G, wifi.Band5G, cur.WiFi5G.Channel)
		}
		scores5G := wifi.Score5G(neighbors5G, opts.Candidates5G)
		dec := wifi.PickChannel(wifi.Band5G, scores5G, cur.WiFi5G.Channel, opts.MinScoreImprovement)
		report.Decision5G = &dec
		desired.WiFi5G.Channel = dec.ChosenChannel
	}

	changes := router.PlanChanges(*cur, desired)
	report.Planned = changes

	if opts.DryRun || len(changes) == 0 {
		return report, nil
	}

	for _, ch := range changes {
		if err := s.gateway.ApplyChange(ctx, ch); err != nil {
			return report, fmt.Errorf("applying %s: %w", ch.Description, err)
		}
		report.Applied = append(report.Applied, ch)
	}

	return report, nil
}
