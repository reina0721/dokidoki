package accounts_test

import (
	"context"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
)

// Independent consumer-side structural declarations mirroring how a sibling leaf
// binds accounts.session-issuer@1.0.0 without importing accounts/api.
type siblingSessionIssueMeta = struct {
	UserAgent         string
	MaskedIP          string
	IPHash            string
	GeoCountry        string
	GeoRegion         string
	GeoCity           string
	DeviceFingerprint string
}

type siblingSessionIssueInput = struct {
	AccountID          string
	Factor             string
	CancelDeactivation bool
	Locale             string
	TokenDelivery      string
	ClientPlatform     string
	Meta               siblingSessionIssueMeta
}

type siblingSessionIssueResult = struct {
	Decision            string
	AccountID           string
	UID                 int64
	SessionID           string
	RawToken            string
	ExpiresAt           int64
	RefreshToken        string
	RefreshExpiresAt    int64
	BannedUntil         *int64
	ScheduledDeletionAt *int64
}

type siblingIdentifierAccount = struct {
	AccountID string
	UID       int64
	Email     string
	Roles     []string
}

type siblingSessionIssuer interface {
	IssueVerifiedSession(ctx context.Context, in siblingSessionIssueInput) (siblingSessionIssueResult, error)
	IssueElevatedSession(ctx context.Context, in siblingSessionIssueInput) (siblingSessionIssueResult, error)
	LookupByIdentifier(ctx context.Context, identifier string) (siblingIdentifierAccount, bool, error)
}

type bindTestClock struct{ now time.Time }

func (c bindTestClock) Now() time.Time { return c.now }

type bindTestStore struct {
	api.CredentialStore
	rec api.Credentials
}

func (s *bindTestStore) ByAccountID(_ context.Context, id string) (api.Credentials, error) {
	if id != s.rec.UUID {
		return api.Credentials{}, bindMissingError{}
	}
	return s.rec, nil
}

func (s *bindTestStore) ByEmail(_ context.Context, _ string) (api.Credentials, error) {
	return s.rec, nil
}

func (s *bindTestStore) CreateSession(_ context.Context, _ string, _ int64, _, _ string, _, _ int64) (string, error) {
	return "sess-bound-1", nil
}

type bindMissingError struct{}

func (bindMissingError) Error() string       { return "missing" }
func (bindMissingError) AccountAbsent() bool { return true }

func TestBindSessionIssuerStructuralCompatibility(t *testing.T) {
	uid := int64(88)
	st := &bindTestStore{
		rec: api.Credentials{
			UUID:       "acct-bound",
			UID:        &uid,
			Email:      "bound@example.test",
			EmailLower: "bound@example.test",
			Roles:      []string{"user"},
		},
	}
	now := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)

	issuer, err := accounts.BindSessionIssuer(accounts.SessionIssuerInputs{
		Credentials: st,
		Clock:       bindTestClock{now: now},
	})
	if err != nil {
		t.Fatalf("BindSessionIssuer failed: %v", err)
	}

	// Verify zero-adapter static assignability to a sibling leaf's local narrow interface.
	var sibling siblingSessionIssuer = issuer

	acct, found, err := sibling.LookupByIdentifier(t.Context(), "bound@example.test")
	if err != nil || !found || acct.AccountID != "acct-bound" || acct.UID != 88 || acct.Email != "bound@example.test" {
		t.Fatalf("LookupByIdentifier via sibling port failed: acct=%+v found=%v err=%v", acct, found, err)
	}

	res, err := sibling.IssueVerifiedSession(t.Context(), siblingSessionIssueInput{
		AccountID: acct.AccountID,
		Factor:    "passkey",
		Locale:    "en",
		Meta: siblingSessionIssueMeta{
			UserAgent: "SiblingTest/1.0",
		},
	})
	if err != nil {
		t.Fatalf("IssueVerifiedSession via sibling port failed: %v", err)
	}
	if res.Decision != "authenticated" || res.AccountID != "acct-bound" || res.UID != 88 || res.SessionID != "sess-bound-1" || res.RawToken == "" {
		t.Fatalf("unexpected IssueVerifiedSession result: %+v", res)
	}

	elevRes, err := sibling.IssueElevatedSession(t.Context(), siblingSessionIssueInput{
		AccountID: acct.AccountID,
		Factor:    "passkey",
		Locale:    "en",
		Meta: siblingSessionIssueMeta{
			UserAgent: "SiblingElevateTest/1.0",
		},
	})
	if err != nil {
		t.Fatalf("IssueElevatedSession via sibling port failed: %v", err)
	}
	if elevRes.Decision != "authenticated" || elevRes.ExpiresAt != now.Add(15*time.Minute).UnixMilli() || elevRes.RawToken == "" {
		t.Fatalf("unexpected IssueElevatedSession result: %+v", elevRes)
	}
}
