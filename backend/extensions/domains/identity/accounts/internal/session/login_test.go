package session

import (
	"context"
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/credentials"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/signin"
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
		failed := s.Login(t.Context(), signin.Input{Email: "account@example.test", PasswordHash: "bad"})
		if failed.Decision != signin.PasswordMismatch || failed.Email != "account@example.test" || failed.PasswordHint == nil || *failed.PasswordHint != hint || failed.Token != "" {
			t.Fatal(failed)
		}
		challenged := s.Login(t.Context(), signin.Input{Email: "account@example.test", PasswordHash: "correct"})
		if challenged.Decision != map[string]signin.Decision{"totp": signin.TOTPRequired, "email": signin.EmailCodeRequired}[factor] || challenged.Factor != factor || challenged.Token != "" || challenged.Hint != "" {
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
	r := s.Login(t.Context(), signin.Input{Email: "known@example.test", PasswordHash: "proof"})
	if r.Decision != signin.Authenticated || r.Token != "session" || r.Hint != "hint" {
		t.Fatal("legacy login changed")
	}
}

type terminatingProof struct{ cancel context.CancelFunc }

func (p terminatingProof) VerifyEmail(ctx context.Context, _, _, _ string) error {
	p.cancel()
	return ctx.Err()
}
func (p terminatingProof) VerifyLoginTOTP(ctx context.Context, _, _, _ string) error {
	p.cancel()
	return ctx.Err()
}

func TestLoginPropagatesCanceledProofWithoutSession(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("proof"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		factor   string
		decision signin.Decision
	}{{"email", signin.EmailProofFailed}, {"totp", signin.TOTPFailed}} {
		t.Run(tc.factor, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			r := api.Credentials{UID: new(int64), UUID: "account", Token: "session", Hint: "bootstrap", EmailLower: "user@example.test", Password: string(hash), Factor: tc.factor}
			s := Accounts{Store: recordedAccount{credential: r}, Proofs: terminatingProof{cancel}}
			got := s.Login(ctx, signin.Input{Email: "User@example.test", PasswordHash: "proof", OTP: "123456", Code: "123456"})
			if got.Decision != tc.decision || !errors.Is(got.Cause, context.Canceled) || got.Token != "" || got.Hint != "" || got.UUID != "" || got.UID != nil {
				t.Fatal("canceled proof issued credentials or lost the provider cause")
			}
		})
	}
}
