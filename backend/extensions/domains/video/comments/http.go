package comments

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/discussion"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/httpapi"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/persistence"
)

type Sequence = persistence.Sequence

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
	return registerHTTP(out, p, nil, nil, nil)
}

type HTTPInputs struct {
	Routes        transport.Routes
	Database      Database
	Documents     Documents
	Transactions  transaction.Transactor
	Profiles      Sender
	Comments      Reader
	Accounts      Accounts
	PostingAuthor Videos
	Blocking      Blocking
	Validation    Validator
	Guard         Guard
	Cookies       Cookies
	JSON          JSON
	Admission     admission.Policy
	Sequence      Sequence
	Clock         clock.Source
}

func BindSourcesHTTP(in HTTPInputs) error {
	return registerHTTP(in.Routes, Ports{DB: in.Database, Adapter: in.Documents, Tx: in.Transactions, Profiles: in.Profiles, Read: in.Comments, Accounts: in.Accounts, Videos: in.PostingAuthor, Blocking: in.Blocking, Validation: in.Validation, Guard: in.Guard, Cookies: in.Cookies, JSON: in.JSON}, in.Admission, in.Sequence, in.Clock)
}
func registerHTTP(out transport.Routes, p Ports, policy admission.Policy, sequence Sequence, source clock.Source) error {
	service := discussion.Service{Admission: policy, Store: persistence.Discussion{Clock: source, Sequence: persistence.SequenceFor(sequence), DB: p.DB, Tx: p.Tx, Profiles: p.Profiles, Adapter: p.Adapter}, Read: p.Read, Accounts: p.Accounts, Videos: p.Videos, Blocking: p.Blocking, Validation: p.Validation}
	return httpapi.Register(out, service, p.Validation, p.Guard, p.Cookies, p.JSON)
}

// These registration signatures are used by applications built before clock and entropy injection.
func BindHTTP(out transport.Routes, db Database, adapter Documents, tx transaction.Transactor, profiles Sender, read Reader, accounts Accounts, videos Videos, blocking Blocking, validation Validator, guard Guard, cookies Cookies, json JSON, policy admission.Policy) error {
	return BindSourcesHTTP(HTTPInputs{
		Routes:        out,
		Database:      db,
		Documents:     adapter,
		Transactions:  tx,
		Profiles:      profiles,
		Comments:      read,
		Accounts:      accounts,
		PostingAuthor: videos,
		Blocking:      blocking,
		Validation:    validation,
		Guard:         guard,
		Cookies:       cookies,
		JSON:          json,
		Admission:     policy,
	})
}
