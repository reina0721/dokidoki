package comments

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/persistence"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

type SetupInputs struct{ Setups dbconn.Preparations }

func RegisterSetup(in SetupInputs) error { return in.Setups.AddSetup(persistence.Preparation()) }
