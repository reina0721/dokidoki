package session

import (
	"context"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/credentials"
	wire "github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/http"
	"golang.org/x/crypto/bcrypt"
)

type recordedAccount struct {
	api.CredentialStore
	credential api.Credentials
}

func (s recordedAccount) ByEmail(context.Context, string) (api.Credentials, error) {
	return s.credential, nil
}
func TestLoginRequiresPromisedFactorBeforeIssuingCredentials(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("correct"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	uid := int64(1)
	hint := "remember"
	for _, factor := range []string{"totp", "email"} {
		s := Accounts{Store: recordedAccount{credential: api.Credentials{UUID: "account", UID: &uid, Email: "account@example.test", Password: string(hash), PasswordHint: &hint, Token: "live", Hint: "bootstrap", Factor: factor}}}
		failed := s.Login(t.Context(), wire.Login{Email: "account@example.test", PasswordHash: "bad"})
		if failed.Success || failed.Email != "account@example.test" || failed.PasswordHint == nil || *failed.PasswordHint != hint || failed.Token != "" {
			t.Fatal(failed)
		}
		challenged := s.Login(t.Context(), wire.Login{Email: "account@example.test", PasswordHash: "correct"})
		if challenged.Success || challenged.Factor != factor || challenged.Token != "" || challenged.Hint != "" {
			t.Fatal(challenged)
		}
	}
}

func TestLoginWithOldCostIsReadOnly(t *testing.T) {
	view, err := credentials.NewPasswords(credentials.PasswordSettings{Cost: 9}, nil)
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := bcrypt.GenerateFromPassword([]byte("proof"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	uid := int64(1)
	// Only ByEmail is implemented. Rehashing or updating credentials here would fail.
	s := Accounts{Passwords: view, Store: recordedAccount{credential: api.Credentials{UUID: "known", UID: &uid, Email: "known@example.test", Password: string(legacy), Token: "session", Hint: "hint"}}}
	r := s.Login(t.Context(), wire.Login{Email: "known@example.test", PasswordHash: "proof"})
	if !r.Success || r.Token != "session" || r.Hint != "hint" {
		t.Fatal("legacy login changed")
	}
}
