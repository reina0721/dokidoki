package profiles

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/identity"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

type Connection = dbconn.Connection

func RegisterSeed(database Connection) (result api.Registration, err error) {
	return store.Registration{Database: database}, nil
}

func RegisterNames(database Connection) (result api.Names, err error) {
	return store.Names{Database: database}, nil
}

type ReadInputs struct {
	Database Connection
}

func RegisterRelationshipPrivacy(database Connection) (result api.RelationshipPrivacy, err error) {
	return store.RelationshipPrivacy{Database: database}, nil
}

type Accounts = identity.Accounts
type Blocking = identity.Blocking
type Following = identity.Following
