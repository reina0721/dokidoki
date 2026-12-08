package videos

import (
	"context"
	"strconv"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store/indexrepair"
)

type RepairSettings = indexrepair.Settings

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
		if !ok || value == "" {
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
	if v, ok := section.Lookup("VIDEO_INDEX_REPAIR_MAX_ATTEMPTS"); ok && v != "" {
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
	Store    datastore.Store
}

type RepairOutputs struct {
	Publication PublicationIntents
	Prepare     Preparation
	Work        IndexClaims
	Operator    IndexOperator
	Enroll      IndexEnrollment
}

func RegisterIndexIntents(in IndexIntentsInputs) (out RepairOutputs, err error) {
	l := indexrepair.New(in.Store, in.Settings)
	return RepairOutputs{struct{ PublicationIntents }{l}, struct{ Preparation }{l}, struct{ IndexClaims }{l}, struct{ IndexOperator }{l}, struct{ IndexEnrollment }{l}}, nil
}
