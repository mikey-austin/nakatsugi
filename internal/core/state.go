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

	// Mutable state
	counters atomic.Value
}

func (h *Host) Id() int            { return h.id }
func (h *Host) Addr() net.IP       { return h.addr }
func (h *Host) Retry() int         { return h.retry }
func (h *Host) Parent() int        { return h.parent }
func (h *Host) Prio() int          { return h.prio }
func (h *Host) Ttl() time.Duration { return h.ttl }
func (h *Host) Counters() HostCounters {
	return h.counters.Load().(HostCounters)
}

func (h *Host) AddSuccess() {
	c := h.Counters()
	c.Success++
	c.Total++
	h.counters.Store(c)
}

func (h *Host) AddFailure() {
	c := h.Counters()
	c.Failed++
	c.Total++
	h.counters.Store(c)
}

func (h *Host) AddUnknown() {
	c := h.Counters()
	c.Unknown++
	c.Total++
	h.counters.Store(c)
}

type HostCounters struct {
	Success int
	Failed  int
	Unknown int
	Total   int
}
