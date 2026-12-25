package main

import (
	"context"
	"log/slog"
	"os/exec"

	"github.com/mikey-austin/nakatsugi/internal/ipc"
)

type ManagedProc interface {
	Name() string
	Send(*ipc.IpcMessage) error
	Start(context.Context) error
	Wait() error
	Stop()
}

type child struct {
	cmdFactory func(context.Context) *exec.Cmd
	name       string
	cmd        *exec.Cmd
	conn       *ipc.Conn
}

func NewChild(name string, conn *ipc.Conn, cmdFactory func(context.Context) *exec.Cmd) *child {
	return &child{
		name:       name,
		cmdFactory: cmdFactory,
		conn:       conn,
	}
}

func (c *child) Name() string {
	return c.name
}

func (c *child) Send(msg *ipc.IpcMessage) error {
	return c.conn.Send(msg)
}

func (c *child) Start(ctx context.Context) error {
	c.cmd = c.cmdFactory(ctx)
	return c.cmd.Start()
}

func (c *child) Wait() error {
	if c.cmd != nil {
		return c.cmd.Wait()
	}
	return nil
}

func (c *child) Stop() {
	c.conn.Close()
	c.cmd.Cancel()
}

type ProcManager struct {
	children map[string]ManagedProc
}

type procResult struct {
	name string
	err  error
}

func NewProcManager() *ProcManager {
	return &ProcManager{
		children: make(map[string]ManagedProc),
	}
}

func (pm *ProcManager) Broadcast(msg *ipc.IpcMessage) {
	for name, c := range pm.children {
		err := c.Send(msg)
		if err != nil {
			slog.Error("error sending msg to child",
			"child", name, "err", err, "msg", msg)
		}
	}
}

func (pm *ProcManager) Manage(p ManagedProc) {
	pm.children[p.Name()] = p
}

func (pm *ProcManager) StopAll() {
	for _, c := range pm.children {
		c.Send(ipc.NewShutdownMsg())
		c.Stop()
	}
}

func (pm *ProcManager) StartAll(ctx context.Context) (<-chan struct{}, error) {
	var started []ManagedProc
	var err error
	for _, p := range pm.children {
		err = p.Start(ctx)
		if err != nil {
			break
		}
		started = append(started, p)
	}

	if err != nil {
		for _, p := range started {
			p.Stop()
		}
		return nil, err
	}

	// Now wait for all procs now that they all started cleanly
	completion := make(chan procResult, len(started))
	for _, p := range started {
		go func() {
			err := p.Wait()
			completion <- procResult{name: p.Name(), err: err}
		}()
	}

	// Send a completion signal once all procs complete
	done := make(chan struct{})
	go func() {
		nProcs := len(started)
		for nProcs > 0 {
			r := <-completion
			if r.err != nil {
				slog.Error("process errored out", "child", r.name, "err", r.err)
			} else {
				slog.Debug("process exited", "child", r.name)
			}
			nProcs--
		}
		slog.Debug("all processes exited")
		close(done)
	}()

	return done, nil
}
