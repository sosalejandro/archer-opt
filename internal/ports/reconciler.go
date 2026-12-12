package ports

import (
	"context"

	"github.com/sosalejandro/archer-opt/internal/domain/router"
	"github.com/sosalejandro/archer-opt/internal/domain/wifi"
)

// ReconcileOptions controls a single reconciliation run (inbound port DTO).
type ReconcileOptions struct {
	Password            string
	Desired             router.DesiredState
	ScanEnabled         bool
	AutoChannel2G       bool
	AutoChannel5G       bool
	MinScoreImprovement float64
	Candidates2G        []int
	Candidates5G        []int
	DryRun              bool
	StatusOnly          bool
}

// ReconcileReport summarizes what happened during a reconciliation run.
type ReconcileReport struct {
	Scan          *wifi.ScanResult
	ScanWarning   string
	CurrentState  *router.State
	Decision2G    *wifi.ChannelDecision
	Decision5G    *wifi.ChannelDecision
	Planned       []router.Change
	Applied       []router.Change
	DryRun        bool
	StatusOnly    bool
}

// Reconciler is the inbound port driven by CLI/watch adapters.
type Reconciler interface {
	Reconcile(ctx context.Context, opts ReconcileOptions) (*ReconcileReport, error)
	ScanOnly(ctx context.Context, candidates2G, candidates5G []int) (*wifi.ScanResult, []wifi.ChannelScore, []wifi.ChannelScore, error)
}
