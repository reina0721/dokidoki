package datamaintain

import (
	"context"
	"io"
	"strings"

	"github.com/reina0721/dokidoki/backend/extensions/assemble"
)

// Run executes the selected maintenance work and drains its owned resources.
func Run(ctx context.Context, diagnostics io.Writer) error {
	return assemble.RunOnceWithConfigOwner(ctx, Catalog(), diagnostics, func(owner, field string) string {
		if owner == "system.maintenance.run" && strings.HasPrefix(field, "MONGO_MAINTENANCE_") {
			return "system.mongomaintenance.run"
		}
		return owner
	})
}
