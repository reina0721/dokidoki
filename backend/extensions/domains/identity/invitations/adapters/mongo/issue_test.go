package mongo_test

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/internal/issue"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/internal/store/mongo"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"testing"
	"time"
)

type invitationWall struct{ at time.Time }

func (w invitationWall) Now() time.Time { return w.at }

type invitationIssuer struct {
	created int64
	locks   int
}

func (s *invitationIssuer) LockIssuer(context.Context, int64, string) (string, int64, func() error, error) {
	s.locks++
	return "owner", s.created, func() error { return nil }, nil
}
func TestInvitationGenerationUsesOriginalAlphabetAndWeeklyBoundary(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	native := mongoadapters.ForDatabase(db)
	w := invitationWall{time.Unix(1780000000, 0)}
	issuer := &invitationIssuer{created: w.at.Add(-7 * 24 * time.Hour).UnixMilli()}
	s := issue.Accounts{Store: &issue.Repository{Records: &store.Store{Database: native}, Transactions: native, Issuer: issuer}, Clock: w}
	fail := true
	draws := 0
	s.Random = entropy.GenerateFunc(func(alphabet string, n int) (string, error) {
		if alphabet != "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ" || n != 4 {
			t.Fatal("changed invitation format")
		}
		draws++
		if draws%2 == 1 {
			return "A00A", nil
		}
		if fail {
			return "", errors.New("unavailable")
		}
		return "B00B", nil
	})
	if s.CreateInvitation(ctx, 3, "session").State != issue.RandomUnavailable || issuer.locks != 0 {
		t.Fatal("entropy failure touched issuer")
	}
	fail = false
	if s.CreateInvitation(ctx, 3, "session").State != issue.Issued || issuer.locks != 1 {
		t.Fatal("exact-week invitation rejected")
	}
	row := db.Collection("user-invitation-codes")
	n, err := row.CountDocuments(ctx, bson.M{"generationDateTime": w.at.UnixMilli(), "createDateTime": w.at.UnixMilli(), "invitationCode": "KIRA-A00A-B00B"})
	if n != 1 || err != nil {
		t.Fatal("unexpected stored invitation")
	}
	s.Clock = invitationWall{w.at.Add(-time.Millisecond)}
	r := s.CreateInvitation(ctx, 3, "session")
	if r.State != issue.NewAccountCooling {
		t.Fatal("rewind skipped cooldown")
	}
}
