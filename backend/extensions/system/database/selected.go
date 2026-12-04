package database

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/extensions/system/database/internal/deployment"
	"github.com/reina0721/dokidoki/backend/extensions/system/database/internal/pool"
)

// LoadSelected translates only this unit's selected deployment inputs.
func LoadSelected(ctx context.Context, s config.Section) (Settings, error) {
	var zero Settings
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	v, fields, err := deployment.Read(s)
	if err != nil {
		return zero, err
	}
	out, err := pool.Parse(ctx, v)
	if err != nil {
		return zero, config.SourceError(err, fields)
	}
	return Settings{parameters: out}, nil
}
