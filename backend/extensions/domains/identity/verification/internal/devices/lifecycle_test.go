package devices_test

import (
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"net/url"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	factorhttp "github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/testdata/verificationtest"
	"golang.org/x/crypto/bcrypt"
)

func TestFactorAuthenticatorLifecycle(t *testing.T) {
	s, _ := verificationtest.New(t, mongoadapters.ForDatabase)
	ctx := t.Context()
	now := time.Now()
	s.Now = func() time.Time { return now }
	in := factorhttp.FactorInput{UUID: "test-user", Token: "session", Email: "test@example.test", PasswordHash: "password-proof"}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.PasswordHash), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	s.Account.UUID, s.Account.Token, s.Account.Email, s.Account.Method, s.Account.Password = in.UUID, in.Token, in.Email, "none", string(hash)
	for _, public := range []bool{true, false} {
		r := s.FactorState(ctx, in, public)
		if !r.Success || r.Have2FA == nil || *r.Have2FA {
			t.Fatal("initial factor status")
		}
	}
	if !s.CreateFactor(ctx, in, false).Success || s.CreateFactor(ctx, in, true).ExistingType != "email" {
		t.Fatal("email enrollment")
	}
	sink := s.Capture
	in.Purpose = "delete-email-2fa"
	if !s.Mail.SendCode(ctx, in, true).Success {
		t.Fatal("bound email delivery")
	}
	in.Code = sink.Code
	if !s.DeleteFactor(ctx, in, false).Success {
		t.Fatal("email removal")
	}
	enroll := func() factorhttp.FactorResult {
		t.Helper()
		r := s.CreateFactor(ctx, in, true)
		if !r.Success || r.Result == nil {
			t.Fatal("could not start TOTP enrollment")
		}
		u, err := url.Parse(r.Result.OTPAuth)
		if err != nil || u.Query().Get("issuer") != "DokiDoki" {
			t.Fatal("bad OTP URI")
		}
		in.OTPAuth = r.Result.OTPAuth
		in.OTP = "not-an-otp"
		if s.ConfirmTOTP(ctx, in).Success {
			t.Fatal("invalid proof bound authenticator")
		}
		code, err := totp.GenerateCode(u.Query().Get("secret"), now)
		if err != nil {
			t.Fatal(err)
		}
		in.OTP = code
		r = s.ConfirmTOTP(ctx, in)
		if !r.Success || r.Result == nil || len(r.Result.Backup) != 5 || len(r.Result.Recovery) != 24 {
			t.Fatal("recovery credentials missing")
		}
		if state := s.FactorState(ctx, in, true); state.Type != "totp" || state.Created == nil {
			t.Fatal("TOTP state missing")
		}
		return *r.Result
	}
	credentials := enroll()
	if denied := s.Mail.SendCode(ctx, in, true); denied.Other == nil || !*denied.Other {
		t.Fatal("TOTP did not block bound email method")
	}
	if err := s.VerifyLoginTOTP(ctx, in.UUID, in.Token, credentials.Backup[0]); err != nil {
		t.Fatal(err)
	}
	if s.VerifyLoginTOTP(ctx, in.UUID, in.Token, credentials.Backup[0]) == nil {
		t.Fatal("used backup code accepted twice")
	}
	in.OTP = "wrong-code"
	if s.DeleteFactor(ctx, in, true).Success {
		t.Fatal("removed TOTP without valid proof")
	}
	in.OTP = credentials.Backup[1]
	if !s.DeleteFactor(ctx, in, true).Success {
		t.Fatal("backup code + password did not remove TOTP")
	}
	credentials = enroll()
	if s.VerifyLoginTOTP(ctx, in.UUID, "stale", credentials.Recovery) == nil {
		t.Fatal("recovery removed factor after credential rotation")
	}
	if err := s.VerifyLoginTOTP(ctx, in.UUID, in.Token, credentials.Recovery); err != nil {
		t.Fatal(err)
	}
	if r := s.FactorState(ctx, in, false); !r.Success || *r.Have2FA {
		t.Fatal("recovery did not remove TOTP")
	}
	if s.VerifyLoginTOTP(ctx, in.UUID, in.Token, credentials.Recovery) == nil {
		t.Fatal("used recovery verified twice")
	}
}
