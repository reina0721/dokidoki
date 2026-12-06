// Command async-worker runs the asyncworker heavy-job delivery.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/reina0721/dokidoki/backend/extensions/catalog/asyncworker"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if asyncworker.Run(ctx, os.Stderr) != nil {
		os.Exit(1)
	}
}
