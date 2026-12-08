package token

import (
	"errors"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/promotions/api"
)

func TestSignVerifyTamperAndExpiry(t *testing.T) {
	now := int64(1765000000000)
	in := Claims{
		TokenID:         "tok-001",
		CampaignID:      "camp-001",
		CreativeID:      "cr-001",
		ViewerAccountID: "viewer-42",
		BillingModel:    api.BillingModelCPM,
		BidCents:        1500,
		IssuedAt:        now,
		ExpiresAt:       now + 60_000,
	}

	signed, err := Sign("super-secret-key", in)
	if err != nil {
		t.Fatalf("Sign failed: %v", err)
	}
	got, err := Verify("super-secret-key", signed, now+30_000)
	if err != nil {
		t.Fatalf("Verify failed: %v", err)
	}
	if got != in {
		t.Fatalf("claims mismatch: got=%+v want=%+v", got, in)
	}

	// Wrong secret must be rejected.
	if _, err := Verify("wrong-secret", signed, now+10_000); !errors.Is(err, api.ErrInvalidImpressionTok) {
		t.Fatalf("wrong secret: got %v, want ErrInvalidImpressionTok", err)
	}

	// Tampered payload must be rejected.
	parts := strings.Split(signed, ".")
	tampered := parts[0] + "." + parts[1] + "A." + parts[2]
	if _, err := Verify("super-secret-key", tampered, now+10_000); !errors.Is(err, api.ErrInvalidImpressionTok) {
		t.Fatalf("tampered token: got %v, want ErrInvalidImpressionTok", err)
	}

	// Expired token must be rejected with ErrExpiredImpressionTok.
	if _, err := Verify("super-secret-key", signed, now+60_001); !errors.Is(err, api.ErrExpiredImpressionTok) {
		t.Fatalf("expired token: got %v, want ErrExpiredImpressionTok", err)
	}

	// Empty secret uses deterministic fallback cleanly.
	fallbackTok, err := Sign("", in)
	if err != nil {
		t.Fatalf("fallback Sign failed: %v", err)
	}
	if _, err := Verify("", fallbackTok, now+1000); err != nil {
		t.Fatalf("fallback Verify failed: %v", err)
	}
}
