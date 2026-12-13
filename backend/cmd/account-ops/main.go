// Command account-ops executes offline host-only account quorum inspection and break-glass recovery.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/reina0721/dokidoki/backend/extensions/catalog/accountops"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if accountops.Run(ctx, os.Stderr) != nil {
		os.Exit(1)
	}
}
