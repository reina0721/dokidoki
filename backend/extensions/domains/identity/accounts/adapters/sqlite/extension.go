// Package sqlite binds the accounts owner's SQLite provider to a selected release.
package sqlite

import (
	"errors"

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
