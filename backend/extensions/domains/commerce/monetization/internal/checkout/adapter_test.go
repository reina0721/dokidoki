package checkout

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/billing"
)

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

type cfgReader struct{ raw []byte }

func (r cfgReader) GetRaw(_ context.Context, _ string) ([]byte, int64, bool, error) {
	return r.raw, 1, len(r.raw) > 0, nil
}

func TestCreateIntentAndSignedCallbackVerification(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	secret := "whsec_test_secret_12345"
	adapter := &Adapter{
		RuntimeCfg: cfgReader{raw: []byte(`{"callbackSignatureRequired":true,"callbackSecretKey":"` + secret + `"}`)},
		Clock:      fixedClock{t: now},
	}

	intent, err := adapter.CreateIntent(t.Context(), billing.PaymentIntentRequest{
		OrderID:        "ord-100",
		BuyerAccountID: "acct-buyer",
		Amount:         billing.Money{AmountCents: 2500, Currency: "cny"},
	})
	if err != nil || intent.Provider != ProviderName || intent.Status != "pending" || intent.ClientPayload["currency"] != "CNY" {
		t.Fatalf("unexpected intent: %+v err=%v", intent, err)
	}

	body := []byte(`{"orderId":"ord-100","eventId":"evt-1","providerTxId":"gw-tx-1","status":"paid","amountCents":2500,"currency":"CNY"}`)
	ts := strconv.FormatInt(now.Unix(), 10)
	sig := SignCallbackPayload(secret, ts, body)

	// Valid signature (with sha256= prefix) succeeds.
	ver, err := adapter.VerifyCallback(t.Context(), billing.CallbackPayload{
		RawBody:   body,
		Signature: "sha256=" + sig,
		Timestamp: ts,
	})
	if err != nil || ver.OrderID != "ord-100" || ver.EventID != "evt-1" || ver.AmountCents != 2500 || ver.Status != "paid" {
		t.Fatalf("VerifyCallback failed: ver=%+v err=%v", ver, err)
	}

	// Tampered body fails with ErrInvalidSignature.
	tampered := []byte(`{"orderId":"ord-100","eventId":"evt-1","status":"paid","amountCents":9999,"currency":"CNY"}`)
	if _, err := adapter.VerifyCallback(t.Context(), billing.CallbackPayload{
		RawBody:   tampered,
		Signature: sig,
		Timestamp: ts,
	}); !errors.Is(err, billing.ErrInvalidSignature) {
		t.Fatalf("expected ErrInvalidSignature on tampered body, got %v", err)
	}

	// Expired timestamp (>300s skew) fails with ErrInvalidSignature.
	staleTS := strconv.FormatInt(now.Add(-10*time.Minute).Unix(), 10)
	staleSig := SignCallbackPayload(secret, staleTS, body)
	if _, err := adapter.VerifyCallback(t.Context(), billing.CallbackPayload{
		RawBody:   body,
		Signature: staleSig,
		Timestamp: staleTS,
	}); !errors.Is(err, billing.ErrInvalidSignature) {
		t.Fatalf("expected ErrInvalidSignature on stale timestamp, got %v", err)
	}

	// Missing secret while signature is required fails closed with ErrUnavailable.
	unconfigured := &Adapter{
		RuntimeCfg: cfgReader{raw: []byte(`{"callbackSignatureRequired":true,"callbackSecretKey":""}`)},
		Clock:      fixedClock{t: now},
	}
	if _, err := unconfigured.VerifyCallback(t.Context(), billing.CallbackPayload{
		RawBody:   body,
		Signature: sig,
		Timestamp: ts,
	}); !errors.Is(err, billing.ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable when secret unconfigured, got %v", err)
	}

	// Unsigned callback accepted only when callbackSignatureRequired is explicitly false.
	unsigned := &Adapter{
		RuntimeCfg: cfgReader{raw: []byte(`{"callbackSignatureRequired":false}`)},
		Clock:      fixedClock{t: now},
	}
	if _, err := unsigned.VerifyCallback(t.Context(), billing.CallbackPayload{RawBody: body}); err != nil {
		t.Fatalf("expected unsigned mode to succeed, got %v", err)
	}
}
