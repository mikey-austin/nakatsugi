package core

import (
	"fmt"
	"sync/atomic"
	"time"

	"github.com/mikey-austin/nakatsugi/internal/ipc"
)

type StateBuilder struct {
	state *State
}

func NewStateBuilder(generation int) *StateBuilder {
	return &StateBuilder{
		state: &State{
			generation: generation,
			tables:     make(map[int]*Table),
			hosts:      make(map[int]*Host),
		},
	}
}

func (sb *StateBuilder) Generation() int {
	if sb != nil {
		return sb.state.generation
	}
	return 0
}

func (sb *StateBuilder) FromSetTableMsg(msg *ipc.SetTableMessage) error {
	if msg.Generation != int32(sb.state.generation) {
		return fmt.Errorf(
			"generation mismatch, expected %d, got %d",
			sb.state.generation,
			msg.Generation)
	}

	mt := msg.GetTable()
	t := Table{
		name:     mt.Name,
		id:       int(mt.Id),
		disabled: atomic.Bool{},
		port:     int(mt.Port),
		interval: mt.Interval.AsDuration(),
		timeout:  mt.Timeout.AsDuration(),
		hosts:    make([]*Host, len(mt.Hosts)),
	}
	t.disabled.Store(mt.Disabled)
	sb.state.tables[t.id] = &t

	for i, mh := range mt.Hosts {
		t.hosts[i] = &Host{
			id:     int(mh.Id),
			addr:   mh.Addr,
			table:  &t,
			retry:  int(mh.Retry),
			parent: int(mh.Parent),
			prio:   int(mh.Prio),
			ttl:    mh.Ttl.AsDuration(),
			state:  atomic.Value{},
		}

		t.hosts[i].state.Store(&HostState{
			nextCheckAt: time.Now().Add(t.interval),
		})
		sb.state.hosts[t.hosts[i].id] = t.hosts[i]
	}

	// Now the check creation
	switch {
	case mt.GetHttpCode() != nil:
		mc := mt.GetHttpCode()
		t.check = &CheckHttpCode{
			path:     mc.Path,
			hostname: mc.Hostname,
			https:    mc.Https,
			code:     mc.Code,
		}
	case mt.GetHttpDigest() != nil:
		md := mt.GetHttpDigest()
		t.check = &CheckHttpDigest{
			path:     md.Path,
			hostname: md.Hostname,
			https:    md.Https,
			digest:   md.Digest,
		}
	}

	return nil
}

func (sb *StateBuilder) State() *State {
	return sb.state
}
