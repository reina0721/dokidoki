package verification

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

type SetupInputs struct{ Setups dbconn.Preparations }

func RegisterSetup(in SetupInputs) error { return in.Setups.AddSetup(store.Preparation()) }
