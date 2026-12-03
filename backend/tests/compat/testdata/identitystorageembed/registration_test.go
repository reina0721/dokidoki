package identitystorageembed_test

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts"
	acct "github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification"
	verify "github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

var (
	_ func(accounts.Database, transaction.Transactor) (acct.CredentialStore, acct.Factors, acct.Bootstrap, acct.Roles, acct.SessionLock, acct.InvitationIssuer, error)                                         = accounts.RegisterStore
	_ func(transport.Routes, invitations.Dependencies) error                                                                                                                                                   = invitations.RegisterHTTP
	_ func(verification.Settings, verification.Database, transaction.Transactor, verification.AccountState) (*verification.Runtime, error)                                                                     = verification.RegisterRuntime
	_ func(verification.Database) (*verification.DeliveryStatements, error)                                                                                                                                    = verification.RegisterDeliveryStatements
	_ func(spi.UnitSink, verification.MailSettings, *verification.Runtime, *verification.Templates, verify.Mailer, *slog.Logger, clock.Waiter) (*verification.Sender, error)                                   = verification.BindMailWait
	_ func(spi.UnitSink, verification.MailSettings, *verification.Runtime, *verification.Templates, verify.Mailer, *slog.Logger, clock.Waiter, *verification.DeliveryStatements) (*verification.Sender, error) = verification.BindReliableMail
)

type routes []string

func (r *routes) AddRoute(route transport.Route) error { *r = append(*r, route.ID); return nil }

type guard struct{}

func (guard) Protect(bool, func(http.ResponseWriter), func(http.ResponseWriter, *http.Request, invitations.Subject) (func(), bool)) http.HandlerFunc {
	return http.NotFound
}

type unit struct{ host.Unit }

func (u *unit) Add(v host.Unit) error { u.Unit = v; return nil }

type wait struct{}

func (wait) Wait(ctx context.Context, _ time.Duration) error { return ctx.Err() }

func TestHistoricalIdentityEmbeddingSelectsOneAccountPoolAndReceiptMode(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, time.Minute)
	pool := mongoadapters.ForDatabase(db)
	_, factors, _, roles, _, _, err := accounts.RegisterStore(pool, pool)
	if err != nil {
		t.Fatal(err)
	}
	if err = pool.Within(ctx, func(tx context.Context) error {
		return roles.SetRoles(tx, acct.Subject{UUID: "unknown"}, []string{"reader"}, 1)
	}); !acct.IsMissing(err) || !errors.Is(err, mongo.ErrNoDocuments) {
		t.Fatal("native and semantic absence", err)
	}
	var paths routes
	if err = invitations.RegisterHTTP(&paths, invitations.Dependencies{DB: pool, Tx: pool, Guard: guard{}}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(paths, []string{"POST /user/createInvitationCode", "GET /user/myInvitationCode", "POST /user/checkInvitationCode", "GET /user/getUserByInvitationCode"}) {
		t.Fatal(paths)
	}
	runtime, err := verification.RegisterRuntime(verification.Settings{}, pool, pool, factors)
	if err != nil {
		t.Fatal(err)
	}
	var sink unit
	templates, err := verification.RegisterTemplates(&sink)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = verification.BindMailWait(&sink, verification.MailSettings{}, runtime, templates, nil, nil, wait{}); err != nil {
		t.Fatal(err)
	}
	if err = sink.Init(ctx, nil, nil); err != nil {
		t.Fatal(err)
	}
	haveReceipts := func(want bool) {
		t.Helper()
		names, err := db.ListCollectionNames(ctx, map[string]string{})
		if err != nil || slices.Contains(names, "verification-delivery-statements") != want {
			t.Fatal("receipt mode", names, err)
		}
	}
	haveReceipts(false)
	ledger, err := verification.RegisterDeliveryStatements(pool)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = verification.BindReliableMail(&sink, verification.MailSettings{}, runtime, templates, nil, nil, wait{}, ledger); err != nil {
		t.Fatal(err)
	}
	if err = sink.Init(ctx, nil, nil); err != nil {
		t.Fatal(err)
	}
	haveReceipts(true)
	items, err := ledger.Pending(ctx, time.Now(), "")
	if err != nil || len(items) != 0 {
		t.Fatal(items, err)
	}
}
