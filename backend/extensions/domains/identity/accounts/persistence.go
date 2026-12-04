//go:build !dokidoki_independent_store

package accounts

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/store"
)

func BindSubject(db Database) (subjects api.Subjects, err error) {
	return store.New(db, nil), nil
}

type Database = store.Database

func RegisterStore(db Database, tx transaction.Transactor) (api.CredentialStore, api.Factors, api.Bootstrap, api.Roles, api.SessionLock, api.InvitationIssuer, error) {
	result, err := BindStore(StoreInputs{Database: db, Transactions: tx})
	return result.Credentials, result.Factors, result.Bootstrap, result.Roles, result.SessionLock, result.InvitationIssuer, err
}

type StoreInputs struct {
	Database     Database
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
