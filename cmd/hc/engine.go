package main

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mikey-austin/nakatsugi/internal/core"
	"github.com/mikey-austin/nakatsugi/internal/health"
	"github.com/mikey-austin/nakatsugi/internal/ipc"
)

type engine struct {
	parentConn   *ipc.Conn
	cpConn       *ipc.Conn
	wg           sync.WaitGroup
	stopped      atomic.Bool
	done         chan bool
	hbInterval   time.Duration
	state        atomic.Pointer[core.State]
	harness      atomic.Pointer[checkHarness]
	shutdownHook func()
}

func newEngine(parentFd, cpFd int, shutdownHook func()) *engine {
	return &engine{
		parentConn:   initConn(parentFd),
		cpConn:       initConn(cpFd),
		done:         make(chan bool),
		hbInterval:   5 * time.Second,
		shutdownHook: shutdownHook,
	}
}

func (e *engine) Done() <-chan bool {
	return e.done
}

func (e *engine) Start(ctx context.Context) error {
	stateChangeHandler := core.NewStateChangeHandler(
		func(generation int32, ready bool) {
			e.parentConn.Send(
				ipc.NewConfigReloadReadyMsg(generation, ready))
		},
		func(newState *core.State) {
			harness, err := newCheckHarness(
				newState, time.Now, health.NewChecker, e.reportChange)
			if err != nil {
				slog.Error("error reloading check harness", "err", err)
			}

			e.state.Store(newState)
			e.harness.Store(harness)

			slog.Info("state commited", "gen", newState.Generation())
		})
	parentListener := ipc.NewListener(e.parentConn)
	parentListener.AddHandler(stateChangeHandler.Handle)
	parentListener.AddHandler(e.shutdownHandler)

	go func() {
		slog.Info("starting health check engine")
		e.wg.Go(func() { parentListener.Listen(ctx) })
		e.wg.Go(func() { e.heartBeats(ctx) })
		e.wg.Go(func() { e.healthChecks(ctx) })
		e.wg.Wait()
		slog.Info("closing health check engine")
		e.done <- true
	}()
	return nil
}

func (e *engine) healthChecks(ctx context.Context) {
	for ctx.Err() == nil && !e.stopped.Load() {
		if harness := e.harness.Load(); harness == nil {
			slog.Debug("no harness configured yet")
			sleepWithContext(ctx, e.hbInterval)
		} else {
			harness.runChecks(ctx)
			nextRunIn := harness.durationUntilNextRun()
			slog.Debug("finished check runs", "nextRun", nextRunIn)
			sleepWithContext(ctx, nextRunIn)
		}
	}

	slog.Info("stopping healthchecks...")
}

func (e *engine) heartBeats(ctx context.Context) {
	for ctx.Err() == nil && !e.stopped.Load() {
		heartBeatMsg := ipc.NewHeartBeatMsg()
		slog.Debug("sending heartbeat")
		err := e.parentConn.Send(heartBeatMsg)
		if err != nil {
			slog.Error("error sending heartbeat to parent", "err", err)
		}

		// Block this goroutine until the next heartbeat
		sleepWithContext(ctx, e.hbInterval)
	}

	slog.Info("stopping heartbeats...")
}

func (e *engine) shutdownHandler(ctx context.Context, msg *ipc.IpcMessage) error {
	if msg.GetShutdownMsg() != nil {
		slog.Info("initiating shutdown...")
		e.stopped.Store(true)
		e.shutdownHook()
	}

	return nil
}

func (e *engine) reportChange(host *core.Host, from core.HostStatus, to core.HostStatus) {
	state := host.HostState()
	msg := ipc.NewHostCheckResultMsg(
		host.Id(),
		state.Latency,
		ipc.HostStatus(host.ObserveStatus()),
		state.Success,
		state.Failed,
		state.Unknown,
		state.Total)
	err := e.cpConn.Send(msg)
	if err != nil {
		slog.Error("error reporting host state", "err", err)
	}
}

func initConn(fd int) *ipc.Conn {
	c, err := ipc.NewConnFromFd(fd)
	if err != nil {
		panic(fmt.Errorf("socket at fd (%v) not available: %w", fd, err))
	}
	return c
}

func sleepWithContext(ctx context.Context, d time.Duration) {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-timer.C:
		return
	case <-ctx.Done():
		return
	}
}
