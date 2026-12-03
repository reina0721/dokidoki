//go:build !dokidoki_independent_store

package blocking

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/api"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/store"
)

type MutationInputs struct {
	Database     Database
	Transactions transaction.Transactor
	Accounts     Accounts
	SessionLock  SessionLock
	Documents    Adapters
	Admission    admission.Policy
	Clock        clock.Source
}

func BindMutations(in MutationInputs) (result Writes, err error) {
	return &store.Blocks{DB: in.Database, Tx: in.Transactions, Accounts: in.Accounts, Locks: in.SessionLock, Adapters: in.Documents, Admission: in.Admission, Clock: in.Clock}, nil
}

type MongoListInputs struct {
	Database  store.Database
	Documents store.Adapters
	Observer  telemetry.Observer
}

func BindMongoList(in MongoListInputs) (reader Lists, err error) {
	query := &store.Blocks{DB: in.Database, Adapters: in.Documents, Observer: in.Observer, Profiles: store.ListJoins{}, Tags: store.ListJoins{}}
	return query, nil
}

func BindContentPolicy(in VisibilityInputs) (policy api.ContentPolicy, err error) {
	return struct{ api.ContentPolicy }{store.Visibility{DB: in.Database, Accounts: in.Accounts, Observer: in.Observer}}, nil
}

type RelationInputs struct{ Database store.Database }

func BindRelations(in RelationInputs) (result api.Relations, err error) {
	return struct{ api.Relations }{store.Visibility{DB: in.Database}}, nil
}
