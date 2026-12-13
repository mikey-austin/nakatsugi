package core

import (
	"net"
	"sync/atomic"
	"time"
)

type State struct {
	generation int
	tables     map[int]*Table
	hosts      map[int]*Host
}

func (s *State) Generation() int {
	return s.generation
}

func (s *State) Hosts() []*Host {
	allHosts := make([]*Host, len(s.hosts))
	i := 0
	for _, h := range s.hosts {
		allHosts[i] = h
		i++
	}
	return allHosts
}

func (s *State) Tables() []*Table {
	allTables := make([]*Table, len(s.tables))
	i := 0
	for _, t := range s.tables {
		allTables[i] = t
		i++
	}
	return allTables
}

func (s *State) HostById(id int) *Host {
	return s.hosts[id]
}

func (s *State) TableById(id int) *Table {
	return s.tables[id]
}

type Table struct {
	id       int
	name     string
	port     int
	interval time.Duration
	timeout  time.Duration
	hosts    []*Host
	check    Check

	// Mutable state
	disabled atomic.Bool
}

func (t *Table) Id() int                 { return t.id }
func (t *Table) Name() string            { return t.name }
func (t *Table) Port() int               { return t.port }
func (t *Table) Interval() time.Duration { return t.interval }
func (t *Table) Timeout() time.Duration  { return t.timeout }
func (t *Table) Disabled() bool          { return t.disabled.Load() }
func (t *Table) Hosts() []*Host          { return t.hosts }
func (t *Table) Check() Check            { return t.check }

type Host struct {
	id     int
	addr   net.IP
	retry  int
	parent int
	prio   int
	ttl    time.Duration
	state  atomic.Value
	table  *Table
}

func (h *Host) Id() int                { return h.id }
func (h *Host) Addr() net.IP           { return h.addr }
func (h *Host) Retry() int             { return h.retry }
func (h *Host) Parent() int            { return h.parent }
func (h *Host) Prio() int              { return h.prio }
func (h *Host) Ttl() time.Duration     { return h.ttl }
func (h *Host) NextCheckAt() time.Time { return h.hostState().nextCheckAt }
func (h *Host) HostState() HostState   { return *h.hostState() }

func (h *Host) IsCheckDue(at time.Time) bool {
	return h.hostState().nextCheckAt.Compare(at) < 0
}

func (h *Host) SetLastStatus(status HostStatus) {
	hs := h.hostState()
	hs.LastStatus = status
	h.state.Store(hs)
}

func (h *Host) LastStatus() HostStatus {
	return h.hostState().LastStatus
}

func (h *Host) ObserveStatus() HostStatus {
	hs := h.hostState()
	if hs.consecutiveErrors == 0 && hs.Total > 0 {
		return HOST_HEALTHY
	} else if hs.consecutiveErrors > h.retry {
		return HOST_FAILED
	} else if hs.consecutiveErrors > 0 {
		return HOST_DEGRADED
	}

	return HOST_UNKNOWN
}

func (h *Host) AddSuccess(d time.Duration, at time.Time) {
	hs := h.hostState()
	hs.Latency = d
	hs.consecutiveErrors = 0
	hs.Success++
	hs.Total++
	hs.nextCheckAt = at.Add(h.table.interval)
	h.state.Store(hs)
}

func (h *Host) AddFailure(d time.Duration, at time.Time) {
	hs := h.hostState()
	hs.Latency = d
	hs.consecutiveErrors++
	hs.Failed++
	hs.Total++
	hs.nextCheckAt = at.Add(h.table.interval)
	h.state.Store(hs)
}

func (h *Host) AddUnknown(d time.Duration, at time.Time) {
	hs := h.hostState()
	hs.Latency = d
	hs.Unknown++
	hs.Total++
	hs.nextCheckAt = at.Add(h.table.interval)
	h.state.Store(hs)
}

func (h *Host) hostState() *HostState {
	return h.state.Load().(*HostState)
}

type HostStatus int

func (hs HostStatus) String() string {
	switch hs {
	case HOST_HEALTHY:
		return "HOST_HEALTHY"
	case HOST_DEGRADED:
		return "HOST_DEGRADED"
	case HOST_FAILED:
		return "HOST_FAILED"
	default:
		return "HOST_UNKNOWN"
	}
}

// Make sure the order matches HostStatus in ipc proto definition
const (
	HOST_HEALTHY HostStatus = iota
	HOST_DEGRADED
	HOST_FAILED
	HOST_UNKNOWN
)

type HostState struct {
	nextCheckAt       time.Time
	consecutiveErrors int
	LastStatus        HostStatus
	Latency           time.Duration
	Success           int
	Failed            int
	Unknown           int
	Total             int
}
