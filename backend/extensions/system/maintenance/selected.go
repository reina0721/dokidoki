package maintenance

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/extensions/system/maintenance/internal/deployment"
)

// LoadSelected translates only this unit's selected deployment inputs.
func LoadSelected(ctx context.Context, s config.Section) (MaintenanceSettings, error) {
	var zero MaintenanceSettings
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	v, fields, err := deployment.Read(s)
	if err != nil {
		return zero, err
	}
	out, err := Load(ctx, v)
	out.InputFields = fields
	return out, config.SourceError(err, fields)
}
