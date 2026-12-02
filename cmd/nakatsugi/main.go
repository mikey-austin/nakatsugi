package main

import (
	"flag"
	"fmt"
	"log/slog"
	"os"

	"github.com/mikey-austin/nakatsugi/internal/config"
)

var foreground *bool = flag.Bool("d", false, "Do not daemonize. If this option is specified, nakatsugi will run in the foreground and log to stderr.")
var configTest *bool = flag.Bool("n", false, "Configtest mode. Only check the configuration file for validity.")
var configFile *string = flag.String("f", "/etc/nakatsugi.conf", "Specify an alternative configuration file. The default is /etc/nakatsugi.conf.")

func main() {
	flag.Parse()

	cf, err := os.OpenFile(*configFile, os.O_RDONLY, 0)
	if err != nil {
		panic(fmt.Sprintf("could not open configuration file: %s", *configFile))
	}

	_, diags, err := config.NewConfigFromReader(cf)
	if len(diags) > 0 || err != nil {
		if err != nil {
			slog.Error("could not parse config", "err", err)
		}
		for _, d := range diags {
			d.LogTo(slog.Default())
		}
		os.Exit(1)
	}

	if *configTest {
		return
	}

	if *foreground {
		// TODO: don't daemonize...
	}

	os.Exit(0)
}
