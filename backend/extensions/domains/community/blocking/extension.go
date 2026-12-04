package blocking

import (
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	wire "github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/list"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/mutation"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/rules"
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
