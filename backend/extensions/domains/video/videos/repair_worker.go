package videos

import (
	"context"
	"errors"
	"os"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/indexworker"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/persistence"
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
	IndexIntents *RepairLedger
	Database     Database
	Documents    Documents
	Transactions transaction.Transactor
	Index        publication.Index
	Wait         clock.Waiter
}

func BindIndexWorker(in IndexWorkerInputs) error {
	if in.IndexIntents == nil || in.Database == nil || in.Documents == nil || in.Transactions == nil || in.Index == nil || !in.Index.Enabled() {
		return errors.New("video index worker dependencies unavailable")
	}
	restore := publication.Service{Writes: persistence.Writer{DB: in.Database, Docs: in.Documents, Tx: in.Transactions}, Index: in.Index}
	unit, err := indexworker.Unit(in.Settings, in.IndexIntents, restore, indexworker.Inventory{DB: in.Database, Work: in.IndexIntents}, in.Wait)
	if err != nil {
		return err
	}
	return in.Units.Add(unit)
}

func LoadIndexOps(ctx context.Context, section config.Section) (IndexOpsSettings, error) {
	return indexworker.LoadOps(ctx, section)
}

type IndexOpsInputs struct {
	Units        spi.UnitSink
	Settings     IndexOpsSettings
	IndexIntents *RepairLedger
	Database     Database
}

func BindIndexOps(in IndexOpsInputs) error {
	if in.IndexIntents == nil || in.Database == nil {
		return errors.New("video index operator dependencies unavailable")
	}
	unit, err := indexworker.Ops(in.Settings, in.IndexIntents, indexworker.Inventory{DB: in.Database, Work: in.IndexIntents}, os.Stdout)
	if err != nil {
		return err
	}
	return in.Units.Add(unit)
}
