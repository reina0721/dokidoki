package rbac

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type SetupInputs struct{ Setups docconn.Preparations }

func RegisterSetup(in SetupInputs) error { return in.Setups.AddSetup(store.Preparation()) }
