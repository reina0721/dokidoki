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

func BindIndexWorker(out spi.UnitSink, cfg IndexWorkerSettings, ledger *RepairLedger, db Database, docs Documents, tx transaction.Transactor, index IndexWriter, waiter clock.Waiter) error {
	if ledger == nil || db == nil || docs == nil || tx == nil || index == nil || !index.Enabled() {
		return errors.New("video index worker dependencies unavailable")
	}
	restore := publication.Service{Writes: persistence.Writer{DB: db, Docs: docs, Tx: tx}, Index: index}
	unit, err := indexworker.Unit(cfg, ledger, restore, indexworker.Inventory{DB: db, Work: ledger}, waiter)
	if err != nil {
		return err
	}
	return out.Add(unit)
}

func LoadIndexOps(ctx context.Context, section config.Section) (IndexOpsSettings, error) {
	return indexworker.LoadOps(ctx, section)
}

func BindIndexOps(out spi.UnitSink, cfg IndexOpsSettings, ledger *RepairLedger, db Database) error {
	if ledger == nil || db == nil {
		return errors.New("video index operator dependencies unavailable")
	}
	unit, err := indexworker.Ops(cfg, ledger, indexworker.Inventory{DB: db, Work: ledger}, os.Stdout)
	if err != nil {
		return err
	}
	return out.Add(unit)
}
