//go:build !dokidoki_independent_store

package comments

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/discussion"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/httpapi"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/persistence"
)

type Sender = persistence.Sender
type Accounts = discussion.Accounts
type Videos = discussion.Videos
type Blocking = discussion.Blocking
type Validator = httpapi.Validator
type Guard = httpapi.Guard
type Cookies = httpapi.Cookies
type JSON = httpapi.JSON
type Ports struct {
	DB         Database
	Adapter    Documents
	Tx         transaction.Transactor
	Profiles   Sender
	Read       Reader
	Accounts   Accounts
	Videos     Videos
	Blocking   Blocking
	Validation Validator
	Guard      Guard
	Cookies    Cookies
	JSON       JSON
}

func RegisterHTTP(out transport.Routes, p Ports) error {
	return BindHTTP(out, p.DB, p.Adapter, p.Tx, p.Profiles, p.Read, p.Accounts, p.Videos, p.Blocking, p.Validation, p.Guard, p.Cookies, p.JSON, nil)
}

// These registration signatures are used by applications built before clock and entropy injection.
func BindHTTP(out transport.Routes, db Database, adapter Documents, tx transaction.Transactor, profiles Sender, read Reader, accounts Accounts, videos Videos, blocking Blocking, validation Validator, guard Guard, cookies Cookies, json JSON, policy admission.Policy) error {
	return RegisterStoreHTTP(RouteInputs{
		Routes: out, Store: persistence.Discussion{DB: db, Adapter: adapter, Tx: tx, Profiles: profiles}, Page: persistence.Page{Legacy: read},
		Accounts: accounts, PostingAuthor: videos, Blocking: blocking, Validation: validation, Guard: guard, Cookies: cookies, JSON: json, Admission: policy,
	})
}
