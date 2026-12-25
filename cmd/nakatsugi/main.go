package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"

	"github.com/mikey-austin/nakatsugi/internal/config"
	"github.com/mikey-austin/nakatsugi/internal/ipc"
)

var foreground *bool = flag.Bool("d", false, "Do not daemonize. If this option is specified, nakatsugi will run in the foreground and log to stderr.")
var configTest *bool = flag.Bool("n", false, "Configtest mode. Only check the configuration file for validity.")
var configFile *string = flag.String("f", "/etc/nakatsugi.conf", "Specify an alternative configuration file.")

var generation int32 = 1

func main() {
	logger := slog.Default().With("process", "nakatsugi")
	slog.SetLogLoggerLevel(slog.LevelDebug)
	slog.SetDefault(logger)

	flag.Parse()

	cf, err := os.OpenFile(*configFile, os.O_RDONLY, 0)
	if err != nil {
		panic(fmt.Sprintf("could not open configuration file: %s", *configFile))
	}

	conf, diags, err := config.NewConfigFromReader(cf)
	if len(diags) > 0 || err != nil {
		if err != nil {
			slog.Error("could not parse config", "err", err)
		}
		for _, d := range diags {
			d.LogTo(logger)
		}
		os.Exit(1)
	} else if *configTest {
		return
	}

	if *foreground {
		// TODO: don't daemonize...
	}

	// Initialize all child processes, including all ipc between them
	pm := NewProcManager()
	fds, err := ipc.NewSocketPair()
	if err != nil {
		panic(fmt.Sprintf("could not initialize ipc: %W", err))
	}
	NewHealthChecker(pm, fds[0])
	NewControlPlane(pm, fds[1])

	// TODO dp: data plane processes (pre-forked workers, more than one)

	// TODO: just stop on all signals for now
	ctx, stop := signal.NotifyContext(context.Background())
	defer stop()

	exited, err := pm.StartAll(ctx)
	if err != nil {
		panic(fmt.Sprintf("could not start children: %W", err))
	}

	// Send configuration to all child processes
	conf.Reload(generation, pm.Broadcast, net.DefaultResolver)

	// Set up signal handling and graceful shutdown

	// Catch HUP signal and implement reloading by bumping state generation

	select {
	case <-ctx.Done():
		slog.Info("caught signal", "err", ctx.Err())
		goto shutdown
	case <-exited:
		slog.Info("event loop exited")
		goto shutdown
	}

shutdown:
	pm.StopAll()
	stop()
}
