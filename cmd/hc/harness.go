package main

import (
	"context"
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
	}, nil
}

// Find the minimum time between now and the next host
// check we need to run.
func (h *checkHarness) checkAfter() time.Time {
	closestCheck := h.now().Add(1 * time.Minute)
	for _, host := range h.state.Hosts() {
		if closestCheck.Compare(host.CheckAfter()) > 0 {
			closestCheck = host.CheckAfter()
		}
	}
	return closestCheck
}

// Run all table checks concurrently
func (h *checkHarness) runChecks(ctx context.Context) {
	var wg sync.WaitGroup
	for tid, checker := range h.checkers {
		table := h.state.TableById(tid)
		if !table.Disabled() {
			wg.Go(func() { h.runTableChecks(ctx, table, checker) })
		}
	}
	wg.Wait()
}

// Run each host check within each table concurrently
func (h *checkHarness) runTableChecks(ctx context.Context, table *core.Table, checker health.Checker) {
	var wg sync.WaitGroup
	at := h.now()
	for _, host := range table.Hosts() {
		if host.IsCheckDue(at) {
			wg.Go(func() { h.runHostCheck(ctx, host, checker) })
		}
	}
	wg.Wait()
}

func (h *checkHarness) runHostCheck(ctx context.Context, host *core.Host, checker health.Checker) {
	from := host.Status()

	start := h.now()
	result := checker.CheckHealth(ctx, host.Addr())
	duration := h.now().Sub(start)

	switch {
	case result.IsHealthy():
		host.AddSuccess(duration)
	case result.IsTimedOut() || result.Error() != nil:
		host.AddFailure(duration)
	case result.IsUnknown():
		host.AddUnknown(duration)
	}

	to := host.Status()
	if to != from {
		h.reportChange(host, from, to)
	}
}
