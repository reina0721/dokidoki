package comments

import (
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
	service := discussion.Service{Store: persistence.Discussion{DB: p.DB, Tx: p.Tx, Profiles: p.Profiles, Adapter: p.Adapter}, Read: p.Read, Accounts: p.Accounts, Videos: p.Videos, Blocking: p.Blocking, Validation: p.Validation}
	return httpapi.Register(out, service, p.Validation, p.Guard, p.Cookies, p.JSON)
}
