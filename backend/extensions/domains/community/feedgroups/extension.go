package feedgroups

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/cover"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/list"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/members"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/records"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/review"
	"io"
)

type Repository interface {
	members.Store
	review.Store
	list.Store
}
type RouteInputs struct {
	Routes     transport.Routes
	Repository Repository
	Accounts   httpapi.Identity
	Images     cover.Signer
	Guard      httpapi.Guard
	Cookies    httpapi.Cookies
	JSON       httpapi.JSON
	Validation httpapi.DTOValidator
	Audit      audit.Recorder
	Admission  admission.Policy
	Random     io.Reader
}

func RegisterStoreHTTP(in RouteInputs) error {
	return (httpapi.Handler{Guard: in.Guard, Identity: in.Accounts, Cookies: in.Cookies, JSON: in.JSON, Validator: in.Validation, Admission: in.Admission,
		Members: members.Actions{Store: in.Repository, Random: in.Random}.Change, Review: review.Commands{Store: in.Repository, Audit: in.Audit}.Change,
		Cover: cover.Issuer{Images: in.Images}.Cover, List: list.Query{Store: in.Repository}.List}).Register(in.Routes)
}

type StoreInputs struct {
	Records    records.Store
	Accounts   records.Accounts
	References records.References
	Clock      clock.Source
}

func BindRepository(in StoreInputs) (result Repository, err error) {
	return records.Repository{Store: in.Records, Accounts: in.Accounts, References: in.References, Clock: in.Clock}, nil
}
