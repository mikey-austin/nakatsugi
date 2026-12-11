package main

import (
	"context"
	"log/slog"
	"os/signal"
)

const (
	// Inherited fds start from 3
	PARENT_SOCK_FD int = (iota + 3)
	CP_SOCK_FD
)

func main() {

	slog.SetLogLoggerLevel(slog.LevelDebug)
	hcLogger := slog.Default().With("process", "hc")
	slog.SetDefault(hcLogger)

	// TODO: just stop on all signals for now
	ctx, stop := signal.NotifyContext(context.Background())
	defer stop()

	e := newEngine(PARENT_SOCK_FD, CP_SOCK_FD, stop)
	err := e.Start(ctx)
	if err != nil {
		panic(err)
	}

	slog.Info("started engine")

	select {
	case <-e.Done():
		slog.Info("engine exited...")
	case <-ctx.Done():
		stop()
		slog.Info("caught signal...")
	}
}
