package votes

import (
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/internal/ballot"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/internal/httpapi"
)

type ReadStore interface {
	ballot.Viewer
	ballot.Counts
}
type WriteStore = ballot.VoteStore
type Guard = httpapi.Guard
type Cookies = httpapi.Cookies
type JSON = httpapi.JSON

func SelectSummary(store ReadStore) (result api.Reader, err error) {
	return ballot.Summary{Accounts: store, Counts: store}, nil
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
