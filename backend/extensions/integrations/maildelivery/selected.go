package maildelivery

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/maildelivery/internal/deployment"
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
	out, err := Load(ctx, v)
	return out, config.SourceError(err, fields)
}
