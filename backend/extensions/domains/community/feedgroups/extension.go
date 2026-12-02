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
	return registerHTTP(out, p, nil, nil, nil, nil, nil)
}

func BindHTTP(out transport.Routes, db Database, tx transaction.Transactor, accounts Accounts, images Signer, guard Guard, cookies Cookies, json JSON, validation Validator, recorder audit.Recorder) error {
	return BindAdmission(out, db, tx, accounts, images, guard, cookies, json, validation, recorder, nil)
}

func BindAdmission(out transport.Routes, db Database, tx transaction.Transactor, accounts Accounts, images Signer, guard Guard, cookies Cookies, json JSON, validation Validator, recorder audit.Recorder, policy admission.Policy) error {
	return BindSourcesHTTP(out, db, tx, accounts, images, guard, cookies, json, validation, recorder, policy, nil, nil, nil)
}

func BindSourcesHTTP(out transport.Routes, db Database, tx transaction.Transactor, accounts Accounts, images Signer, guard Guard, cookies Cookies, json JSON, validation Validator, recorder audit.Recorder, policy admission.Policy, keys StableKeys, source clock.Source, random io.Reader) error {
	return registerHTTP(out, Ports{Database: db, Tx: tx, Accounts: accounts, Images: images, Guard: guard, Cookies: cookies, JSON: json, Validation: validation}, recorder, policy, keys, source, random)
}

func registerHTTP(out transport.Routes, p Ports, recorder audit.Recorder, policy admission.Policy, keys StableKeys, source clock.Source, random io.Reader) error {
	s := &store.FeedGroups{Clock: source, Keys: keys, Database: p.Database, Accounts: p.Accounts, Tx: p.Tx}
	return (httpapi.Handler{Guard: p.Guard, Identity: p.Accounts, Cookies: p.Cookies, JSON: p.JSON, Validator: p.Validation, Admission: policy,
		Members: members.Actions{Store: s, Random: random}.Change, Review: review.Commands{Store: s, Audit: recorder}.Change, Cover: cover.Issuer{Images: p.Images}.Cover, List: list.Query{Store: s}.List}).Register(out)
}
