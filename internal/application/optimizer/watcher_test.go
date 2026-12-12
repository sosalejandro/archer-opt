package optimizer_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sosalejandro/archer-opt/internal/application/optimizer"
	"github.com/sosalejandro/archer-opt/internal/domain/wifi"
	"github.com/sosalejandro/archer-opt/internal/ports"
)

type stubReconciler struct {
	calls atomic.Int32
	fail  func(call int32) error
}

func (s *stubReconciler) Reconcile(_ context.Context, _ ports.ReconcileOptions) (*ports.ReconcileReport, error) {
	n := s.calls.Add(1)
	if s.fail != nil {
		if err := s.fail(n); err != nil {
			return nil, err
		}
	}
	return &ports.ReconcileReport{}, nil
}

func (s *stubReconciler) ScanOnly(_ context.Context, _, _ []int) (*wifi.ScanResult, []wifi.ChannelScore, []wifi.ChannelScore, error) {
	return nil, nil, nil, nil
}

func TestWatcher_PollsPeriodicallyAndSurvivesTransientErrors(t *testing.T) {
	rec := &stubReconciler{
		fail: func(call int32) error {
			if call == 2 {
				return errors.New("temporary router timeout")
			}
			return nil
		},
	}

	var events []optimizer.PollEvent
	w := optimizer.NewWatcher(rec, 10*time.Millisecond, 3, func(ev optimizer.PollEvent) {
		events = append(events, ev)
	})

	err := w.Run(context.Background(), func() (ports.ReconcileOptions, error) {
		return ports.ReconcileOptions{}, nil
	})
	if err != nil {
		t.Fatalf("expected nil on maxRuns completion, got %v", err)
	}
	if len(events) != 3 {
		t.Fatalf("expected 3 poll events, got %d", len(events))
	}
	if events[0].Err != nil || events[1].Err == nil || events[2].Err != nil {
		t.Errorf("expected error only on run 2, got errs: [1]=%v [2]=%v [3]=%v", events[0].Err, events[1].Err, events[2].Err)
	}
}

func TestWatcher_StopsGracefullyOnContextCancel(t *testing.T) {
	rec := &stubReconciler{}
	ctx, cancel := context.WithCancel(context.Background())

	w := optimizer.NewWatcher(rec, 5*time.Millisecond, 0, func(ev optimizer.PollEvent) {
		if ev.RunNumber >= 2 {
			cancel()
		}
	})

	err := w.Run(ctx, func() (ports.ReconcileOptions, error) {
		return ports.ReconcileOptions{}, nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if rec.calls.Load() < 2 {
		t.Errorf("expected at least 2 calls before cancel, got %d", rec.calls.Load())
	}
}
