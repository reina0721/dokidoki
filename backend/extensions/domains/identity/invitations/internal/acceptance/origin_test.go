package acceptance_test

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
)

func TestInvitationOriginChecksOnlyLockedIssuerAndRestoresPreimage(t *testing.T) {
	ctx := t.Context()
	site := fixtures.StartZeroConfig(t, "dev", map[string]string{
		"ADMISSION_ENFORCE_ORIGIN":  "guarded",
		"ADMISSION_ALLOWED_ORIGINS": "https://issuer.example.test",
	})
	store := site.DataStore(t)
	const rawToken = "origin-test-session"
	sum := sha256.Sum256([]byte(rawToken))
	now := time.Now().UnixMilli()
	if err := store.Collection("user-auths").InsertOne(ctx, datastore.Document{
		"UUID":               "member",
		"uid":                int64(9),
		"userCreateDateTime": time.Now().Add(-9 * 24 * time.Hour).UnixMilli(),
		"editDateTime":       int64(47),
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.Collection("user_sessions").InsertOne(ctx, datastore.Document{
		"sessionId":  "0194a1b2-0000-7000-8000-000000000022",
		"accountId":  "member",
		"uid":        int64(9),
		"tokenHash":  hex.EncodeToString(sum[:]),
		"createdAt":  now,
		"lastSeenAt": now,
		"expiresAt":  now + int64(time.Hour/time.Millisecond),
	}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		origin, token string
		wantStatus    int
		count         int64
	}{
		{"https://issuer.example.test", "stale", http.StatusUnauthorized, 0},
		{"https://different.example.test", rawToken, http.StatusForbidden, 0},
		{"https://issuer.example.test", rawToken, http.StatusCreated, 1},
	} {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, site.URL+"/api/v1/me/invitations", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Origin", tc.origin)
		req.AddCookie(&http.Cookie{Name: "dokidoki_session", Value: tc.token})
		res, err := site.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != tc.wantStatus {
			t.Fatalf("origin=%s status=%d want %d", tc.origin, res.StatusCode, tc.wantStatus)
		}
		n, err := store.Collection("user-invitation-codes").Count(ctx, datastore.Eq("creatorUid", int64(9)))
		if err != nil || n != tc.count {
			t.Fatalf("invitation count %d want %d", n, tc.count)
		}
		if err := store.Collection("user-auths").FindOne(
			ctx,
			datastore.And(datastore.Eq("UUID", "member"), datastore.Eq("editDateTime", int64(47))),
			datastore.FindOneOptions{},
			nil,
		); err != nil {
			t.Fatal("transaction did not restore its issuer preimage")
		}
	}
}
