package videos

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type IndexEnabled interface{ Enabled() bool }
type Preparation interface{ PrepareStorage(context.Context) error }
type IndexPreparationInputs struct {
	Units        spi.UnitSink
	IndexIntents Preparation
	Index        IndexEnabled
}

func RegisterIndexPreparation(in IndexPreparationInputs) error {
	ledger := in.IndexIntents
	index := in.Index

	return in.Units.Add(host.Unit{ID: "domains.videos.index-preparation", Init: func(ctx context.Context, _ host.ResourceScope, _ host.TaskScope) error {
		if index == nil || !index.Enabled() {
			return nil
		}
		return ledger.PrepareStorage(ctx)
	}})
}
