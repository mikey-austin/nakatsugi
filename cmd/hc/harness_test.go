package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"testing"
	"time"

	"github.com/mikey-austin/nakatsugi/internal/core"
	"github.com/mikey-austin/nakatsugi/internal/health"
	"github.com/mikey-austin/nakatsugi/internal/ipc"
	"google.golang.org/protobuf/types/known/durationpb"
)

func TestHealthCheckHarness(t *testing.T) {
	slog.SetLogLoggerLevel(slog.LevelDebug)

	addr1, addr2 := net.ParseIP("10.0.0.1"), net.ParseIP("10.0.0.2")
	var table *ipc.Table = &ipc.Table{
		Name:     "t1",
		Id:       1,
		Port:     80,
		Interval: durationpb.New(1 * time.Minute),
		Hosts: []*ipc.Host{
			{Id: 0, Addr: addr1, Retry: 1},
			{Id: 1, Addr: addr2}},
		Check: &ipc.Table_HttpCode{
			HttpCode: &ipc.CheckHttpCode{Path: "/", Code: 200}},
	}

	sb := core.NewStateBuilder(0)
	sb.FromSetTableMsg(&ipc.SetTableMessage{Table: table})
	state := sb.State()

	var reported struct {
		host *core.Host
		from core.HostStatus
		to   core.HostStatus
	}
	reportChange := func(host *core.Host, from core.HostStatus, to core.HostStatus) {
		reported.host = host
		reported.from = from
		reported.to = to
	}

	currTime := time.Now()
	now := func() time.Time {
		currTime = currTime.Add(2 * time.Minute)
		return currTime
	}

	// Fail artificially for the first 2 checks
	newChecker := func(table *core.Table) (health.Checker, error) {
		return okAfter(2), nil
	}

	harness, err := newCheckHarness(
		state, now, newChecker, reportChange)
	if err != nil {
		t.Error(err)
	}

	// First check run
	harness.runChecks(context.TODO())

	h1, h2 := state.HostById(0), state.HostById(1)
	eq(t, "run[0]: h1 status", core.HOST_DEGRADED, h1.Status())
	eq(t, "run[0]: h2 status", core.HOST_FAILED, h2.Status())

	hs1, hs2 := h1.HostState(), h2.HostState()
	eq(t, "run[0]: h1 total", 1, hs1.Total)
	eq(t, "run[0]: h2 total", 1, hs2.Total)
	eq(t, "run[0]: h1 failed", 1, hs1.Failed)
	eq(t, "run[0]: h2 failed", 1, hs2.Failed)
	eq(t, "run[0]: h1 success", 0, hs1.Success)
	eq(t, "run[0]: h2 success", 0, hs2.Success)

	// Second check run
	harness.runChecks(context.TODO())

	h1, h2 = state.HostById(0), state.HostById(1)
	eq(t, "run[1]: h1 status", core.HOST_HEALTHY, h1.Status())
	eq(t, "run[1]: h2 status", core.HOST_HEALTHY, h2.Status())

	hs1, hs2 = h1.HostState(), h2.HostState()
	eq(t, "run[1]: h1 total", 2, hs1.Total)
	eq(t, "run[1]: h2 total", 2, hs2.Total)
	eq(t, "run[1]: h1 failed", 1, hs1.Failed)
	eq(t, "run[1]: h2 failed", 1, hs2.Failed)
	eq(t, "run[1]: h1 success", 1, hs1.Success)
	eq(t, "run[1]: h2 success", 1, hs2.Success)
}

func eq[C comparable](t *testing.T, what string, expected C, got C) {
	if expected != got {
		t.Errorf("%s mismatch, expected %v but got %v", what, expected, got)
	}
}

type mockChecker struct {
	result   *health.CheckResult
	failures int
}

func (m *mockChecker) CheckHealth(ctx context.Context, addr net.IP) *health.CheckResult {
	if m.failures > 0 {
		m.failures--
		return health.NewErrorCheckResult(
			fmt.Errorf("error simulation, %d left", m.failures))
	}
	return m.result
}

func okAfter(failures int) health.Checker {
	return &mockChecker{result: health.NewSuccessfulCheckResult(), failures: failures}
}
