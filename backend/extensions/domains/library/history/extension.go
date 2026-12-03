package history

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	usecase "github.com/reina0721/dokidoki/backend/extensions/domains/library/history/internal/history"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/library/history/internal/http"
)

type Accounts = usecase.Accounts
type Cookies = httpapi.Cookies
type JSON = httpapi.JSON
type Validator = usecase.Validator
type Merges interface{ usecase.Merges }
type Filtering interface{ usecase.Filtering }
type MergeInputs struct {
	Routes     transport.Routes
	Accounts   Accounts
	Merges     Merges
	Validation Validator
	Cookies    Cookies
	JSON       JSON
	Admission  admission.Policy
	Clock      clock.Source
}

func RegisterMerge(in MergeInputs) error {
	s := usecase.Service{Accounts: in.Accounts, Merges: in.Merges, Validation: in.Validation, Policy: in.Admission, Clock: in.Clock}
	return (httpapi.Handlers{Service: s, Cookies: in.Cookies, JSON: in.JSON}).RegisterMerge(in.Routes)
}

type ListInputs struct {
	Lists    httpapi.ListWriter
	Routes   transport.Routes
	Accounts Accounts
	Query    Filtering
	Cookies  Cookies
	JSON     JSON
}

func RegisterFilter(in ListInputs) error {
	s := usecase.Service{Accounts: in.Accounts, Filter: in.Query}
	return (httpapi.Handlers{Service: s, Cookies: in.Cookies, JSON: in.JSON, Lists: in.Lists}).RegisterFilter(in.Routes)
}
