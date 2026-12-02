// Command video-index-worker runs the videoindexworker delivery.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/reina0721/dokidoki/backend/extensions/catalog/videoindexworker"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if videoindexworker.Run(ctx, os.Stderr) != nil {
		os.Exit(1)
	}
}
