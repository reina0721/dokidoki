// Command video-index-ops runs the videoindexops delivery.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/reina0721/dokidoki/backend/extensions/catalog/videoindexops"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if videoindexops.Run(ctx, os.Stderr) != nil {
		os.Exit(1)
	}
}
