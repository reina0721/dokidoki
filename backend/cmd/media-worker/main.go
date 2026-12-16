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
	cat := mediaworker.Catalog()
	diagOut, flushDiag := cat.DiagnosticSink(os.Stderr)
	if cat.IsHealthcheckArgs(os.Args[1:]) {
		err := cat.ProbeLocalHealth(ctx)
		flushDiag(err)
		if err != nil {
			os.Exit(1)
		}
		return
	}
	err := mediaworker.Run(ctx, diagOut)
	flushDiag(err)
	if err != nil {
		os.Exit(1)
	}
}
