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
	cat := ops.Catalog()
	diagOut, flushDiag := cat.DiagnosticSink(os.Stderr)
	if cat.IsHealthcheckArgs(os.Args[1:]) {
		err := cat.ProbeLocalHealth(ctx)
		flushDiag(err)
		if err != nil {
			os.Exit(1)
		}
		return
	}
	err := ops.RunCLI(ctx, os.Args[1:], os.Stdin, os.Stdout, diagOut)
	flushDiag(err)
	if err != nil {
		os.Exit(1)
	}
}
