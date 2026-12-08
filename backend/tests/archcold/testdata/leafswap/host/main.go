package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	shape "github.com/reina0721/dokidoki/backend/extensions/catalog/swapshape"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

func main() {
	ctx := context.Background()
	plan, err := assemble.Build(ctx, shape.Catalog(), nil)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	app, err := host.New(plan, host.Options{})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	startCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	err = app.Start(startCtx)
	cancel()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("ready")
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
	stopCtx, stopCancel := context.WithTimeout(ctx, 15*time.Second)
	defer stopCancel()
	if err := app.Stop(stopCtx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
