package mongo

import (
	"github.com/reina0721/dokidoki/backend/extensions/system/mongo/api"
	"github.com/reina0721/dokidoki/backend/extensions/system/mongo/internal/diagnostics"
)

type MaintenanceReader = diagnostics.Reader

func BindMaintenanceReader(db api.Database) (reader MaintenanceReader, err error) {
	return diagnostics.Reader{Handle: db}, nil
}
