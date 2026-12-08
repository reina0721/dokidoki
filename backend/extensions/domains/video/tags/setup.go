package tags

import (
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/internal/store"
)

type SetupInputs struct{ Schemas datastore.SchemaSink }

func RegisterSetup(in SetupInputs) error {
	if in.Schemas == nil {
		return errors.New("domains.tags.setup requires datastore schema sink")
	}
	return in.Schemas.AddSchema(store.Schema())
}
