package verifier

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/captcha"
	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
)

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

func TestBuiltinHMACIssuanceVerificationAndExpiry(t *testing.T) {
	now := time.Date(2026, 12, 6, 15, 0, 0, 0, time.UTC)

	// Dev mode (empty secret) accepts non-empty tokens and rejects empty tokens.
	devCfg, err := Load(t.Context(), configport.Values{})
	if err != nil {
		t.Fatalf("Load dev: %v", err)
	}
	devAdapter := New(devCfg, nil, fixedClock{now: now})
	res, err := devAdapter.Verify(t.Context(), captcha.VerifyRequest{Token: "dev-any-token"})
	if err != nil || !res.Passed || res.Provider != DriverBuiltin {
		t.Fatalf("dev mode Verify = (%+v, %v)", res, err)
	}
	emptyRes, err := devAdapter.Verify(t.Context(), captcha.VerifyRequest{Token: "   "})
	if err != nil || emptyRes.Passed || emptyRes.Reason != "missing_token" {
		t.Fatalf("empty token Verify = (%+v, %v)", emptyRes, err)
	}

	// Signed mode validates HMAC and expiry deterministically.
	cfg, err := Load(t.Context(), configport.Values{
		"CAPTCHA_DRIVER": "builtin",
		"CAPTCHA_SECRET": "super-secret-key",
	})
	if err != nil {
		t.Fatalf("Load signed: %v", err)
	}
	adapter := New(cfg, nil, fixedClock{now: now})

	validTok := IssueBuiltinToken("super-secret-key", "nonce-42", now.Add(5*time.Minute))
	okRes, err := adapter.Verify(t.Context(), captcha.VerifyRequest{Token: validTok})
	if err != nil || !okRes.Passed || okRes.Score != 1.0 {
		t.Fatalf("valid HMAC token failed: (%+v, %v)", okRes, err)
	}

	// Tampered signature rejected.
	tampered := IssueBuiltinToken("wrong-secret", "nonce-42", now.Add(5*time.Minute))
	badSig, err := adapter.Verify(t.Context(), captcha.VerifyRequest{Token: tampered})
	if err != nil || badSig.Passed || badSig.Reason != "invalid_signature" {
		t.Fatalf("expected invalid_signature, got (%+v, %v)", badSig, err)
	}

	// Expired token rejected.
	expiredTok := IssueBuiltinToken("super-secret-key", "nonce-42", now.Add(-1*time.Second))
	expRes, err := adapter.Verify(t.Context(), captcha.VerifyRequest{Token: expiredTok})
	if err != nil || expRes.Passed || expRes.Reason != "expired" {
		t.Fatalf("expected expired, got (%+v, %v)", expRes, err)
	}
}

func TestRemoteDriversTurnstileAndHCaptchaMockHTTP(t *testing.T) {
	var gotSecret, gotResponse, gotRemoteIP string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		gotSecret = r.FormValue("secret")
		gotResponse = r.FormValue("response")
		gotRemoteIP = r.FormValue("remoteip")
		w.Header().Set("Content-Type", "application/json")
		if gotResponse == "reject-me" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success":     false,
				"error-codes": []string{"invalid-input-response"},
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": true,
			"score":   0.92,
			"action":  "login",
		})
	}))
	defer srv.Close()

	for _, driver := range []string{DriverTurnstile, DriverHCaptcha} {
		t.Run(driver, func(t *testing.T) {
			cfg, err := Load(t.Context(), configport.Values{
				"CAPTCHA_DRIVER":     driver,
				"CAPTCHA_SECRET":     "sec-123",
				"CAPTCHA_VERIFY_URL": srv.URL,
			})
			if err != nil {
				t.Fatalf("Load %s: %v", driver, err)
			}
			adapter := New(cfg, srv.Client(), nil)
			res, err := adapter.Verify(t.Context(), captcha.VerifyRequest{
				Token:      "pass-tok",
				RemotePeer: "203.0.113.10",
				Action:     "login",
			})
			if err != nil || !res.Passed || res.Provider != driver || res.Score != 0.92 {
				t.Fatalf("%s pass Verify = (%+v, %v)", driver, res, err)
			}
			if gotSecret != "sec-123" || gotResponse != "pass-tok" || gotRemoteIP != "203.0.113.10" {
				t.Fatalf("unexpected form fields: secret=%q response=%q remoteip=%q", gotSecret, gotResponse, gotRemoteIP)
			}

			rej, err := adapter.Verify(t.Context(), captcha.VerifyRequest{Token: "reject-me"})
			if err != nil || rej.Passed || rej.Reason != "invalid-input-response" {
				t.Fatalf("%s reject Verify = (%+v, %v)", driver, rej, err)
			}

			mismatch, err := adapter.Verify(t.Context(), captcha.VerifyRequest{Token: "pass-tok", Action: "register"})
			if err != nil || mismatch.Passed || mismatch.Reason != "action_mismatch" {
				t.Fatalf("%s action mismatch = (%+v, %v)", driver, mismatch, err)
			}

			if _, err := New(cfg, nil, nil).Verify(t.Context(), captcha.VerifyRequest{Token: "pass-tok"}); !errors.Is(err, ErrUnavailable) {
				t.Fatalf("expected ErrUnavailable without http client, got %v", err)
			}
		})
	}
}
