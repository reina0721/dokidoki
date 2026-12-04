package accounts

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

func BindSubject(db Connection) (subjects api.Subjects, err error) {
	return store.New(db, nil), nil
}

type Connection = dbconn.Connection

type StoreInputs struct {
	Database     Connection
	Transactions transaction.Transactor
}

type StoreOutputs struct {
	Credentials      api.CredentialStore
	Factors          api.Factors
	Bootstrap        api.Bootstrap
	Roles            api.Roles
	SessionLock      api.SessionLock
	InvitationIssuer api.InvitationIssuer
}

func BindStore(in StoreInputs) (result StoreOutputs, err error) {
	s := store.New(in.Database, in.Transactions)
	return StoreOutputs{
		Credentials:      s,
		Factors:          s,
		Bootstrap:        s,
		Roles:            s,
		SessionLock:      s,
		InvitationIssuer: s,
	}, nil
}
