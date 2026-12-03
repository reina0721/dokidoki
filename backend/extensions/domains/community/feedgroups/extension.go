package feedgroups

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/cover"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/list"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/members"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/review"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/store"
	"io"
)

type StableKeys = store.StableKeys

type Database = store.Database

func RegisterAuthors(db Database) (result api.Authors, bindErr error) {
	return &store.FeedGroups{Database: db}, nil
}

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
	return registerHTTP(out, p, nil, nil, nil, nil, nil)
}

type HTTPInputs struct {
	Routes       transport.Routes
	Database     Database
	Transactions transaction.Transactor
	Accounts     Accounts
	Images       Signer
	Guard        Guard
	Cookies      Cookies
	JSON         JSON
	Validation   Validator
	Audit        audit.Recorder
	Admission    admission.Policy
	StableKeys   StableKeys
	Clock        clock.Source
	Random       io.Reader
}

func BindSourcesHTTP(in HTTPInputs) error {
	return registerHTTP(in.Routes, Ports{Database: in.Database, Tx: in.Transactions, Accounts: in.Accounts, Images: in.Images, Guard: in.Guard, Cookies: in.Cookies, JSON: in.JSON, Validation: in.Validation}, in.Audit, in.Admission, in.StableKeys, in.Clock, in.Random)
}

func registerHTTP(out transport.Routes, p Ports, recorder audit.Recorder, policy admission.Policy, keys StableKeys, source clock.Source, random io.Reader) error {
	s := &store.FeedGroups{Clock: source, Keys: keys, Database: p.Database, Accounts: p.Accounts, Tx: p.Tx}
	return (httpapi.Handler{Guard: p.Guard, Identity: p.Accounts, Cookies: p.Cookies, JSON: p.JSON, Validator: p.Validation, Admission: policy,
		Members: members.Actions{Store: s, Random: random}.Change, Review: review.Commands{Store: s, Audit: recorder}.Change, Cover: cover.Issuer{Images: p.Images}.Cover, List: list.Query{Store: s}.List}).Register(out)
}

// These registration signatures are used by applications built before clock and entropy injection.
func BindHTTP(out transport.Routes, db Database, tx transaction.Transactor, accounts Accounts, images Signer, guard Guard, cookies Cookies, json JSON, validation Validator, recorder audit.Recorder) error {
	return BindAdmission(out, db, tx, accounts, images, guard, cookies, json, validation, recorder, nil)
}

func BindAdmission(out transport.Routes, db Database, tx transaction.Transactor, accounts Accounts, images Signer, guard Guard, cookies Cookies, json JSON, validation Validator, recorder audit.Recorder, policy admission.Policy) error {
	return BindSourcesHTTP(HTTPInputs{
		Routes:       out,
		Database:     db,
		Transactions: tx,
		Accounts:     accounts,
		Images:       images,
		Guard:        guard,
		Cookies:      cookies,
		JSON:         json,
		Validation:   validation,
		Audit:        recorder,
		Admission:    policy,
	})
}
