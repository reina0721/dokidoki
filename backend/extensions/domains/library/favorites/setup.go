package favorites

import (
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/internal/store"
)

type SetupInputs struct{ Schemas datastore.SchemaSink }

func RegisterSetups(in SetupInputs) error {
	if in.Schemas == nil {
		return errors.New("domains.favorites.setup requires datastore schema sink")
	}
	return in.Schemas.AddSchema(store.Schema())
}
