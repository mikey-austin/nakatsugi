package main

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/mikey-austin/nakatsugi/internal/core"
	"github.com/mikey-austin/nakatsugi/internal/health"
	"github.com/mikey-austin/nakatsugi/internal/ipc"
	"google.golang.org/protobuf/types/known/durationpb"
)

func TestHealthCheckHarness(t *testing.T) {
	addr1, addr2 := net.ParseIP("10.0.0.1"), net.ParseIP("10.0.0.2")
	var table *ipc.Table = &ipc.Table{
		Name:  "t1",
		Id:    1,
		Port:  80,
		Interval: durationpb.New(2 * time.Minute),
		Hosts: []*ipc.Host{{Id: 0, Addr: addr1}, {Id: 1, Addr: addr2}},
		Check: &ipc.Table_HttpCode{
			HttpCode: &ipc.CheckHttpCode{Path: "/", Code: 200}},
	}

	sb := core.NewStateBuilder(0)
	sb.FromSetTableMsg(&ipc.SetTableMessage{Table: table})
	state := sb.State()

	newChecker := func(table *core.Table) (health.Checker, error) {
		return alwaysOk(), nil
	}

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

	initialTime := time.Now()
	now := func() time.Time {
		return initialTime.Add(5 * time.Minute)
	}

	harness, err := newCheckHarness(
		state, now, newChecker, reportChange)
	if err != nil {
		t.Error(err)
	}

	harness.runChecks(context.TODO())

	h1, h2 := state.HostById(0), state.HostById(1)
	eq(t, "h1 status", core.HOST_HEALTHY, h1.Status())
	eq(t, "h2 status", core.HOST_HEALTHY, h2.Status())
}

func eq[C comparable](t *testing.T, what string, expected C, got C) {
	if expected != got {
		t.Errorf("%s mismatch, expected %v but got %v", what, expected, got)
	}
}

type mockChecker struct {
	result *health.CheckResult
}

func (m *mockChecker) CheckHealth(ctx context.Context, addr net.IP) *health.CheckResult {
	return m.result
}

func alwaysOk() health.Checker {
	return &mockChecker{result: health.NewSuccessfulCheckResult()}
}
