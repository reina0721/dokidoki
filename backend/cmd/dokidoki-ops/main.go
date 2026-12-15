// Command dokidoki-ops executes unified offline maintenance, break-glass account recovery,
// verification mail receipt review, and search index reconciliation.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/reina0721/dokidoki/backend/extensions/catalog/ops"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if ops.RunCLI(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr) != nil {
		os.Exit(1)
	}
}
