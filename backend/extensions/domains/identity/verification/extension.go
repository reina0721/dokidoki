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
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
	settings "github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/devices"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/email"
	factorhttp "github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/mailcopy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/maillocale"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/proof"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type Settings = settings.Verification
type AccountPasswords = devices.AccountPasswords
type JSON = factorhttp.JSON
type Cookies = factorhttp.Cookies
type State = factorhttp.State
type Runtime struct {
	use     *proof.Service
	repo    api.FactorStorage
	devices *devices.Actions
}

func Load(ctx context.Context, s configport.Section) (Settings, error) { return settings.Load(ctx, s) }

type RuntimeInputs struct {
	Settings   Settings
	Repository api.FactorStorage
	Audit      audit.Recorder
	Clock      clock.Source
}

func BindRuntimeClock(in RuntimeInputs) (result *Runtime, err error) {
	if in.Repository == nil {
		return nil, errors.New("verification storage missing")
	}
	use := proof.New(in.Repository, in.Settings)
	if in.Clock != nil {
		use.Now = in.Clock.Now
	}
	use.Audit = in.Audit
	return &Runtime{use: use, repo: in.Repository, devices: &devices.Actions{Service: use, Devices: in.Repository}}, nil
}

func RegisterProof(r *Runtime) (result api.Proofs, err error) {
	return devices.NewProofs(r.devices), nil
}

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
	return BindTemplates(TemplateInputs{Units: out})
}

type TemplateInputs struct {
	Units    spi.UnitSink
	Renderer expression.Renderer
}

func BindTemplates(in TemplateInputs) (result *Templates, err error) {
	t := new(Templates)
	unit := host.Unit{ID: "domains.verification.templates"}
	if in.Renderer == nil {
		local := mailcopy.New()
		t.library.Store(local)
		unit.Init = func(context.Context, host.ResourceScope, host.TaskScope) error { return local.Validate() }
	} else {
		unit.Init = func(context.Context, host.ResourceScope, host.TaskScope) error {
			view, err := in.Renderer.Scope(mailcopy.ResourceID)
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
	return t, in.Units.Add(unit)
}

type Sender struct{ sender *email.Sender }

func RegisterMail(p *Runtime, t *Templates, m api.Mailer) (*Sender, error) {
	return newSender(p, t, legacyDelivery(m, false)), nil
}

func newSender(p *Runtime, t *Templates, m api.Delivery) *Sender {
	return &Sender{&email.Sender{Service: p.use, Challenges: p.repo, Templates: mailTemplates{t}, Mailer: m}}
}

func RegisterHTTP(out transport.Routes, state State, p *Runtime, s *Sender, j JSON, c Cookies) error {
	return BindHTTPSources(HTTPInputs{
		Routes: out, Proofs: state, Runtime: p, Sender: s, JSON: j, Cookies: c,
	})
}

type HTTPInputs struct {
	Routes      transport.Routes
	Proofs      State
	Runtime     *Runtime
	Sender      *Sender
	JSON        JSON
	Cookies     Cookies
	Passwords   AccountPasswords
	Admission   admission.Policy
	Random      entropy.Generator
	RandomBytes io.Reader
}

func BindHTTPSources(in HTTPInputs) error {
	deviceActions := *in.Runtime.devices
	deviceActions.Random = in.Random
	deviceActions.Bytes = in.RandomBytes
	deviceActions.Passwords = in.Passwords
	deviceActions.Admission = in.Admission
	send := *in.Sender.sender
	send.Random = in.Random
	send.Admission = in.Admission
	return factorhttp.Add(in.Routes, in.JSON, in.Cookies, in.Proofs, &deviceActions, &send)
}
