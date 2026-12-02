package verification

import (
	"context"
	"errors"
	"io"
	"sync/atomic"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/expression"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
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
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/maillocale"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/proof"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type AccountState = store.Accounts
type Database interface{ Database() *mongo.Database }
type Settings = settings.Verification
type AccountPasswords = devices.AccountPasswords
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
	return BindRuntime(cfg, db, tx, accounts, nil)
}

func BindRuntime(cfg Settings, db Database, tx transaction.Transactor, accounts AccountState, recorder audit.Recorder) (*Runtime, error) {
	return BindRuntimeClock(cfg, db, tx, accounts, recorder, nil)
}

func BindRuntimeClock(cfg Settings, db Database, tx transaction.Transactor, accounts AccountState, recorder audit.Recorder, wall clock.Source) (*Runtime, error) {
	ch := &challenge.Challenges{DB: db, Tx: tx}
	ds := &devices.Devices{DB: db, Tx: tx, Accounts: accounts, Challenges: ch}
	repo := &repository{store.AccountReader{Accounts: accounts}, ch, ds}
	use := proof.New(repo, cfg)
	if wall != nil {
		use.Now = wall.Now
	}
	use.Audit = recorder
	return &Runtime{use: use, repo: repo, devices: &devices.Actions{Service: use, Devices: repo}}, nil
}

func RegisterProof(r *Runtime) (api.Proofs, error) { return devices.NewProofs(r.devices), nil }

type Resources interface {
	AddResource(expression.Resource) error
}

func RegisterResources(out Resources) error {
	return out.AddResource(mailcopy.Resource())
}

type Email = api.Email
type Templates struct {
	library atomic.Pointer[mailcopy.Catalog]
}

// RenderVerificationEmail exposes the verification namespace without giving
// callers access to templates belonging to other resource owners.
func (t *Templates) RenderVerificationEmail(locale, scenario, code string) (Email, error) {
	return mailTemplates{t}.RenderMail(maillocale.Select(locale), scenario, code, 0, false)
}

// mailTemplates carries the typed request through the internal sending path.
type mailTemplates struct{ templates *Templates }

func (m mailTemplates) RenderMail(language maillocale.Choice, scenario, code string, ttl time.Duration, effectiveExpiry bool) (Email, error) {
	library := m.templates.library.Load()
	if library == nil {
		return Email{}, errors.New("verification templates not ready")
	}
	return library.RenderMail(language, scenario, code, ttl, effectiveExpiry)
}

func RegisterTemplates(out spi.UnitSink) (*Templates, error) {
	return BindTemplates(out, nil)
}

func BindTemplates(out spi.UnitSink, renderer expression.Renderer) (*Templates, error) {
	t := new(Templates)
	unit := host.Unit{ID: "domains.verification.templates"}
	if renderer == nil {
		local := mailcopy.New()
		t.library.Store(local)
		unit.Init = func(context.Context, host.ResourceScope, host.TaskScope) error { return local.Validate() }
	} else {
		unit.Init = func(context.Context, host.ResourceScope, host.TaskScope) error {
			view, err := renderer.Scope(mailcopy.ResourceID)
			if err != nil {
				return err
			}
			if view == nil {
				return errors.New("verification template scope unavailable")
			}
			t.library.Store(mailcopy.FromView(view))
			return nil
		}
	}
	return t, out.Add(unit)
}

type Sender struct{ sender *email.Sender }

func RegisterMail(p *Runtime, t *Templates, m api.Mailer) (*Sender, error) {
	return &Sender{&email.Sender{Service: p.use, Challenges: p.repo, Templates: mailTemplates{t}, Mailer: m}}, nil
}
func RegisterHTTP(out transport.Routes, state State, p *Runtime, s *Sender, j JSON, c Cookies) error {
	return BindHTTP(out, state, p, s, j, c, nil, nil)
}

func BindHTTP(out transport.Routes, state State, p *Runtime, s *Sender, j JSON, c Cookies, passwords AccountPasswords, policy admission.Policy) error {
	return BindHTTPSources(out, state, p, s, j, c, passwords, policy, nil, nil)
}

func BindHTTPSources(out transport.Routes, state State, p *Runtime, s *Sender, j JSON, c Cookies, passwords AccountPasswords, policy admission.Policy, random entropy.Generator, bytes io.Reader) error {
	deviceActions := *p.devices
	deviceActions.Random = random
	deviceActions.Bytes = bytes
	deviceActions.Passwords = passwords
	deviceActions.Admission = policy
	send := *s.sender
	send.Random = random
	send.Admission = policy
	return factorhttp.Add(out, j, c, state, &deviceActions, &send)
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
