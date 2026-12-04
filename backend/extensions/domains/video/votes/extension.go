package votes

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/internal/ballot"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/internal/httpapi"
)

type ReadStore interface{ ballot.Counts }
type WriteStore = ballot.VoteStore
type Guard = httpapi.Guard
type Cookies = httpapi.Cookies
type JSON = httpapi.JSON

type SummaryInputs struct {
	Store    ReadStore
	Accounts ballot.Accounts
}

func SelectSummary(in SummaryInputs) (result api.Reader, err error) {
	return ballot.Summary{Accounts: ballot.SubjectViewer{Accounts: in.Accounts}, Counts: in.Store}, nil
}

type StoreInputs struct {
	Facts        ballot.Facts
	Transactions transaction.Transactor
	SessionLock  ballot.SessionLock
	Clock        clock.Source
}

func BindVoteWriter(in StoreInputs) (writer WriteStore, err error) {
	return ballot.Ledger{Facts: in.Facts, Tx: in.Transactions, Locks: in.SessionLock, Clock: in.Clock}, nil
}

type RouteInputs struct {
	Routes  transport.Routes
	Store   WriteStore
	Guard   Guard
	Cookies Cookies
	JSON    JSON
}

func RegisterStoreHTTP(in RouteInputs) error {
	return httpapi.Register(in.Routes, ballot.Ballot{Store: in.Store}, in.Guard, in.Cookies, in.JSON)
}
