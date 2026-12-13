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
var stateChangeHandler *core.StateChangeHandler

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

	listener := ipc.NewListener(parentConn, hcConn)
	stateChangeHandler = core.NewStateChangeHandler(
		func(generation int32, ready bool) {
			parentConn.Send(
				ipc.NewConfigReloadReadyMsg(generation, ready))
		},
		func(newState *core.State) {
			state.Store(newState)
		})
	listener.AddHandler(stateChangeHandler.Handle)

	router := ipc.NewMsgRouter()
	router.Register(handleHostCheckResult, ipc.HOST_CHECK_RESULT_MSG)
	router.Register(func(ctx context.Context, msg *ipc.IpcMessage) error {
		slog.Info("caught shutdown message, stopping...")
		stop()
		listener.Stop()
		return nil
	}, ipc.SHUTDOWN_MSG)
	listener.AddHandler(router.Handle)

	listener.Listen(ctx)

	slog.Info("control plane exiting...")
}

func handleHostCheckResult(ctx context.Context, msg *ipc.IpcMessage) error {
	slog.Debug("host check result received", "result", msg.GetHostCheckResultMsg())
	return nil
}
