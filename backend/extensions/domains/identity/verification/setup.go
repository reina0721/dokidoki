package verification

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store"
)

type SetupInputs struct{ Schemas datastore.SchemaSink }

func RegisterSetup(in SetupInputs) error { return in.Schemas.AddSchema(store.Schema()) }
