package verificationtest

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
	settings "github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/devices"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/email"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/mailcopy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/proof"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store/factor"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

type Fixture struct {
	*devices.Actions
	Mail    *email.Sender
	Account *Account
	Capture *MailCapture
}

func New(t *testing.T) (*Fixture, datastore.Store) {
	t.Helper()
	ds := datastoretest.NewStore(t, "domains.verification", store.Schema())
	account := &Account{}
	r := factor.New(ds, account)
	p := proof.New(r, settings.Verification{})
	capture := &MailCapture{}
	m := &email.Sender{Service: p, Challenges: r, Mailer: capture, Templates: mailcopy.New()}
	return &Fixture{&devices.Actions{Service: p, Devices: r}, m, account, capture}, ds
}

type MailCapture struct {
	mu    sync.Mutex
	To    string
	Code  string
	Count int
	Fail  bool
}

func (m *MailCapture) SendVerification(_ context.Context, to string, subject, html string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Fail {
		return errors.New("simulated transport error")
	}
	match := regexp.MustCompile(`>([0-9]{6})<`).FindStringSubmatch(html)
	if len(match) != 2 || !strings.HasPrefix(subject, "DokiDoki") {
		return errors.New("bad mail rendering")
	}
	m.To, m.Code = to, match[1]
	m.Count++
	return nil
}

func (m *MailCapture) Deliver(ctx context.Context, input api.Message) (api.DeliveryResult, error) {
	return api.DeliveryResult{}, m.SendVerification(ctx, input.Recipient, input.Subject, input.HTML)
}
