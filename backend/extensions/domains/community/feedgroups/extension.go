package feedgroups

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/cover"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/list"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/members"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/review"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/store"
)

type Database = store.Database

func RegisterAuthors(db Database) (api.Authors, error) { return &store.FeedGroups{Database: db}, nil }

type Accounts interface {
	store.Accounts
	httpapi.Identity
}
type Signer = cover.Signer
type Guard = httpapi.Guard
type Cookies = httpapi.Cookies
type JSON = httpapi.JSON
type Validator = httpapi.DTOValidator
type Ports struct {
	Database   Database
	Tx         transaction.Transactor
	Accounts   Accounts
	Images     Signer
	Guard      Guard
	Cookies    Cookies
	JSON       JSON
	Validation Validator
}

func RegisterHTTP(out transport.Routes, p Ports) error {
	s := &store.FeedGroups{Database: p.Database, Accounts: p.Accounts, Tx: p.Tx}
	return (httpapi.Handler{Guard: p.Guard, Identity: p.Accounts, Cookies: p.Cookies, JSON: p.JSON, Validator: p.Validation,
		Members: members.Actions{Store: s}.Change, Review: review.Commands{Store: s}.Change, Cover: cover.Issuer{Images: p.Images}.Cover, List: list.Query{Store: s}.List}).Register(out)
}
