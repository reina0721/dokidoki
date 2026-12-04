package mongo

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/discussion"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/store/mongo"
)

type Database = persistence.Database
type Documents = persistence.Documents

type PageInputs struct {
	Incoming persistence.Incoming
	Profiles persistence.ProfileSource

	Database  Database
	Documents Documents
	Blocking  persistence.Policy
	Observer  telemetry.Observer
}

func BindPage(in PageInputs) (result api.PageReader, err error) {
	return persistence.Page{Legacy: persistence.List{DB: in.Database, Adapter: in.Documents, Incoming: in.Incoming, Profiles: in.Profiles, Policy: in.Blocking, Observer: in.Observer}}, nil
}

type StoreInputs struct {
	Database     Database
	Documents    Documents
	Transactions transaction.Transactor
	Profiles     discussion.Sender
	Clock        clock.Source
}

type WriteStore interface{ discussion.Store }

func BindStore(in StoreInputs) (store WriteStore, err error) {
	return discussion.Writes{Records: persistence.Discussion{DB: in.Database, Adapter: in.Documents, Tx: in.Transactions, Clock: in.Clock}, Transactions: in.Transactions, Profiles: in.Profiles, Clock: in.Clock}, nil
}
