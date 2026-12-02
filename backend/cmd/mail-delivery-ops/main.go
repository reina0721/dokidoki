// Command mail-delivery-ops inspects unresolved verification deliveries.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/reina0721/dokidoki/backend/extensions/catalog/maildeliveryops"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if maildeliveryops.Run(ctx, os.Stderr) != nil {
		os.Exit(1)
	}
}
