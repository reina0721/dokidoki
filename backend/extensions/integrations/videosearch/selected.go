package videosearch

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch/internal/deployment"
)

// LoadSelected translates only this unit's selected deployment inputs.
func LoadSelected(ctx context.Context, s config.Section) (AccessSettings, error) {
	var zero AccessSettings
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	v, fields, err := deployment.Read(s)
	if err != nil {
		return zero, err
	}
	out, err := LoadAccess(ctx, v)
	return out, config.SourceError(err, fields)
}
