package main

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mikey-austin/nakatsugi/internal/core"
	"github.com/mikey-austin/nakatsugi/internal/ipc"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Engine struct {
	parentConn   *ipc.Conn
	wg           sync.WaitGroup
	stopped      atomic.Bool
	done         chan bool
	hbInterval   time.Duration
	state        atomic.Value
	staged       atomic.Value
	shutdownHook func()
}

func NewEngine(parentFd int, shutdownHook func()) *Engine {
	return &Engine{
		parentConn:   initConn(parentFd),
		done:         make(chan bool),
		hbInterval:   5 * time.Second,
		shutdownHook: shutdownHook,
	}
}

func (e *Engine) Done() <-chan bool {
	return e.done
}

func (e *Engine) Start(ctx context.Context) error {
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

func (e *Engine) healthChecks(ctx context.Context) {
	for ctx.Err() == nil && !e.stopped.Load() {
		if s := e.state.Load(); s == nil {
			slog.Debug("no state configured yet")
			sleepWithContext(ctx, e.hbInterval)
			continue
		}
	}

	slog.Info("stopping healthchecks...")
}

func (e *Engine) heartBeats(ctx context.Context) {
	for ctx.Err() == nil && !e.stopped.Load() {
		heartBeatMsg := ipc.IpcMessage{
			Payload: &ipc.IpcMessage_HeartBeatMsg{
				HeartBeatMsg: &ipc.HeartBeatMessage{
					Timestamp: timestamppb.Now()}}}
		slog.Debug("sending heartbeat")
		err := e.parentConn.Send(&heartBeatMsg)
		if err != nil {
			slog.Error("error sending heartbeat to parent", "err", err)
		}

		// Block this goroutine until the next heartbeat
		sleepWithContext(ctx, e.hbInterval)
	}

	slog.Info("stopping heartbeats...")
}

func (e *Engine) listenOnParentConn(ctx context.Context) {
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
		}
	}
}

func (e *Engine) handleMsg(_ context.Context, msg *ipc.IpcMessage) error {
	switch {
	case msg.GetShutdownMsg() != nil:
		slog.Info("received shutdown message from parent")
		e.stopped.Store(true)
		e.shutdownHook()
	case msg.GetStartConfigReloadMsg() != nil:
		state := e.state.Load().(*core.State)
		staged := e.staged.Load().(*core.StateBuilder)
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
		staged := e.staged.Load().(*core.StateBuilder)
		if staged == nil {
			slog.Warn("unexpected set table message")
		} else {
			err := staged.FromSetTableMsg(msg.GetSetTableMsg())
			if err != nil {
				slog.Warn("error processing set table message", "err", err)
			}
		}
	case msg.GetPrepareConfigReloadMsg() != nil:
		staged := e.staged.Load().(*core.StateBuilder)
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
		staged := e.staged.Load().(*core.StateBuilder)
		nextGen := msg.GetCommitConfigReloadMsg().Generation
		if staged == nil || nextGen != int32(staged.State().Generation()) {
			slog.Warn("unexpected commit config reload message")
		} else {
			e.commitStagedState()
		}
	default:
		slog.Debug("received parent message", "msg", msg)
	}

	return nil
}

func (e *Engine) commitStagedState() {
	nextState := e.staged.Swap(nil).(*core.StateBuilder).State()
	e.state.Store(nextState)
	slog.Info("state commited", "gen", nextState.Generation())
}

func (e *Engine) sendConfigReloadReady(nextGen int32, ready bool) {
	configReloadReadyMsg := ipc.IpcMessage{
		Payload: &ipc.IpcMessage_ConfigReloadReadyMsg{
			ConfigReloadReadyMsg: &ipc.ConfigReloadReadyMessage{
				Generation: nextGen,
				Ready:      ready,
			}}}
	err := e.parentConn.Send(&configReloadReadyMsg)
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
