package database

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/extensions/system/database/api"
	"github.com/reina0721/dokidoki/backend/extensions/system/database/internal/deployment"
)

// LoadSelected translates only this unit's selected deployment inputs.
func LoadSelected(ctx context.Context, s config.Section) (api.Config, error) {
	var zero api.Config
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	v, fields, err := deployment.Read(s)
	if err != nil {
		return zero, err
	}
	out, err := Load(ctx, v)
	return out, config.SourceError(err, fields)
}
