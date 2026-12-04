package verificationtest

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store/mongo/testdata/independent"
	"regexp"
	"strings"
	"sync"
	"testing"

	settings "github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/devices"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/email"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/mailcopy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/proof"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store/mongo/factor"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store/mongo/model"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Fixture struct {
	*devices.Actions
	Mail    *email.Sender
	Account *Account
	Capture *MailCapture
}

type backend interface {
	Database() *mongo.Database
	Within(context.Context, func(context.Context) error) error
	store.Indexes
}

func New[T backend](t *testing.T, adapt func(*mongo.Database) T) (*Fixture, *mongo.Database) {
	t.Helper()
	_, db := mongotest.MongoDatabase(t, 0)
	mongoFixture := adapt(db)
	if err := store.EnsureUserFactorIndexes(t.Context(), db, mongoFixture); err != nil {
		t.Fatal(err)
	}
	account := &Account{}
	r := factor.New(mongoFixture, mongoFixture, account, independent.Boundary{Transactor: mongoFixture})
	p := proof.New(r, settings.Verification{})
	capture := &MailCapture{}
	m := &email.Sender{Service: p, Challenges: r, Mailer: capture, Templates: mailcopy.New()}
	return &Fixture{&devices.Actions{Service: p, Devices: r}, m, account, capture}, db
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
