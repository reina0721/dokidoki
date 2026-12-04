package mongo

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type repairConfig map[string]string

func (c repairConfig) Lookup(k string) (string, bool) { v, ok := c[k]; return v, ok }

type repairUnit struct{ u host.Unit }

func (s *repairUnit) Add(u host.Unit) error { s.u = u; return nil }

type indexing bool

func (i indexing) Enabled() bool { return bool(i) }
func TestDisabledIndexDoesNotRequireStorageAndRepairSettingsValidate(t *testing.T) {
	ctx := context.Background()
	cfg, err := LoadIndexIntents(ctx, repairConfig{})
	if err != nil || cfg.MaxAttempts != 8 {
		t.Fatal(cfg, err)
	}
	ledger, err := RegisterIndexIntents(IndexIntentsInputs{Settings: cfg, Database: nil})
	if err != nil {
		t.Fatal(err)
	}
	var units repairUnit
	if err := videos.RegisterIndexPreparation(videos.IndexPreparationInputs{Units: &units, IndexIntents: ledger.Prepare, Index: indexing(false)}); err != nil {
		t.Fatal(err)
	}
	if err := units.u.Init(ctx, nil, nil); err != nil {
		t.Fatal("disabled search used storage", err)
	}
	if err := videos.RegisterIndexPreparation(videos.IndexPreparationInputs{Units: &units, IndexIntents: ledger.Prepare, Index: indexing(true)}); err != nil {
		t.Fatal(err)
	}
	if err := units.u.Init(ctx, nil, nil); err == nil {
		t.Fatal("configured upstream can proceed without durable storage")
	}
	for _, c := range []repairConfig{{"VIDEO_INDEX_REPAIR_LEASE": "300us"}, {"VIDEO_INDEX_REPAIR_HOLD": "0s"}, {"VIDEO_INDEX_REPAIR_MAX_ATTEMPTS": "0"}, {"VIDEO_INDEX_REPAIR_BACKOFF": "2m"}} {
		_, err := LoadIndexIntents(ctx, c)
		var field *config.FieldError
		if !errors.As(err, &field) {
			t.Fatal("invalid config accepted", c)
		}
	}
	cfg, err = LoadIndexIntents(ctx, repairConfig{"VIDEO_INDEX_REPAIR_LEASE": "12s", "VIDEO_INDEX_REPAIR_MAX_ATTEMPTS": "2"})
	if err != nil || cfg.Lease != 12*time.Second || cfg.MaxAttempts != 2 {
		t.Fatal(cfg, err)
	}
}
