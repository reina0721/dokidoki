package votes

import (
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/internal/store"
)

type SetupInputs struct{ Schemas datastore.SchemaSink }

func RegisterSetup(in SetupInputs) error {
	if in.Schemas == nil {
		return errors.New("domains.votes.setup requires datastore schema sink")
	}
	return in.Schemas.AddSchema(store.Schema())
}
