package main

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/mikey-austin/nakatsugi/internal/core"
	"github.com/mikey-austin/nakatsugi/internal/health"
)

type checkHarness struct {
	checkers     map[int]health.Checker
	state        *core.State
	now          func() time.Time
	reportChange func(host *core.Host, from core.HostStatus, to core.HostStatus)
	logger       *slog.Logger
}

func newCheckHarness(
	s *core.State,
	now func() time.Time,
	newChecker func(*core.Table) (health.Checker, error),
	reportChange func(*core.Host, core.HostStatus, core.HostStatus)) (*checkHarness, error) {
	checkers := make(map[int]health.Checker)
	for _, t := range s.Tables() {
		checker, err := newChecker(t)
		if err != nil {
			return nil, err
		}
		checkers[t.Id()] = checker
	}

	return &checkHarness{
		checkers:     checkers,
		state:        s,
		now:          now,
		reportChange: reportChange,
		logger:       slog.Default().With("component", "hc-harness"),
	}, nil
}

// Find the minimum time between now and the next host
// check we need to run.
func (h *checkHarness) nextCheckAt() time.Time {
	earliestCheck := h.now().Add(1 * time.Minute)
	for _, host := range h.state.Hosts() {
		if earliestCheck.Compare(host.NextCheckAt()) > 0 {
			earliestCheck = host.NextCheckAt()
		}
	}
	return earliestCheck
}

func (h *checkHarness) durationUntilNextRun() time.Duration {
	return h.nextCheckAt().Sub(h.now())
}

// Run all table checks concurrently
func (h *checkHarness) runChecks(ctx context.Context) {
	var wg sync.WaitGroup
	for tid, checker := range h.checkers {
		table := h.state.TableById(tid)
		if !table.Disabled() {
			h.logger.Debug("running table checks",
				"table", table.Name(),
				"tid", table.Id())
			wg.Go(func() { h.runTableChecks(ctx, table, checker) })
		}
	}
	wg.Wait()
}

// Run each host check within each table concurrently
func (h *checkHarness) runTableChecks(ctx context.Context, table *core.Table, checker health.Checker) {
	var wg sync.WaitGroup
	now := h.now()
	for _, host := range table.Hosts() {
		if host.IsCheckDue(now) {
			h.logger.Debug("host check due",
				"host", host.Addr(),
				"hid", host.Id(),
				"at", now)
			wg.Go(func() { h.runHostCheck(ctx, host, checker) })
		} else {
			h.logger.Debug("host NOT due yet",
				"host", host.Addr(),
				"hid", host.Id(),
				"at", now,
				"remaining", host.NextCheckAt().Sub(now))
		}
	}
	wg.Wait()
}

func (h *checkHarness) runHostCheck(ctx context.Context, host *core.Host, checker health.Checker) {
	from := host.ObserveStatus()
	start := h.now()
	result := checker.CheckHealth(ctx, host.Addr())
	duration := h.now().Sub(start)

	switch {
	case result.IsHealthy():
		host.AddSuccess(duration, h.now())
	case result.IsTimedOut() || result.Error() != nil:
		host.AddFailure(duration, h.now())
	case result.IsUnknown():
		host.AddUnknown(duration, h.now())
	}

	to := host.ObserveStatus()
	if to != from {
		h.logger.Info("host status change",
			"host", host.Addr(),
			"hid", host.Id(),
			"duration", duration,
			"from", from,
			"to", to)
		h.reportChange(host, from, to)
	}
}
