package feedmongo

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedmongo/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedmongo/internal/store"
)

type Inputs struct{ Database store.Database }

func Bind(in Inputs) (result api.Reader, err error) { return store.New(in.Database), nil }
