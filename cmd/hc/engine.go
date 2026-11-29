package main

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mikey-austin/nakatsugi/internal/ipc"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Engine struct {
	parentConn *ipc.Conn
	wg         sync.WaitGroup
	stopped    atomic.Bool
	done       chan bool
	hbInterval time.Duration
}

func NewEngine(parentFd int) *Engine {
	return &Engine{
		parentConn: initConn(parentFd),
		done:       make(chan bool),
		hbInterval: 5 * time.Second,
	}
}

func (e *Engine) Done() <-chan bool {
	return e.done
}

func (e *Engine) Start(ctx context.Context) error {
	go func() {
		slog.Info("starting health check engine")
		e.wg.Go(func() { e.listenOnParentConn(ctx) })
		e.wg.Go(func() { e.heartBeat(ctx) })
		e.wg.Wait()
		slog.Info("closing health check engine")
		e.done <- true
	}()
	return nil
}

func (e *Engine) heartBeat(ctx context.Context) {
	for ctx.Err() == nil && !e.stopped.Load() {
		heartBeatMsg := ipc.IpcMessage{
			Payload: &ipc.IpcMessage_HeartBeatMsg{
				HeartBeatMsg: &ipc.HeartBeatMessage{Timestamp: timestamppb.Now()}}}
		slog.Debug("sending heartbeat")
		err := e.parentConn.Send(&heartBeatMsg)
		if err != nil {
			slog.Error("error sending heartbeat to parent", "err", err)
		}

		// Block this goroutine until the next heartbeat
		time.Sleep(e.hbInterval)
	}

	slog.Info("stopping heartbeats")
}

func (e *Engine) listenOnParentConn(ctx context.Context) {
	// TODO: figure out how to interrupt recv when the context
	// is stopped
	for ctx.Err() == nil && !e.stopped.Load() {
		slog.Info("checking for new parent messages...")
		var msg ipc.IpcMessage
		// TODO: ignore fds for now
		_, err := e.parentConn.Recv(&msg)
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

func (e *Engine) handleMsg(ctx context.Context, msg *ipc.IpcMessage) error {
	switch {
	case msg.GetShutdownMsg() != nil:
		slog.Info("received shutdown message from parent")
		e.stopped.Store(true)
	default:
		slog.Debug("received parent message", "msg", msg)
	}

	return nil
}

func initConn(fd int) *ipc.Conn {
	c, err := ipc.NewConnFromFd(fd)
	if err != nil {
		panic(fmt.Errorf("socket at fd (%v) not available: %w", fd, err))
	}
	return c
}
