package email_test

import (
	"encoding/base32"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	factorhttp "github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/testdata/verificationtest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestFactorEmailClaimsAndDelivery(t *testing.T) {
	s, db := verificationtest.New(t, mongoadapters.ForDatabase)
	ctx := t.Context()
	now := time.Now()
	s.Now = func() time.Time { return now }
	in := factorhttp.FactorInput{Email: "First@Example.test", Purpose: "registration"}
	sink := s.Capture
	var wg sync.WaitGroup
	results := make(chan factorhttp.SendCodeResponse, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); results <- s.Mail.SendCode(ctx, in, false) }()
	}
	wg.Wait()
	close(results)
	success, cooling := 0, 0
	for r := range results {
		if r.Success {
			success++
		}
		if r.Cooling {
			cooling++
		}
	}
	if sink.Count != 1 || sink.To != in.Email || success != 1 || cooling != 1 {
		t.Fatalf("parallel reservations: sends=%d success=%d cooling=%d", sink.Count, success, cooling)
	}
	if s.VerifyEmail(ctx, in.Email, sink.Code, "login") == nil {
		t.Fatal("code verified for a different operation")
	}
	if err := s.VerifyEmail(ctx, strings.ToLower(in.Email), sink.Code, in.Purpose); err != nil {
		t.Fatal(err)
	}
	if s.VerifyEmail(ctx, in.Email, sink.Code, in.Purpose) == nil {
		t.Fatal("consumed code verified twice")
	}
	now = now.Add(time.Millisecond)
	if r := s.Mail.SendCode(ctx, in, false); !r.Success {
		t.Fatalf("send after completed verification: %+v", r)
	}
	old := sink.Code
	now = now.Add(time.Minute)
	sink.Fail = true
	if r := s.Mail.SendCode(ctx, in, false); r.Success {
		t.Fatal("transport failure accepted")
	}
	if err := s.VerifyEmail(ctx, in.Email, old, in.Purpose); err != nil {
		t.Fatal("failed delivery invalidated previous challenge", err)
	}

	// Old documents lack lastVerifierAttemptDate. Yesterday's attempts must
	// reset before the current day is charged, even if the old count was high.
	now = time.Now()
	y, m, d := now.Date()
	now = time.Date(y, m, d, 0, 1, 0, 0, now.Location())
	_, err := db.Collection("general-email-verification-codes").InsertOne(ctx, bson.M{"email": "old@example.test", "emailLowerCase": "old@example.test", "exclusive": "login", "used": false, "verificationCode": "001234", "verificationCreatedDate": now.Add(-2 * time.Minute).UnixMilli(), "totalVerifierTimesToday": 99})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		if s.VerifyEmail(ctx, "old@example.test", "xxxxxx", "login") == nil {
			t.Fatal("wrong code accepted")
		}
	}
	if s.VerifyEmail(ctx, "old@example.test", "001234", "login") == nil {
		t.Fatal("daily limit ignored")
	}
	var quota store.EmailChallenge
	if err := db.Collection("general-email-verification-codes").FindOne(ctx, bson.M{"emailLowerCase": "old@example.test"}).Decode(&quota); err != nil || quota.Attempts != 5 {
		t.Fatalf("attempt rollover: %v count=%d", err, quota.Attempts)
	}
}

func TestFactorLimits(t *testing.T) {
	s, db := verificationtest.New(t, mongoadapters.ForDatabase)
	ctx := t.Context()
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.Local)
	s.Now = func() time.Time { return now }
	in := factorhttp.FactorInput{Email: "limits@example.test", Purpose: "login"}
	mail := s.Capture
	for i := 0; i < 3; i++ {
		if r := s.Mail.SendCode(ctx, in, false); !r.Success {
			t.Fatalf("send %d: %+v", i, r)
		}
		now = now.Add(time.Minute)
	}
	if r := s.Mail.SendCode(ctx, in, false); !r.MaxSends || r.Cooling || r.MaxAttempts {
		t.Fatalf("wrong quota flags: %+v", r)
	}
	now = now.Add(30 * time.Minute)
	if err := s.VerifyEmail(ctx, in.Email, mail.Code, in.Purpose); err == nil {
		t.Fatal("expired code accepted")
	}
	now = now.AddDate(0, 0, 1)
	if r := s.Mail.SendCode(ctx, in, false); !r.Success {
		t.Fatal("send quota did not reset overnight")
	}
	key := []byte("12345678901234567890")
	_, err := db.Collection("user-totp-authenticators").InsertOne(ctx, bson.M{"UUID": "locked", "enabled": true, "otpAuth": "otpauth://example", "secret": base32.StdEncoding.EncodeToString(key), "attempts": 0, "lastAttemptTime": now.UnixMilli()})
	if err != nil {
		t.Fatal(err)
	}
	s.Account.UUID, s.Account.Token, s.Account.Method = "locked", "live", "totp"
	for i := 0; i < 5; i++ {
		if s.VerifyLoginTOTP(ctx, "locked", "live", "INVALID") == nil {
			t.Fatal("invalid proof accepted")
		}
	}
	code, err := totp.GenerateCode(base32.StdEncoding.EncodeToString(key), now)
	if err != nil {
		t.Fatal(err)
	}
	if s.VerifyLoginTOTP(ctx, "locked", "live", code) == nil {
		t.Fatal("locked TOTP accepted")
	}
	now = now.Add(s.Limits.TOTPLock)
	code, err = totp.GenerateCode(base32.StdEncoding.EncodeToString(key), now)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.VerifyLoginTOTP(ctx, "locked", "live", code); err != nil {
		t.Fatal("TOTP cooldown did not expire", err)
	}
	_, err = db.Collection("user-totp-authenticators").InsertOne(ctx, bson.M{"UUID": "locked", "enabled": true, "otpAuth": "otpauth://second", "secret": "JBSWY3DPEHPK3PXP", "attempts": 5, "lastAttemptTime": now.UnixMilli()})
	if err != nil {
		t.Fatal(err)
	}
	if s.VerifyLoginTOTP(ctx, "locked", "live", code) == nil {
		t.Fatal("ambiguous enabled TOTP devices accepted")
	}
}
