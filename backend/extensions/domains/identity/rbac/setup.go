package rbac

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/store"
)

type SetupInputs struct{ Schemas datastore.SchemaSink }

func RegisterSetup(in SetupInputs) error { return in.Schemas.AddSchema(store.Schema()) }
