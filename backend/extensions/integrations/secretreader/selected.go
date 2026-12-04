package secretreader

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/secretreader/internal/deployment"
)

// LoadSelected translates only this unit's selected deployment inputs.
func LoadSelected(ctx context.Context, s config.Section) (Config, error) {
	var zero Config
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	v, fields, err := deployment.Read(s)
	if err != nil {
		return zero, err
	}
	resources, err := deployment.ResourceBindings(s)
	if err != nil {
		return zero, err
	}
	out, err := Load(ctx, v)
	out.Resources = resources
	return out, config.SourceError(err, fields)
}
