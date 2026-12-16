package session

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/credentials"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/signin"
)

type recordedAccount struct {
	api.CredentialStore
	credential    api.Credentials
	sessions      int
	lastExpiresAt int64
}

func (s *recordedAccount) ByEmail(context.Context, string) (api.Credentials, error) {
	return s.credential, nil
}
func (s *recordedAccount) ByAccountID(context.Context, string) (api.Credentials, error) {
	return s.credential, nil
}
func (s *recordedAccount) CreateSession(_ context.Context, _ string, _ int64, _ string, _ string, _, expiresAt int64) (string, error) {
	s.sessions++
	s.lastExpiresAt = expiresAt
	return "0194a1b2-0000-7000-8000-000000000001", nil
}

func TestLoginRequiresPromisedFactorBeforeIssuingCredentials(t *testing.T) {
	pw, err := credentials.NewPasswords(credentials.PasswordSettings{MemoryKiB: 1024, Time: 1, Threads: 1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := pw.Hash(t.Context(), "correct")
	if err != nil {
		t.Fatal(err)
	}
	uid := int64(1)
	hint := "remember"
	for _, factor := range []string{"totp", "email"} {
		st := &recordedAccount{credential: api.Credentials{UUID: "account", UID: &uid, Email: "account@example.test", Password: hash, PasswordHint: &hint, Token: "live", Factor: factor}}
		s := Accounts{Passwords: pw, Store: st}
		failed := s.Login(t.Context(), signin.Input{Email: "account@example.test", Password: "bad"})
		if failed.Decision != signin.PasswordMismatch || failed.Email != "account@example.test" || failed.Token != "" || st.sessions != 0 {
			t.Fatal(failed)
		}
		challenged := s.Login(t.Context(), signin.Input{Email: "account@example.test", Password: "correct"})
		if challenged.Decision != map[string]signin.Decision{"totp": signin.TOTPRequired, "email": signin.EmailCodeRequired}[factor] || challenged.Factor != factor || challenged.Token != "" || st.sessions != 0 {
			t.Fatal(challenged)
		}
	}
}

func TestLoginIssuesPerDeviceSessionAndRejectsOversizePassword(t *testing.T) {
	pw, err := credentials.NewPasswords(credentials.PasswordSettings{MemoryKiB: 1024, Time: 1, Threads: 1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := pw.Hash(t.Context(), "proof")
	if err != nil {
		t.Fatal(err)
	}
	uid := int64(1)
	st := &recordedAccount{credential: api.Credentials{UUID: "known", UID: &uid, Email: "known@example.test", Password: hash, Factor: "none"}}
	s := Accounts{Passwords: pw, Store: st}
	oversize := s.Login(t.Context(), signin.Input{Email: "known@example.test", Password: strings.Repeat("x", credentials.MaxPasswordBytes+1)})
	if oversize.Decision != signin.PasswordTooLong || st.sessions != 0 {
		t.Fatalf("expected PasswordTooLong, got %+v", oversize)
	}
	r := s.Login(t.Context(), signin.Input{Email: "known@example.test", Password: "proof"})
	if r.Decision != signin.Authenticated || r.Token == "" || r.SessionID == "" || r.AccountID != "known" || st.sessions != 1 {
		t.Fatalf("unexpected login result: %+v", r)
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
	pw, err := credentials.NewPasswords(credentials.PasswordSettings{MemoryKiB: 1024, Time: 1, Threads: 1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := pw.Hash(t.Context(), "proof")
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
			uid := int64(7)
			st := &recordedAccount{credential: api.Credentials{UID: &uid, UUID: "account", Token: "session", EmailLower: "user@example.test", Password: hash, Factor: tc.factor}}
			s := Accounts{Passwords: pw, Store: st, Proofs: terminatingProof{cancel}}
			got := s.Login(ctx, signin.Input{Email: "User@example.test", Password: "proof", OTP: "123456", Code: "123456"})
			if got.Decision != tc.decision || !errors.Is(got.Cause, context.Canceled) || got.Token != "" || got.AccountID != "" || got.UID != nil || st.sessions != 0 {
				t.Fatal("canceled proof issued credentials or lost the provider cause")
			}
		})
	}
}

type recordedSecurityAccount struct {
	recordedAccount
	lastMeta api.SessionMeta
}

func (s *recordedSecurityAccount) CreateSessionWithMeta(_ context.Context, _ string, _ int64, _ string, meta api.SessionMeta, _, expiresAt int64) (string, error) {
	s.sessions++
	s.lastExpiresAt = expiresAt
	s.lastMeta = meta
	return "0194a1b2-0000-7000-8000-000000000002", nil
}
func (s *recordedSecurityAccount) ListRecentSessionSignals(context.Context, string, int) ([]api.SessionSignal, error) {
	return nil, nil
}
func (s *recordedSecurityAccount) SetSessionTrusted(context.Context, string, string, bool, int64) (bool, error) {
	return false, nil
}

type staticProof struct{}

func (staticProof) VerifyEmail(_ context.Context, _, code, purpose string) error {
	if code == "654321" && purpose == "login" {
		return nil
	}
	return errors.New("bad email code")
}
func (staticProof) VerifyLoginTOTP(_ context.Context, _, _, otp string) error {
	if otp == "112233" {
		return nil
	}
	return errors.New("bad totp")
}

func TestElevateSessionIssuesShortLivedBearerAndEnforcesCredentials(t *testing.T) {
	pw, err := credentials.NewPasswords(credentials.PasswordSettings{MemoryKiB: 1024, Time: 1, Threads: 1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := pw.Hash(t.Context(), "admin-secret")
	if err != nil {
		t.Fatal(err)
	}
	uid := int64(9)
	st := &recordedSecurityAccount{
		recordedAccount: recordedAccount{
			credential: api.Credentials{UUID: "0194a1b2-0000-7000-8000-000000000009", UID: &uid, Email: "admin@example.test", EmailLower: "admin@example.test", Password: hash, Factor: "none"},
		},
	}
	s := Accounts{Passwords: pw, Store: st, Proofs: staticProof{}}

	// Empty password on password-configured account -> InvalidInput (cannot bypass password with email code!)
	noPw := s.ElevateSession(t.Context(), signin.ElevateInput{AccountID: st.credential.UUID, Code: "654321"})
	if noPw.Decision != signin.InvalidInput || st.sessions != 0 {
		t.Fatalf("expected InvalidInput when password omitted on password account, got %+v", noPw)
	}

	// Wrong password rejected without minting session
	bad := s.ElevateSession(t.Context(), signin.ElevateInput{AccountID: st.credential.UUID, Password: "wrong"})
	if bad.Decision != signin.PasswordMismatch || bad.Token != "" || st.sessions != 0 {
		t.Fatalf("expected PasswordMismatch, got %+v sessions=%d", bad, st.sessions)
	}

	// Valid password mints dedicated short-lived elevated session (15 minutes TTL, SessionKind="elevated")
	ok := s.ElevateSession(t.Context(), signin.ElevateInput{AccountID: st.credential.UUID, Password: "admin-secret"})
	if ok.Decision != signin.Authenticated || ok.Token == "" || ok.SessionID == "" || st.sessions != 1 {
		t.Fatalf("expected Authenticated elevated session, got %+v sessions=%d", ok, st.sessions)
	}
	if st.lastMeta.SessionKind != api.SessionKindElevated {
		t.Fatalf("expected SessionKind=%q, got %q", api.SessionKindElevated, st.lastMeta.SessionKind)
	}
	if ok.ExpiresAt != st.lastExpiresAt || ok.ExpiresAt <= 0 {
		t.Fatalf("expected matching short-lived ExpiresAt, got %d vs %d", ok.ExpiresAt, st.lastExpiresAt)
	}

	// Passwordless account (Password == ""): without code returns PasswordlessStepUpRequired; with email/TOTP code succeeds!
	pwlessStore := &recordedSecurityAccount{
		recordedAccount: recordedAccount{
			credential: api.Credentials{UUID: "0194a1b2-0000-7000-8000-000000000010", UID: &uid, Email: "passkey-admin@example.test", EmailLower: "passkey-admin@example.test", Password: "", Factor: "none", Token: "totp-secret"},
		},
	}
	pwlessSvc := Accounts{Store: pwlessStore, Proofs: staticProof{}} // Note: Passwords is nil, proving zero nil-deref!
	guided := pwlessSvc.ElevateSession(t.Context(), signin.ElevateInput{AccountID: pwlessStore.credential.UUID})
	if guided.Decision != signin.PasswordlessStepUpRequired || pwlessStore.sessions != 0 {
		t.Fatalf("expected PasswordlessStepUpRequired, got %+v", guided)
	}
	viaEmail := pwlessSvc.ElevateSession(t.Context(), signin.ElevateInput{AccountID: pwlessStore.credential.UUID, Code: "654321"})
	if viaEmail.Decision != signin.Authenticated || viaEmail.Factor != "email" || pwlessStore.lastMeta.SessionKind != api.SessionKindElevated {
		t.Fatalf("expected passwordless email step-up to succeed with elevated kind, got %+v meta=%+v", viaEmail, pwlessStore.lastMeta)
	}
	viaTOTP := pwlessSvc.ElevateSession(t.Context(), signin.ElevateInput{AccountID: pwlessStore.credential.UUID, OTP: "112233"})
	if viaTOTP.Decision != signin.Authenticated || viaTOTP.Factor != "totp" || pwlessStore.sessions != 2 {
		t.Fatalf("expected passwordless TOTP step-up to succeed, got %+v sessions=%d", viaTOTP, pwlessStore.sessions)
	}
}

type missingAccountStore struct {
	api.CredentialStore
}

func (missingAccountStore) ByEmail(context.Context, string) (api.Credentials, error) {
	return api.Credentials{}, missingAccountErr{}
}

type missingAccountErr struct{}

func (missingAccountErr) Error() string       { return "missing" }
func (missingAccountErr) AccountAbsent() bool { return true }

func TestLoginSaturatedArgonSlotsFailFastWithCapacityDeniedWithoutEnumeration(t *testing.T) {
	pw, err := credentials.NewPasswords(credentials.PasswordSettings{
		MemoryKiB:   1024,
		Time:        1,
		Threads:     1,
		MaxInFlight: 1,
		WaitTimeout: 10 * 1e6,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := pw.Hash(t.Context(), "secret")
	if err != nil {
		t.Fatal(err)
	}
	_, release, err := pw.ReserveHash(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	uid := int64(7)
	existingSvc := Accounts{
		Passwords: pw,
		Store: &recordedAccount{
			credential: api.Credentials{UUID: "acc-7", UID: &uid, Email: "real@example.test", Password: hash, Factor: "none"},
		},
	}
	missingSvc := Accounts{
		Passwords: pw,
		Store:     missingAccountStore{},
	}

	resExisting := existingSvc.Login(t.Context(), signin.Input{Email: "real@example.test", Password: "secret"})
	if resExisting.Decision != signin.CapacityDenied || resExisting.RetryAfterSeconds < 1 {
		t.Fatalf("expected CapacityDenied with RetryAfterSeconds>=1 for existing account under saturation, got %+v", resExisting)
	}
	resMissing := missingSvc.Login(t.Context(), signin.Input{Email: "ghost@example.test", Password: "secret"})
	if resMissing.Decision != signin.CapacityDenied || resMissing.RetryAfterSeconds < 1 {
		t.Fatalf("expected CapacityDenied with RetryAfterSeconds>=1 for missing account under saturation, got %+v", resMissing)
	}
}
