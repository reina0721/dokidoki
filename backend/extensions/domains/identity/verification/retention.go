//go:build !dokidoki_independent_store

package verification

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	settings "github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal"
	native "github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/mongo/maintenance"
	"time"
)

type RetentionSettings struct {
	general, factor time.Duration
	invalid         error
}

func LoadRetention(ctx context.Context, section config.Section) (RetentionSettings, error) {
	general, factor, invalid := settings.RetentionTTLs(ctx, section)
	if field, ok := invalid.(*config.FieldError); ok {
		invalid = config.InvalidField(section, field.Field)
	}
	return RetentionSettings{general: general, factor: factor, invalid: invalid}, ctx.Err()
}

type RetentionInputs struct {
	Reader   native.Counter
	Reports  port.RetentionSink
	Settings RetentionSettings
}

func RegisterRetention(in RetentionInputs) error {
	return in.Reports.AddReport(native.Retention(in.Reader, in.Settings.general, in.Settings.factor, in.Settings.invalid))
}
