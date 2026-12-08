package moments

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	persistence "github.com/reina0721/dokidoki/backend/extensions/domains/community/moments/internal/store"
)

type SetupInputs struct {
	Schemas datastore.SchemaSink
}

func RegisterSetup(in SetupInputs) error {
	return in.Schemas.AddSchema(persistence.Schema())
}
