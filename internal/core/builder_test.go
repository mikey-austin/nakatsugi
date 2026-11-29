package core

import (
	"bytes"
	"net"
	"testing"
	"time"

	"github.com/mikey-austin/nakatsugi/internal/ipc"
	"google.golang.org/protobuf/types/known/durationpb"
)

var setTableMsg *ipc.SetTableMessage = &ipc.SetTableMessage{
	Generation: 11,
	Table: &ipc.Table{
		Name:     "testtable",
		Id:       12,
		Disabled: false,
		Port:     3453,
		Interval: durationpb.New(10 * time.Second),
		Timeout:  durationpb.New(30 * time.Second),
		Hosts: []*ipc.Host{
			{
				Id:     43,
				Addr:   net.ParseIP("10.12.1.1"),
				Retry:  1,
				Parent: 2,
				Prio:   3,
				Ttl:    durationpb.New(62 * time.Second),
			},
		},
	},
}

func TestGenerationMismatch(t *testing.T) {
	sb := NewStateBuilder(33333)
	err := sb.FromSetTableMsg(setTableMsg)
	if err == nil {
		t.Errorf("expected generation mismatch")
	}
}

func TestStateBuilder(t *testing.T) {
	sb := NewStateBuilder(11)
	sb.FromSetTableMsg(setTableMsg)
	state := sb.State()

	eq(t, "generation", 11, state.Generation())
	eq(t, "nHosts", 1, len(state.Hosts()))
	eq(t, "nTables", 1, len(state.Tables()))

	tb := state.TableById(12)
	eq(t, "table.id", 12, tb.Id())
	eq(t, "table.name", "testtable", tb.Name())
	eq(t, "table.port", 3453, tb.Port())
	eq(t, "table.interval", time.Duration(10*time.Second), tb.Interval())
	eq(t, "table.timeout", time.Duration(30*time.Second), tb.Timeout())
	eq(t, "table.disabled", false, tb.Disabled())

	h := state.HostById(43)
	eq(t, "host.id", 43, h.Id())
	eq(t, "host.addr", net.ParseIP("10.12.1.1"), h.Addr())
	eq(t, "host.retry", 1, h.Retry())
	eq(t, "host.parent", 2, h.Parent())
	eq(t, "host.prio", 3, h.Prio())
	eq(t, "host.ttl", time.Duration(62*time.Second), h.Ttl())
}

func eq(t *testing.T, v string, a any, b any) {
	ab, ip1 := a.(net.IP)
	bb, ip2 := b.(net.IP)
	if ip1 && ip2 {
		if !bytes.Equal(ab, bb) {
			t.Errorf("%s mismatch, expected %v, got %v", v, a, b)
		}
		return
	}

	if a != b {
		t.Errorf("%s mismatch, expected %v, got %v", v, a, b)
	}
}
