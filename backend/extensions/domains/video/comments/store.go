package comments

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	persistence "github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

type PageInputs struct {
	Connection dbconn.Connection
	Blocking   persistence.Policy
	Observer   telemetry.Observer
}

func BindPage(in PageInputs) (result PageReader, err error) {
	return persistence.NewPage(in.Connection, in.Blocking, in.Observer), nil
}

type StoreInputs struct {
	Connection   dbconn.Connection
	Transactions transaction.Transactor
	Profiles     Sender
	Clock        clock.Source
}

func BindStore(in StoreInputs) (store WriteStore, err error) {
	return persistence.NewDiscussion(in.Connection, in.Transactions, in.Profiles, in.Clock), nil
}

type Sender = persistence.Sender
