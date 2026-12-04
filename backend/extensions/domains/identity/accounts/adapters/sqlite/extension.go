// Package sqlite binds the accounts owner's SQLite provider to a selected release.
package sqlite

import (
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	store "github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/store/sqlite"
)

type Setup = struct {
	ID         string
	Version    int
	Statements []string
}
type SetupSink interface{ AddSetup(Setup) error }

func RegisterSetup(sink SetupSink) error {
	return sink.AddSetup(Setup{
		ID: "accounts", Version: 1,
		Statements: []string{`CREATE TABLE accounts (
			uuid TEXT PRIMARY KEY NOT NULL COLLATE BINARY,
			uid INTEGER UNIQUE,
			token TEXT UNIQUE COLLATE BINARY,
			bootstrap_hint TEXT COLLATE BINARY
		) STRICT`,
			// The full unique indexes of the deployed account store also
			// reserve one value for an absent/null UID or token.
			`CREATE UNIQUE INDEX accounts_null_uid ON accounts((1)) WHERE uid IS NULL`,
			`CREATE UNIQUE INDEX accounts_null_token ON accounts((1)) WHERE token IS NULL`,
		},
	})
}

type Database interface{ store.Database }

func BindSubjects(db Database) (subjects api.Subjects, err error) {
	if db == nil {
		return nil, errors.New("accounts require a database")
	}
	return store.Subjects{DB: db}, nil
}

func RegisterCredentialSetup(sink SetupSink) error {
	return sink.AddSetup(Setup{ID: "accounts-v3-credentials", Version: 1, Statements: store.CredentialSchema()})
}

type StoreInputs struct {
	Database     Database
	Transactions transaction.Transactor
	Boundary     store.Joined
}
type StoreOutputs struct {
	UIDs             api.UIDSequence
	Rotation         api.SessionRotation
	Membership       api.RoleMembershipSource
	Credentials      api.CredentialStore
	Factors          api.Factors
	Bootstrap        api.Bootstrap
	Roles            api.Roles
	SessionLock      api.SessionLock
	InvitationIssuer api.InvitationIssuer
}

func BindStore(in StoreInputs) (result StoreOutputs, err error) {
	if in.Database == nil || in.Transactions == nil || in.Boundary == nil {
		return result, errors.New("accounts require a database and transaction boundary")
	}
	s := store.Store{Subjects: store.Subjects{DB: in.Database}, Transactions: in.Transactions, Boundary: in.Boundary}
	return StoreOutputs{UIDs: s, Rotation: s, Membership: s, Credentials: s, Factors: s, Bootstrap: s, Roles: s, SessionLock: s, InvitationIssuer: s}, nil
}

func BindProfileSource(db Database) (result api.ProfileSource, err error) {
	return store.Subjects{DB: db}, nil
}
