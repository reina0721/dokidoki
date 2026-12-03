package relationships

import (
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	wire "github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/internal/relations"
)

type Guard = wire.Guard
type Cookies = wire.Cookies
type JSON = wire.JSON
type Changes interface{ relations.Changes }
type Pages interface{ relations.Pages }

type HTTPInputs struct {
	Routes  transport.Routes
	Changes Changes
	Guard   Guard
	Cookies Cookies
	JSON    JSON
}

func RegisterMutations(in HTTPInputs) error {
	return wire.RegisterFollow(in.Routes, &relations.Mutations{Store: in.Changes}, in.Guard, in.Cookies, in.JSON)
}

type ListInputs struct {
	Routes  transport.Routes
	Pages   Pages
	Cookies Cookies
	JSON    JSON
}

func RegisterLists(in ListInputs) error {
	return wire.RegisterLists(in.Routes, &relations.Feed{Store: in.Pages}, in.Cookies, in.JSON)
}
