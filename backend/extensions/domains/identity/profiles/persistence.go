package profiles

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/store"
)

type AccountDirectory = store.AccountDirectory
type AccountRestrictions = store.AccountRestrictions
type Blocking = store.Blocking
type Following = store.Following

func RegisterSeed(ds datastore.Store) (result api.Registration, err error) {
	return store.Registration{Store: ds}, nil
}

type NamesOutputs struct {
	Names          api.Names
	UsernameLookup api.UsernameLookup
}

func RegisterNames(ds datastore.Store) (out NamesOutputs, err error) {
	n := store.Names{Store: ds}
	return NamesOutputs{Names: n, UsernameLookup: n}, nil
}

type ReadInputs struct {
	Store datastore.Store
	Cache hotcache.Factory
	Clock clock.Source
}

type PrivacyOutputs struct {
	RelationshipPrivacy api.RelationshipPrivacy
	InteractionPrivacy  api.InteractionPrivacyReader
}

func RegisterRelationshipPrivacy(ds datastore.Store) (out PrivacyOutputs, err error) {
	rp := store.RelationshipPrivacy{Store: ds}
	return PrivacyOutputs{RelationshipPrivacy: rp, InteractionPrivacy: rp}, nil
}
