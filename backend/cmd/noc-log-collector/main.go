package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"noc.local/platform/internal/logcollector"
)

func main() {
	config := flag.String("config", "", "Explicit Linux log collector configuration JSON path")
	flag.Parse()
	if *config == "" || flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "collector_requires_config")
		os.Exit(2)
	}
	cfg, err := logcollector.LoadConfig(*config)
	if err != nil {
		fmt.Fprintln(os.Stderr, "collector_configuration_invalid")
		os.Exit(1)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	encoder := json.NewEncoder(os.Stdout)
	if err = logcollector.Run(ctx, cfg, func(status logcollector.Status) {
		if encoder.Encode(status) != nil {
			cancel()
		}
	}); err != nil {
		fmt.Fprintln(os.Stderr, "collector_startup_or_storage_failed")
		os.Exit(1)
	}
}
