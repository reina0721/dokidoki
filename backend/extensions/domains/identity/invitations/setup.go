package invitations

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/internal/store"
)

type SetupInputs struct{ Schemas datastore.SchemaSink }

func RegisterSetups(in SetupInputs) error { return in.Schemas.AddSchema(store.Schema()) }
