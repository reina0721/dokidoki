package badges

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/badges/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/badges/internal/store"
)

type StoreInputs struct {
	Store datastore.Store
	Cache hotcache.Factory
	Clock clock.Source
}

type StoreOutputs struct {
	Store   api.Store
	Summary api.BadgeReader
}

func BindStore(in StoreInputs) (out StoreOutputs, err error) {
	s, err := store.New(in.Store, in.Cache, in.Clock)
	if err != nil {
		return StoreOutputs{}, err
	}
	return StoreOutputs{
		Store:   s,
		Summary: s,
	}, nil
}
