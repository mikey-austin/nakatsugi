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
	staged       atomic.Pointer[core.StateBuilder]
	harness      atomic.Pointer[checkHarness]
	shutdownHook func()
}

func newEngine(parentFd, cpFd int, shutdownHook func()) *engine {
	return &engine{
		parentConn:   initConn(parentFd),
		// TODO
		//cpConn:       initConn(cpFd),
		done:         make(chan bool),
		hbInterval:   5 * time.Second,
		shutdownHook: shutdownHook,
	}
}

func (e *engine) Done() <-chan bool {
	return e.done
}

func (e *engine) Start(ctx context.Context) error {
	go func() {
		slog.Info("starting health check engine")
		e.wg.Go(func() { e.listenOnParentConn(ctx) })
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

func (e *engine) listenOnParentConn(ctx context.Context) {
	for ctx.Err() == nil && !e.stopped.Load() {
		slog.Info("checking for new parent messages...")

		var msg ipc.IpcMessage
		_, err := e.parentConn.RecvWithContext(ctx, &msg)
		if err != nil {
			slog.Error("error reading from parent conn", "err", err)
			return
		}

		err = e.handleMsg(ctx, &msg)
		if err != nil {
			slog.Error("error processing parent message", "err", err)
			e.initiateShutdown()
		}
	}
}

func (e *engine) handleMsg(_ context.Context, msg *ipc.IpcMessage) error {
	switch {
	case msg.GetShutdownMsg() != nil:
		slog.Info("received shutdown message from parent")
		e.initiateShutdown()
	case msg.GetStartConfigReloadMsg() != nil:
		state := e.state.Load()
		staged := e.staged.Load()
		nextGen := msg.GetStartConfigReloadMsg().Generation
		if staged != nil {
			slog.Warn("config reload already staged", "gen", staged.State().Generation())
		} else if state != nil && int(nextGen) != (state.Generation()+1) {
			slog.Warn("proposed generation not sequential",
				"gen", state.Generation(),
				"proposed", nextGen)
		} else {
			slog.Info("staged config reload", "gen", nextGen)
			e.staged.Store(core.NewStateBuilder(int(nextGen)))
		}
	case msg.GetSetTableMsg() != nil:
		staged := e.staged.Load()
		if staged == nil {
			slog.Warn("unexpected set table message")
		} else {
			err := staged.FromSetTableMsg(msg.GetSetTableMsg())
			if err != nil {
				slog.Warn("error processing set table message", "err", err)
			}
		}
	case msg.GetPrepareConfigReloadMsg() != nil:
		staged := e.staged.Load()
		if staged == nil {
			slog.Warn("unexpected prepare config reload message")
		} else {
			nextGen := msg.GetPrepareConfigReloadMsg().Generation
			if staged.State().Generation() == int(nextGen) {
				e.sendConfigReloadReady(nextGen, true)
			} else {
				e.sendConfigReloadReady(nextGen, false)
			}
		}
	case msg.GetAbortConfigReloadMsg() != nil:
		e.staged.Store(nil)
		slog.Info("aborting staged config reload")
	case msg.GetCommitConfigReloadMsg() != nil:
		staged := e.staged.Load()
		nextGen := msg.GetCommitConfigReloadMsg().Generation
		if staged == nil || nextGen != int32(staged.State().Generation()) {
			slog.Warn("unexpected commit config reload message")
		} else {
			err := e.commitStagedState()
			if err != nil {
				return err
			}
		}
	default:
		slog.Debug("received parent message", "msg", msg)
	}

	return nil
}

func (e *engine) initiateShutdown() {
	slog.Info("initiating shutdown...")
	e.stopped.Store(true)
	e.shutdownHook()
}

func (e *engine) commitStagedState() error {
	nextState := e.staged.Swap(nil).State()
	harness, err := newCheckHarness(
		nextState, time.Now, health.NewChecker, e.reportChange)
	if err != nil {
		return err
	}

	e.state.Store(nextState)
	e.harness.Store(harness)

	slog.Info("state commited", "gen", nextState.Generation())
	return nil
}

func (e *engine) reportChange(host *core.Host, from core.HostStatus, to core.HostStatus) {
	// TODO: emit messages with host changes to the control plane
}

func (e *engine) sendConfigReloadReady(nextGen int32, ready bool) {
	configReloadReadyMsg := ipc.NewConfigReloadReadyMsg(nextGen, ready)
	err := e.parentConn.Send(configReloadReadyMsg)
	if err != nil {
		slog.Error("failed to send config reload ready response", "err", err)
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
