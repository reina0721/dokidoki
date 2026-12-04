package blocking

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

type Identity = store.AccountReader
type VisibilityInputs struct {
	Connection dbconn.Connection
	Accounts   Identity
	Observer   telemetry.Observer
}
type MutationInputs struct {
	Connection   dbconn.Connection
	Transactions transaction.Transactor
	Accounts     store.Targets
	SessionLock  store.Locks
	Admission    admission.Policy
	Clock        clock.Source
}

func BindMutations(in MutationInputs) (result Writes, err error) {
	return struct{ Writes }{store.NewMutations(in.Connection, in.Transactions, in.Accounts, in.SessionLock, in.Admission, in.Clock)}, nil
}

type ListReaderInputs struct {
	Connection dbconn.Connection
	Observer   telemetry.Observer
}

func BindList(in ListReaderInputs) (reader Lists, err error) {
	query := store.NewList(in.Connection, in.Observer)
	return struct{ Lists }{query}, nil
}

func BindContentPolicy(in VisibilityInputs) (policy api.ContentPolicy, err error) {
	return struct{ api.ContentPolicy }{store.NewVisibility(in.Connection, in.Accounts, in.Observer)}, nil
}

type RelationInputs struct{ Connection dbconn.Connection }

func BindRelations(in RelationInputs) (result api.Relations, err error) {
	return struct{ api.Relations }{store.NewVisibility(in.Connection, nil, nil)}, nil
}
