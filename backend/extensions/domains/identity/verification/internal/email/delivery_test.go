package email_test

import (
	"context"
	"encoding/base32"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	factorhttp "github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/testdata/verificationtest"
	"github.com/reina0721/dokidoki/backend/kernel/operation"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func TestUnknownMailTemplateRejectsBeforeReservationOrDelivery(t *testing.T) {
	s, db := verificationtest.New(t, mongoadapters.ForDatabase)
	in := factorhttp.FactorInput{
		Email: "unknown-template@example.test", Purpose: "registration", Template: new("unknown"),
	}
	s.Account.UUID, s.Account.Token, s.Account.Email, s.Account.Method = "unknown-owner", "session", "bound@example.test", "email"
	in.UUID, in.Token = s.Account.UUID, s.Account.Token
	s.Limits.Email.TTL, s.Limits.FactorEmail.TTL = time.Second, 125*time.Millisecond
	for _, version := range []string{"v1", "v2"} {
		s.Mail.ExpiryCopy = version
		for _, bound := range []bool{false, true} {
			ctx := transport.BeginRequest(t.Context(), operation.Info{})
			reply := s.Mail.SendCode(ctx, in, bound)
			if result, _ := transport.RequestResult(ctx); result != transport.BusinessFailure {
				t.Fatalf("unknown template disposition %d", result)
			}
			want := "发送通用邮箱验证码失败，获取邮件模板失败"
			collection := "general-email-verification-codes"
			if bound {
				want = "发送通用 2FA 邮箱验证码失败，获取邮件模板失败"
				collection = "general-2fa-email-verification-codes"
			}
			if reply.Success || reply.Message != want || reply.Cooling || reply.MaxSends || reply.MaxAttempts || s.Capture.Count != 0 {
				t.Fatalf("%s bound=%t unexpected reply or delivery: %+v, sends=%d", version, bound, reply, s.Capture.Count)
			}
			n, err := db.Collection(collection).CountDocuments(t.Context(), bson.D{})
			if err != nil || n != 0 {
				t.Fatalf("missing template left a reservation: count=%d, err=%v", n, err)
			}
		}
	}
}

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

func TestProofStoreDistinguishesMissingRowsFromDecodeFailure(t *testing.T) {
	f, db := verificationtest.New(t, mongoadapters.ForDatabase)
	ctx := t.Context()
	now := time.Now()
	f.Now = func() time.Time { return now }
	const address = "decode@example.test"
	missing := f.VerifyEmail(ctx, address, "123456", "login")
	if !errors.Is(missing, mongo.ErrNoDocuments) || transport.Failure(missing) != transport.BusinessFailure {
		t.Fatal("missing challenge did not retain its expected refusal")
	}
	_, err := db.Collection("general-email-verification-codes").InsertOne(ctx, bson.M{
		"emailLowerCase": address, "exclusive": "login", "used": false, "verificationCreatedDate": now.UnixMilli(),
		"verificationCode": bson.D{{Key: "synthetic-private", Value: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	invalid := f.VerifyEmail(ctx, address, "123456", "login")
	var decode *bson.DecodeError
	if invalid == nil || invalid.Error() != missing.Error() || !errors.As(invalid, &decode) || transport.Failure(invalid) != transport.DependencyFailure {
		t.Fatal("malformed storage lost its technical cause or changed the public error")
	}
}

type privateMailFailure struct{}

func (privateMailFailure) Error() string { panic("private delivery detail formatted") }

func TestDeliveryFailureReportsDispositionAfterCompensation(t *testing.T) {
	f, db := verificationtest.New(t, mongoadapters.ForDatabase)
	for _, tc := range []struct {
		name string
		err  error
		want transport.Result
	}{
		{"error", privateMailFailure{}, transport.DependencyFailure},
		{"timeout", context.DeadlineExceeded, transport.TimedOut},
		{"canceled", context.Canceled, transport.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := transport.BeginRequest(t.Context(), operation.Info{})
			sends := 0
			f.Mail.Mailer = deliveryFunc(func(context.Context, string, string, string) error { sends++; return tc.err })
			reply := f.Mail.SendCode(ctx, factorhttp.FactorInput{Email: "failure@example.test", Purpose: "login"}, false)
			result, _ := transport.RequestResult(ctx)
			if sends != 1 || reply.Success || reply.Message != "发送通用邮箱验证码失败，邮件发送失败" || result != tc.want {
				t.Fatalf("delivery or outcome changed: sends=%d reply=%+v outcome=%d", sends, reply, result)
			}
			n, err := db.Collection("general-email-verification-codes").CountDocuments(t.Context(), bson.D{})
			if err != nil || n != 0 {
				t.Fatalf("reservation remained after failed delivery: %d %v", n, err)
			}
		})
	}
}

type observedMailAdmission struct {
	origin, allow bool
	subjects      []admission.Subject
	releases      int
}

func (p *observedMailAdmission) AllowOrigin(context.Context, admission.Class) bool { return p.origin }
func (p *observedMailAdmission) Begin(_ context.Context, class admission.Class, s admission.Subject) (func(), bool) {
	if class != admission.Mail {
		panic("unexpected mail class")
	}
	p.subjects = append(p.subjects, s)
	return func() { p.releases++ }, p.allow
}
func TestDeniedMailBudgetPreservesReservationAndSessionOrder(t *testing.T) {
	f, db := verificationtest.New(t, mongoadapters.ForDatabase)
	p := &observedMailAdmission{origin: true}
	f.Mail.Admission = p
	in := factorhttp.FactorInput{Email: "known@example.test", Purpose: "registration"}
	f.Account.UUID, f.Account.Token, f.Account.Email, f.Account.Method = "verified", "live", in.Email, "email"
	for _, c := range []struct {
		bound        bool
		actor, token string
		subjects     int
		verified     bool
	}{
		{false, "claimed", "", 1, false},
		{true, "claimed", "forged", 1, false},
		{true, "verified", "live", 2, true},
		{false, "verified", "live", 3, true},
	} {
		in.UUID, in.Token = c.actor, c.token
		r := f.Mail.SendCode(t.Context(), in, c.bound)
		if r.Success || r.Cooling || r.MaxSends || r.MaxAttempts || len(p.subjects) != c.subjects || p.releases != 0 {
			t.Fatal("limiter invented a quota result or accepted an unknown session")
		}
		want := admission.Subject{}
		if c.verified {
			want = admission.VerifiedUUID("verified")
		}
		if p.subjects[len(p.subjects)-1] != want {
			t.Fatal("unverified budget identity")
		}
	}
	p.origin = false
	f.Mail.SendCode(t.Context(), in, true)
	if len(p.subjects) != 3 || f.Capture.Count != 0 {
		t.Fatal("origin rejection touched budget or delivery")
	}
	for _, coll := range []string{"general-email-verification-codes", "general-2fa-email-verification-codes"} {
		n, err := db.Collection(coll).CountDocuments(t.Context(), bson.D{})
		if err != nil || n != 0 {
			t.Fatal("denied mail reserved a challenge")
		}
	}
	p.origin, p.allow = true, true
	if !f.Mail.SendCode(t.Context(), in, true).Success || p.releases != 1 || f.Capture.Count != 1 {
		t.Fatal("admitted call did not release after sending")
	}
}

func TestMailClockRolloverUsesInstanceTimezone(t *testing.T) {
	f, db := verificationtest.New(t, mongoadapters.ForDatabase)
	now := time.Date(2026, 2, 1, 23, 58, 0, 0, time.FixedZone("fixture", 5*60*60+30*60))
	f.Now = func() time.Time { return now }
	f.Limits.Email.Creates = 1
	f.Mail.Random = entropy.GenerateFunc(func(alphabet string, n int) (string, error) {
		if alphabet != "0123456789" || n != 6 {
			t.Fatal("changed email OTP format")
		}
		return "000123", nil
	})
	in := factorhttp.FactorInput{Email: "zone@example.test", Purpose: "registration"}
	send := func() factorhttp.SendCodeResponse { return f.Mail.SendCode(t.Context(), in, false) }
	if !send().Success || f.Capture.Code != "000123" {
		t.Fatal("initial fixed-width code rejected")
	}
	now = now.Add(-time.Minute)
	if !send().MaxSends || f.Capture.Count != 1 {
		t.Fatal("backward clock bypassed daily limit")
	}
	now = now.Add(3 * time.Minute)
	if !send().Success || f.Capture.Count != 2 {
		t.Fatal("local midnight did not reset daily limit")
	}
	n, err := db.Collection("general-email-verification-codes").CountDocuments(t.Context(), bson.M{"email": in.Email, "verificationCreatedDate": now.UnixMilli(), "verificationCode": "000123", "totalCreateTimesToday": 1})
	if err != nil || n != 1 {
		t.Fatal("wrong reserved local-day generation")
	}
}
