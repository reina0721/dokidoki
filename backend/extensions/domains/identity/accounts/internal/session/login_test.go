package session

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	wire "github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/http"
	"golang.org/x/crypto/bcrypt"
	"testing"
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
