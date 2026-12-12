package optimizer

import (
	"context"
	"time"

	"github.com/sosalejandro/archer-opt/internal/ports"
)

// PollEvent is emitted on every watcher cycle so callers (CLI, logger, metrics) can observe runs.
type PollEvent struct {
	RunNumber int
	Timestamp time.Time
	Report    *ports.ReconcileReport
	Err       error
}

// Watcher runs periodic active monitoring and automatic reconciliation against a Reconciler port.
type Watcher struct {
	reconciler ports.Reconciler
	interval   time.Duration
	maxRuns    int // 0 means unlimited until ctx is canceled
	onEvent    func(PollEvent)
}

func NewWatcher(reconciler ports.Reconciler, interval time.Duration, maxRuns int, onEvent func(PollEvent)) *Watcher {
	if interval <= 0 {
		interval = 30 * time.Minute
	}
	return &Watcher{
		reconciler: reconciler,
		interval:   interval,
		maxRuns:    maxRuns,
		onEvent:    onEvent,
	}
}

// Run executes an immediate reconciliation and then polls every interval until ctx is done or maxRuns is reached.
func (w *Watcher) Run(ctx context.Context, optsFn func() (ports.ReconcileOptions, error)) error {
	run := 0
	execOnce := func() bool {
		run++
		opts, err := optsFn()
		var rep *ports.ReconcileReport
		if err == nil {
			rep, err = w.reconciler.Reconcile(ctx, opts)
		}
		if w.onEvent != nil {
			w.onEvent(PollEvent{
				RunNumber: run,
				Timestamp: time.Now(),
				Report:    rep,
				Err:       err,
			})
		}
		return w.maxRuns > 0 && run >= w.maxRuns
	}

	if execOnce() {
		return nil
	}

	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if execOnce() {
				return nil
			}
		}
	}
}
