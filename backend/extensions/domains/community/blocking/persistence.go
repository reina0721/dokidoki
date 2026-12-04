package blocking

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

type Connection = dbconn.Connection
type AccountDirectory = store.AccountDirectory
type ProfileCards = store.ProfileCards
type TagCards = store.TagCards

type StoreInputs struct {
	Connection   Connection
	Transactions transaction.Transactor
	Accounts     AccountDirectory
	Profiles     ProfileCards
	Tags         TagCards
	Observer     telemetry.Observer
}

func BindStore(in StoreInputs) (result api.Store, err error) {
	return &store.BlockStore{
		DB:       in.Connection,
		Tx:       in.Transactions,
		Accounts: in.Accounts,
		Profiles: in.Profiles,
		Tags:     in.Tags,
		Observer: in.Observer,
	}, nil
}

type ContentPolicyInputs struct {
	Connection Connection
	Observer   telemetry.Observer
}

func BindContentPolicy(in ContentPolicyInputs) (policy api.ContentPolicy, err error) {
	return store.Visibility{DB: in.Connection, Observer: in.Observer}, nil
}

type RelationsInputs struct {
	Connection Connection
}

func BindRelations(in RelationsInputs) (result api.Relations, err error) {
	return store.Visibility{DB: in.Connection}, nil
}
