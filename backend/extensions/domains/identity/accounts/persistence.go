package accounts

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

type Connection = dbconn.Connection

type StoreInputs struct {
	Database     Connection
	Transactions transaction.Transactor
	Cache        hotcache.Factory
	Clock        clock.Source
}

type StoreOutputs struct {
	Credentials      api.CredentialStore
	Directory        api.Directory
	Lifecycle        api.Lifecycle
	Restrictions     api.Restrictions
	Factors          api.Factors
	Roles            api.Roles
	SessionLock      api.SessionLock
	InvitationIssuer api.InvitationIssuer
}

func BindStore(in StoreInputs) (result StoreOutputs, err error) {
	s, err := store.NewWithCache(in.Database, in.Transactions, in.Cache, in.Clock)
	if err != nil {
		return StoreOutputs{}, err
	}
	return StoreOutputs{
		Credentials:      s,
		Directory:        s.Directory(),
		Lifecycle:        s.Lifecycle(),
		Restrictions:     s,
		Factors:          s,
		Roles:            s,
		SessionLock:      s,
		InvitationIssuer: s,
	}, nil
}
