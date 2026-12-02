package verification

import (
	"context"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
	settings "github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/challenge"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/devices"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/email"
	factorhttp "github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/mailcopy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/proof"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type AccountState = store.Accounts
type Database interface{ Database() *mongo.Database }
type Settings = settings.Verification
type JSON = factorhttp.JSON
type Cookies = factorhttp.Cookies
type repository struct {
	store.AccountReader
	*challenge.Challenges
	*devices.Devices
}
type Runtime struct {
	use     *proof.Service
	repo    *repository
	devices *devices.Actions
}

type State = factorhttp.State

func Load(ctx context.Context, s configport.Section) (Settings, error) { return settings.Load(ctx, s) }
func RegisterRuntime(cfg Settings, db Database, tx transaction.Transactor, accounts AccountState) (*Runtime, error) {
	ch := &challenge.Challenges{DB: db, Tx: tx}
	ds := &devices.Devices{DB: db, Tx: tx, Accounts: accounts, Challenges: ch}
	repo := &repository{store.AccountReader{Accounts: accounts}, ch, ds}
	use := proof.New(repo, cfg)
	return &Runtime{use: use, repo: repo, devices: &devices.Actions{Service: use, Devices: repo}}, nil
}

func RegisterProof(r *Runtime) (api.Proofs, error) { return devices.NewProofs(r.devices), nil }

type Templates struct{ library *mailcopy.Catalog }

func RegisterTemplates(out spi.UnitSink) (*Templates, error) {
	lib := mailcopy.New()
	err := out.Add(host.Unit{ID: "domains.verification.templates", Init: func(context.Context, host.ResourceScope, host.TaskScope) error { return lib.Validate() }})
	return &Templates{library: lib}, err
}

type Sender struct{ sender *email.Sender }

func RegisterMail(p *Runtime, t *Templates, m api.Mailer) (*Sender, error) {
	return &Sender{&email.Sender{Service: p.use, Challenges: p.repo, Templates: t.library, Mailer: m}}, nil
}
func RegisterHTTP(out transport.Routes, state State, p *Runtime, s *Sender, j JSON, c Cookies) error {
	return factorhttp.Add(out, j, c, state, p.devices, s.sender)
}

type Setup = struct {
	ID       string
	Order    int
	Suborder int
	Ensure   func(context.Context, *mongo.Database) error
}
type Setups interface{ AddSetup(Setup) error }
type Indexes = store.Indexes

func RegisterSetup(out Setups, indexes Indexes) error {
	return out.AddSetup(Setup{ID: "factors", Order: 30, Ensure: func(ctx context.Context, db *mongo.Database) error {
		return store.EnsureUserFactorIndexes(ctx, db, indexes)
	}})
}
