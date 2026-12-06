// Command media-worker runs the mediaworker delivery.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/reina0721/dokidoki/backend/extensions/catalog/mediaworker"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if mediaworker.Run(ctx, os.Stderr) != nil {
		os.Exit(1)
	}
}
