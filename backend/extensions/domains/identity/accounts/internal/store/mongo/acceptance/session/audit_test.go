package acceptance_test

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/security"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/session"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/store/mongo"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type auditCapture struct{ events []audit.Event }

func (c *auditCapture) Record(_ context.Context, e audit.Event) error {
	c.events = append(c.events, e)
	return audit.ErrUnconfirmed
}

func TestLogoutAuditRequiresCommittedSessionMatch(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	const actor = "verified-account"
	const opaque = "private-session"
	_, err := db.Collection("user-auths").InsertOne(ctx, bson.M{"UUID": actor, "token": opaque})
	if err != nil {
		t.Fatal(err)
	}
	capture := new(auditCapture)
	repo := store.New(mongoadapters.ForDatabase(db), nil)
	s := session.Accounts{Rotation: repo, Store: repo, Audit: capture}
	for _, tc := range []struct {
		token string
		want  audit.Outcome
	}{
		{"other-private-token", audit.Unchanged}, {opaque, audit.Succeeded}, {opaque, audit.Unchanged},
	} {
		before := len(capture.events)
		reply := s.Logout(ctx, actor, tc.token)
		if reply.State != security.LoggedOut || len(capture.events) != before+1 {
			t.Fatal("logout wire or event count changed")
		}
		event := capture.events[before]
		verified := audit.Reference{}
		object := audit.Reference{}
		if tc.want == audit.Succeeded {
			verified = audit.UUID(actor)
			object = audit.Ref("account", actor)
		}
		if event.Action.String() != "accounts.logout" || event.Outcome != tc.want || event.Actor != verified || event.Object != object {
			t.Fatal("logout made an unsupported attribution or outcome", event)
		}
	}
	n, err := db.Collection("user-auths").CountDocuments(ctx, bson.M{"UUID": actor, "token": opaque})
	if err != nil || n != 0 {
		t.Fatalf("failed audit prevented session revocation %d %v", n, err)
	}
}

type interruptedLogout struct{ api.CredentialStore }

func (interruptedLogout) LogoutMatched(context.Context, string, string, string, string, int64) (bool, error) {
	panic("interrupted logout")
}
func TestInterruptedLogoutCannotClaimSessionWasUnchanged(t *testing.T) {
	capture := new(auditCapture)
	accounts := session.Accounts{Rotation: interruptedLogout{}, Store: interruptedLogout{}, Audit: capture}
	defer func() {
		if recover() != "interrupted logout" {
			t.Fatal("original failure did not reach caller")
		}
		want := audit.Event{Action: audit.Define("accounts.logout"), Outcome: audit.Unconfirmed}
		if len(capture.events) != 1 || capture.events[0] != want {
			t.Fatal("logout attributed an unconfirmed mutation", capture.events)
		}
	}()
	accounts.Logout(t.Context(), "claimed-account", "private-token")
}
