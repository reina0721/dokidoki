package moments

import (
	persistence "github.com/reina0721/dokidoki/backend/extensions/domains/community/moments/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type SetupInputs struct {
	Setups docconn.Preparations
}

func RegisterSetup(in SetupInputs) error {
	return in.Setups.AddSetup(persistence.Preparation())
}
