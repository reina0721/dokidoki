package acceptance_test

import (
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
)

func TestUserBrowserLifecycle(t *testing.T) {
	d := fixtures.NewBrowserClient(t)
	const email = "Reader@example.test"
	now := time.Now().UnixMilli()
	const invitation = "INV1-AB24-CD68"
	if err := d.Store.Collection("user-invitation-codes").InsertOne(t.Context(), datastore.Document{
		"creatorUUID":        "existing",
		"creatorUid":         int64(919),
		"invitationCode":     invitation,
		"disabled":           false,
		"generationDateTime": now,
		"editDateTime":       now,
		"createDateTime":     now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := d.Store.Collection("general-email-verification-codes").InsertOne(t.Context(), datastore.Document{
		"email":                   email,
		"emailLowerCase":          "reader@example.test",
		"exclusive":               "registration",
		"verificationCreatedDate": now,
		"verificationCode":        "001234",
		"used":                    false,
		"totalCreateTimesToday":   1,
		"totalVerifierTimesToday": 0,
	}); err != nil {
		t.Fatal(err)
	}
	reg := d.Call("POST", "/api/v1/auth/register", map[string]any{"email": email, "username": "reader", "password": "browser-test-password", "verificationCode": "001234", "invitationCode": invitation})
	if reg["data"] == nil || d.Cookie("dokidoki_session") == "" {
		t.Fatalf("registration did not issue single session cookie: %v", reg)
	}
	session := d.Call("GET", "/api/v1/auth/session", nil)
	if session["data"].(map[string]any)["authenticated"] != true {
		t.Fatalf("session not authenticated: %v", session)
	}
	d.Call("POST", "/api/v1/auth/logout", nil)
	if d.Cookie("dokidoki_session") != "" {
		t.Fatal("logout did not clear dokidoki_session cookie")
	}
	session = d.Call("GET", "/api/v1/auth/session", nil)
	if session["data"].(map[string]any)["authenticated"] != false {
		t.Fatalf("revoked session remained authenticated: %v", session)
	}
	logged := d.Call("POST", "/api/v1/auth/login", map[string]string{"email": email, "password": "browser-test-password"})
	if logged["data"] == nil || d.Cookie("dokidoki_session") == "" {
		t.Fatalf("login did not issue session cookie: %v", logged)
	}
}
