//go:build !dokidoki_independent_store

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
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/store"
)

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
	return BindAdmission(out, p.Database, p.Tx, p.Accounts, p.Images, p.Guard, p.Cookies, p.JSON, p.Validation, nil, nil)
}

// These registration signatures are used by applications built before clock and entropy injection.
func BindHTTP(out transport.Routes, db Database, tx transaction.Transactor, accounts Accounts, images Signer, guard Guard, cookies Cookies, json JSON, validation Validator, recorder audit.Recorder) error {
	return BindAdmission(out, db, tx, accounts, images, guard, cookies, json, validation, recorder, nil)
}

func BindAdmission(out transport.Routes, db Database, tx transaction.Transactor, accounts Accounts, images Signer, guard Guard, cookies Cookies, json JSON, validation Validator, recorder audit.Recorder, policy admission.Policy) error {
	return RegisterStoreHTTP(RouteInputs{
		Routes: out, Repository: &store.FeedGroups{Database: db, Tx: tx, Accounts: accounts}, Accounts: accounts, Images: images,
		Guard: guard, Cookies: cookies, JSON: json, Validation: validation, Audit: recorder, Admission: policy,
	})
}

func BindAuthors(db Database) (result api.Authors, err error) {
	return store.Authors{Groups: &store.FeedGroups{Database: db}}, nil
}

type StoreInputs struct {
	References   store.AssetReferences
	Database     Database
	Transactions transaction.Transactor
	Accounts     store.Accounts
	Clock        clock.Source
}

func BindRepository(in StoreInputs) (result Repository, err error) {
	return &store.FeedGroups{References: in.References, Database: in.Database, Tx: in.Transactions, Accounts: in.Accounts, Clock: in.Clock}, nil
}
