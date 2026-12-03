//go:build !dokidoki_independent_store

package comments

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/persistence"
)

type Database = persistence.Database
type Documents = persistence.Documents
type CommentFilter = persistence.CommentFilter
type ProfileLookup = persistence.ProfileLookup

type Reader = api.Reader

func RegisterRead(db Database, adapter Documents, blocking CommentFilter, profiles ProfileLookup) (api.Reader, error) {
	return persistence.List{DB: db, Adapter: adapter, Blocking: blocking, Profiles: profiles}, nil
}

type PageInputs struct {
	Database  Database
	Documents Documents
	Blocking  persistence.Policy
	Observer  telemetry.Observer
}

func BindPage(in PageInputs) (result PageReader, err error) {
	return persistence.Page{Legacy: persistence.List{DB: in.Database, Adapter: in.Documents, Policy: in.Blocking, Observer: in.Observer}}, nil
}

type StoreInputs struct {
	Database     Database
	Documents    Documents
	Transactions transaction.Transactor
	Profiles     Sender
	Clock        clock.Source
}

func BindStore(in StoreInputs) (store WriteStore, err error) {
	return persistence.Discussion{DB: in.Database, Adapter: in.Documents, Tx: in.Transactions, Profiles: in.Profiles, Clock: in.Clock}, nil
}
