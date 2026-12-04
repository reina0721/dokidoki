package identitystorageembed_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts"
	acct "github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/mongo"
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
	account, err := accounts.BindStore(accounts.StoreInputs{Database: pool.Connection(), Transactions: pool})
	if err != nil {
		t.Fatal(err)
	}
	if err = pool.Within(ctx, func(tx context.Context) error {
		return account.Roles.SetRoles(tx, acct.Subject{UUID: "unknown"}, []string{"reader"}, 1)
	}); !acct.IsMissing(err) || !errors.Is(err, mongo.ErrNoDocuments) {
		t.Fatal("native and semantic absence", err)
	}
	var paths routes
	repo, err := invitations.BindRepository(invitations.RepositoryInputs{Database: pool.Connection(), Transactions: pool, Issuer: account.InvitationIssuer})
	if err != nil {
		t.Fatal(err)
	}
	if err = invitations.BindSources(invitations.HTTPInputs{Routes: &paths, Repository: repo, Decisions: guard{}}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(paths, []string{"POST /user/createInvitationCode", "GET /user/myInvitationCode", "POST /user/checkInvitationCode", "GET /user/getUserByInvitationCode"}) {
		t.Fatal(paths)
	}
	factors, err := verification.BindFactorStorage(verification.FactorStorageInputs{Database: pool.Connection(), Transactions: pool, Factors: account.Factors, Waiter: wait{}})
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := verification.BindRuntimeClock(verification.RuntimeInputs{Repository: factors})
	if err != nil {
		t.Fatal(err)
	}
	var sink unit
	templates, err := verification.RegisterTemplates(&sink)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = verification.BindMail(&sink, verification.MailSettings{}, runtime, templates, nil, nil); err != nil {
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
	ledger, err := verification.BindReceiptReview(pool.Connection())
	if err != nil {
		t.Fatal(err)
	}
	delivery, err := verification.BindDeliveryStore(verification.MailStorageInputs{Database: pool.Connection(), Transactions: pool, Waiter: wait{}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = verification.BindMailSender(verification.MailInputs{Units: &sink, Runtime: runtime, Templates: templates, Storage: delivery}); err != nil {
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
