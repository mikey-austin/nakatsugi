package main

import (
	"context"
	"log/slog"
	"os/signal"
	"sync/atomic"

	"github.com/mikey-austin/nakatsugi/internal/core"
	"github.com/mikey-austin/nakatsugi/internal/ipc"
)

const (
	// Inherited fds start from 3
	PARENT_SOCK_FD int = (iota + 3)
	HC_SOCK_FD
)

var state atomic.Pointer[core.State]
var stateChangeHandler core.StateChangeHandler

func main() {

	slog.SetLogLoggerLevel(slog.LevelDebug)
	cpLogger := slog.Default().With("process", "cp")
	slog.SetDefault(cpLogger)

	// TODO: just stop on all signals for now
	ctx, stop := signal.NotifyContext(context.Background())
	defer stop()

	parentConn, err := ipc.NewConnFromFd(PARENT_SOCK_FD)
	if err != nil {
		panic("could not create parent ipc connection")
	}

	hcConn, err := ipc.NewConnFromFd(HC_SOCK_FD)
	if err != nil {
		panic("could not create hc ipc connection")
	}

	stateChangeHandler = *core.NewStateChangeHandler(
		func(generation int32, ready bool) {
			parentConn.Send(
				ipc.NewConfigReloadReadyMsg(generation, ready))
		},
		func(newState *core.State) {
			state.Store(newState)
		})

	listener := ipc.NewListener(parentConn, hcConn)
	listener.AddHandler(stateChangeHandler.Handle)
	listener.AddHandler(func(ctx context.Context, msg *ipc.IpcMessage) error {
		if msg.GetShutdownMsg() != nil {
			slog.Info("caught shutdown message, stopping...")
			stop()
			listener.Stop()
		}
		return nil
	})

	listener.Listen(ctx)

	slog.Info("control plane exiting...")
}
