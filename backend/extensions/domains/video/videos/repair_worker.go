package videos

import (
	"context"
	"errors"
	"os"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/indexworker"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publication"
)

type IndexWorkerSettings = indexworker.Settings
type IndexOpsSettings = indexworker.OpsSettings

func LoadIndexWorker(ctx context.Context, section config.Section) (IndexWorkerSettings, error) {
	return indexworker.Load(ctx, section)
}

type IndexWorkerInputs struct {
	Units        spi.UnitSink
	Settings     IndexWorkerSettings
	IndexIntents IndexClaims
	Inventory    indexworker.PageReader
	Restore      IndexRestorer
	Index        publication.Index
	Wait         clock.Waiter
}

func BindIndexWorker(in IndexWorkerInputs) error {
	if in.IndexIntents == nil || in.Inventory == nil || in.Restore == nil || in.Index == nil || !in.Index.Enabled() {
		return errors.New("video index worker dependencies unavailable")
	}
	unit, err := indexworker.Unit(in.Settings, in.IndexIntents, in.Restore, in.Inventory, in.Wait)
	if err != nil {
		return err
	}
	return in.Units.Add(unit)
}

func LoadIndexOps(ctx context.Context, section config.Section) (IndexOpsSettings, error) {
	return indexworker.LoadOps(ctx, section)
}

type IndexOpsInputs struct {
	RestrictToReader func()
	Units            spi.UnitSink
	Settings         IndexOpsSettings
	IndexIntents     IndexOperator
	Inventory        IndexInventory
}

func BindIndexOps(in IndexOpsInputs) error {
	if in.IndexIntents == nil || in.Inventory == nil {
		return errors.New("video index operator dependencies unavailable")
	}
	if (in.Settings.Action == "status" || in.Settings.Action == "manual") && in.RestrictToReader != nil {
		in.RestrictToReader()
	}
	unit, err := indexworker.Ops(in.Settings, in.IndexIntents, in.Inventory, os.Stdout)
	if err != nil {
		return err
	}
	return in.Units.Add(unit)
}
