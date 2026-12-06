package moments

import (
	persistence "github.com/reina0721/dokidoki/backend/extensions/domains/community/moments/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

type SetupInputs struct {
	Setups dbconn.Preparations
}

func RegisterSetup(in SetupInputs) error {
	return in.Setups.AddSetup(persistence.Preparation())
}
