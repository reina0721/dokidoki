package videos

import (
	"context"
	"strconv"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/indexrepair"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type RepairLedger = indexrepair.Ledger
type RepairSettings = indexrepair.Settings
type IndexEnabled interface{ Enabled() bool }

func LoadIndexIntents(ctx context.Context, section config.Section) (RepairSettings, error) {
	cfg := indexrepair.Defaults()
	for _, item := range []struct {
		key    string
		target *time.Duration
	}{
		{"VIDEO_INDEX_REPAIR_HOLD", &cfg.Hold},
		{"VIDEO_INDEX_REPAIR_LEASE", &cfg.Lease},
		{"VIDEO_INDEX_REPAIR_BACKOFF", &cfg.Backoff},
		{"VIDEO_INDEX_REPAIR_MAX_BACKOFF", &cfg.MaxBackoff},
	} {
		value, ok := section.Lookup(item.key)
		if !ok {
			continue
		}
		d, err := time.ParseDuration(value)
		if err != nil || d < time.Millisecond || d%time.Millisecond != 0 {
			return cfg, &config.FieldError{Field: item.key}
		}
		*item.target = d
	}
	if cfg.Backoff > cfg.MaxBackoff {
		return cfg, &config.FieldError{Field: "VIDEO_INDEX_REPAIR_MAX_BACKOFF"}
	}
	if v, ok := section.Lookup("VIDEO_INDEX_REPAIR_MAX_ATTEMPTS"); ok {
		n, err := strconv.ParseInt(v, 10, 32)
		if err != nil || n < 1 {
			return cfg, &config.FieldError{Field: "VIDEO_INDEX_REPAIR_MAX_ATTEMPTS"}
		}
		cfg.MaxAttempts = int(n)
	}
	return cfg, ctx.Err()
}

type IndexIntentsInputs struct {
	Settings RepairSettings
	Database Database
}

func RegisterIndexIntents(in IndexIntentsInputs) (result *RepairLedger, bindErr error) {
	return indexrepair.New(in.Database, in.Settings), nil
}

type IndexPreparationInputs struct {
	Units        spi.UnitSink
	IndexIntents *RepairLedger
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
