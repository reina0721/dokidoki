package main

import (
	"context"
	"log"

	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/bulletin"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

func run(ctx context.Context) error {
	plan, err := assemble.Build(ctx, bulletin.Catalog(), nil)
	if err != nil {
		return err
	}
	app, err := host.New(plan, host.Options{})
	if err != nil {
		return err
	}
	if err := app.Start(ctx); err != nil {
		return err
	}
	return app.Stop(ctx)
}

func main() {
	if err := run(context.Background()); err != nil {
		log.Fatal(err)
	}
}
