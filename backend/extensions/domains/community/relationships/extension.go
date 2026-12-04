package relationships

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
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

type ChangesInputs struct {
	Writes       relations.WritePort
	Transactions transaction.Transactor
	Accounts     relations.Accounts
	SessionLock  relations.Locks
	Admission    admission.Policy
	Clock        clock.Source
}

func BindChanges(in ChangesInputs) (repo Changes, err error) {
	return &relations.Service{Writes: in.Writes, Tx: in.Transactions, Accounts: in.Accounts, Locks: in.SessionLock, Admission: in.Admission, Clock: in.Clock}, nil
}

type PagesInputs struct {
	Reader       relations.PagePort
	Transactions transaction.Transactor
	Accounts     relations.Accounts
	Privacy      relations.Privacy
}

func BindPages(in PagesInputs) (repo Pages, err error) {
	return &relations.Service{Reader: in.Reader, Tx: in.Transactions, Accounts: in.Accounts, Privacy: in.Privacy}, nil
}
