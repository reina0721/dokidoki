package bookmarks

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/bookmarks/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type SetupInputs struct{ Setups docconn.Preparations }

func RegisterSetups(in SetupInputs) error { return in.Setups.AddSetup(store.Preparation()) }
