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
	cat := asyncworker.Catalog()
	diagOut, flushDiag := cat.DiagnosticSink(os.Stderr)
	if cat.IsHealthcheckArgs(os.Args[1:]) {
		err := cat.ProbeLocalHealth(ctx)
		flushDiag(err)
		if err != nil {
			os.Exit(1)
		}
		return
	}
	err := asyncworker.Run(ctx, diagOut)
	flushDiag(err)
	if err != nil {
		os.Exit(1)
	}
}
