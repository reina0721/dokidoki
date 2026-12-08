// Package checkout implements the default internal HMAC-SHA256 signed callback
// and prepaid checkout adapter providing billing.checkout@1.0.0.
package checkout

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/billing"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/internal/config"
)

const (
	ProviderName             = "internal_prepaid"
	DefaultCallbackPath      = "/api/v1/commerce/payments/callback"
	HeaderPaymentSignature   = "X-Payment-Signature"
	HeaderPaymentTimestamp   = "X-Payment-Timestamp"
	defaultMaxClockSkewSec   = int64(300)
	defaultIntentTTLDuration = 30 * time.Minute
)

// Adapter implements billing.CheckoutProvider using internal prepaid checkout intents
// and HMAC-SHA256 signed webhook callback verification governed by runtimecfg.
type Adapter struct {
	RuntimeCfg runtimecfg.Reader
	Clock      clock.Source
}

// SignCallbackPayload computes the canonical hex HMAC-SHA256 signature over "<timestamp>.<rawBody>".
func SignCallbackPayload(secret, timestamp string, rawBody []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp))
	mac.Write([]byte("."))
	mac.Write(rawBody)
	return hex.EncodeToString(mac.Sum(nil))
}

// CreateIntent prepares an internal payment session for an order.
func (a *Adapter) CreateIntent(ctx context.Context, req billing.PaymentIntentRequest) (billing.PaymentIntent, error) {
	orderID := strings.TrimSpace(req.OrderID)
	if orderID == "" || req.Amount.AmountCents <= 0 {
		return billing.PaymentIntent{}, billing.ErrInvalidAmount
	}
	cur, err := billing.NormalizeCurrency(req.Amount.Currency)
	if err != nil {
		return billing.PaymentIntent{}, err
	}
	channel := strings.TrimSpace(req.Channel)
	if channel == "" {
		channel = ProviderName
	}
	expiresAt := req.ExpiresAt
	if expiresAt <= 0 {
		expiresAt = clock.Now(a.Clock).Add(defaultIntentTTLDuration).UnixMilli()
	}
	return billing.PaymentIntent{
		Provider:    ProviderName,
		ProviderRef: "pi_" + orderID,
		OrderID:     orderID,
		Status:      "pending",
		CheckoutURL: DefaultCallbackPath,
		ClientPayload: map[string]string{
			"orderId":     orderID,
			"channel":     channel,
			"currency":    cur,
			"amountCents": strconv.FormatInt(req.Amount.AmountCents, 10),
		},
		ExpiresAt: expiresAt,
	}, nil
}

// callbackBody maps camelCase JSON keys case-insensitively without json struct tags.
type callbackBody struct {
	OrderID         string
	Provider        string
	ProviderTxID    string
	EventID         string
	Status          string
	AmountCents     int64
	Currency        string
	SettledAtMillis int64
}

// VerifyCallback authenticates an incoming webhook callback payload and parses its settlement event.
func (a *Adapter) VerifyCallback(ctx context.Context, payload billing.CallbackPayload) (billing.CallbackVerification, error) {
	cfg := config.Load(ctx, a.RuntimeCfg)

	sig := strings.TrimSpace(payload.Signature)
	if sig == "" {
		sig = lookupHeader(payload.Headers, HeaderPaymentSignature)
	}
	ts := strings.TrimSpace(payload.Timestamp)
	if ts == "" {
		ts = lookupHeader(payload.Headers, HeaderPaymentTimestamp)
	}

	if cfg.CallbackSignatureRequired {
		if cfg.CallbackSecretKey == "" {
			return billing.CallbackVerification{}, billing.ErrUnavailable
		}
		if sig == "" || ts == "" {
			return billing.CallbackVerification{}, billing.ErrInvalidSignature
		}
		tsSec, ok := parseTimestampSeconds(ts)
		if !ok {
			return billing.CallbackVerification{}, billing.ErrInvalidSignature
		}
		nowSec := clock.Now(a.Clock).Unix()
		skew := nowSec - tsSec
		if skew < 0 {
			skew = -skew
		}
		if skew > defaultMaxClockSkewSec {
			return billing.CallbackVerification{}, billing.ErrInvalidSignature
		}
		provided := strings.TrimPrefix(strings.ToLower(sig), "sha256=")
		expected := SignCallbackPayload(cfg.CallbackSecretKey, ts, payload.RawBody)
		if !hmac.Equal([]byte(provided), []byte(expected)) {
			return billing.CallbackVerification{}, billing.ErrInvalidSignature
		}
	}

	var parsed callbackBody
	if err := json.Unmarshal(payload.RawBody, &parsed); err != nil {
		return billing.CallbackVerification{}, billing.ErrInvalidAmount
	}
	orderID := strings.TrimSpace(parsed.OrderID)
	eventID := strings.TrimSpace(parsed.EventID)
	status := strings.ToLower(strings.TrimSpace(parsed.Status))
	if orderID == "" || eventID == "" || parsed.AmountCents <= 0 {
		return billing.CallbackVerification{}, billing.ErrInvalidAmount
	}
	switch status {
	case "paid", "failed", "refunded":
	default:
		return billing.CallbackVerification{}, billing.ErrInvalidAmount
	}
	cur, err := billing.NormalizeCurrency(parsed.Currency)
	if err != nil {
		return billing.CallbackVerification{}, err
	}
	provider := strings.TrimSpace(parsed.Provider)
	if provider == "" {
		provider = strings.TrimSpace(payload.Provider)
	}
	if provider == "" {
		provider = ProviderName
	}
	settledAt := parsed.SettledAtMillis
	if settledAt <= 0 {
		settledAt = clock.Now(a.Clock).UnixMilli()
	}
	return billing.CallbackVerification{
		OrderID:         orderID,
		Provider:        provider,
		ProviderTxID:    strings.TrimSpace(parsed.ProviderTxID),
		EventID:         eventID,
		Status:          status,
		AmountCents:     parsed.AmountCents,
		Currency:        cur,
		SettledAtMillis: settledAt,
	}, nil
}

func lookupHeader(headers map[string]string, target string) string {
	for k, v := range headers {
		if strings.EqualFold(strings.TrimSpace(k), target) {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func parseTimestampSeconds(raw string) (int64, bool) {
	n, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || n <= 0 {
		return 0, false
	}
	// Accept unix milliseconds (>= 1e12) or unix seconds.
	if n >= 1_000_000_000_000 {
		return n / 1000, true
	}
	return n, true
}
