package blocking

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/api"
	wire "github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/list"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/mutation"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/rules"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/visibility"
)

type Writes interface{ mutation.Store }

type Lists interface{ list.Reader }
type ActionInputs struct {
	Routes    transport.Routes
	Mutations Writes
	Patterns  rules.Pattern
	Cookies   wire.Cookies
	JSON      wire.JSON
}

func RegisterActions(in ActionInputs) error {
	return wire.RegisterMutations(in.Routes, mutation.Actions{Store: in.Mutations, Patterns: in.Patterns}, in.Cookies, in.JSON)
}

type ListInputs struct {
	Routes   transport.Routes
	Lists    Lists
	Accounts rules.Identity
	Cookies  wire.Cookies
	JSON     wire.JSON
}

func RegisterListHTTP(in ListInputs) error {
	return wire.RegisterList(in.Routes, list.Query{Store: in.Lists, Identity: in.Accounts}, in.Cookies, in.JSON)
}

type Identity interface{ visibility.AccountReader }
type MutationInputs struct {
	Writes       mutation.RuleWrites
	Transactions transaction.Transactor
	Accounts     mutation.Targets
	SessionLock  mutation.Locks
	Admission    admission.Policy
	Clock        clock.Source
}

func BindMutations(in MutationInputs) (result Writes, err error) {
	return &mutation.Writer{Rules: in.Writes, Tx: in.Transactions, Accounts: in.Accounts, Locks: in.SessionLock, Admission: in.Admission, Clock: in.Clock}, nil
}

type VisibilityInputs struct {
	Rules    visibility.Reader
	Accounts Identity
	Observer telemetry.Observer
}

func BindContentPolicy(in VisibilityInputs) (policy api.ContentPolicy, err error) {
	return visibility.Policy{Rules: in.Rules, Accounts: in.Accounts, Observer: in.Observer}, nil
}
