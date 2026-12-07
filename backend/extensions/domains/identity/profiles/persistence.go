package profiles

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type Connection = docconn.Connection
type AccountDirectory = store.AccountDirectory
type AccountRestrictions = store.AccountRestrictions
type Blocking = store.Blocking
type Following = store.Following

func RegisterSeed(database Connection) (result api.Registration, err error) {
	return store.Registration{Database: database}, nil
}

type NamesOutputs struct {
	Names          api.Names
	UsernameLookup api.UsernameLookup
}

func RegisterNames(database Connection) (out NamesOutputs, err error) {
	n := store.Names{Database: database}
	return NamesOutputs{Names: n, UsernameLookup: n}, nil
}

type ReadInputs struct {
	Database Connection
	Cache    hotcache.Factory
	Clock    clock.Source
}

type PrivacyOutputs struct {
	RelationshipPrivacy api.RelationshipPrivacy
	InteractionPrivacy  api.InteractionPrivacyReader
}

func RegisterRelationshipPrivacy(database Connection) (out PrivacyOutputs, err error) {
	rp := store.RelationshipPrivacy{Database: database}
	return PrivacyOutputs{RelationshipPrivacy: rp, InteractionPrivacy: rp}, nil
}
