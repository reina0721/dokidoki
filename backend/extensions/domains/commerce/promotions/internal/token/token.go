// Package token mints and verifies HMAC-SHA256 signed impression tokens used to
// authenticate and deduplicate native feed promotion impression and click events.
package token

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"

	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/promotions/api"
)

const (
	tokenVersion = "v1"
	// fallbackSigningKey is used only when runtimecfg impressionSigningSecret is unset.
	fallbackSigningKey = "dokidoki-promotions-impression-token-default-key"
)

// Claims represents the signed payload embedded in an impression token.
// Encoded via a compact pipe-delimited or JSON map without struct json tags.
type Claims struct {
	TokenID         string
	CampaignID      string
	CreativeID      string
	ViewerAccountID string
	BillingModel    string
	BidCents        int64
	IssuedAt        int64
	ExpiresAt       int64
}

func effectiveKey(secret string) []byte {
	s := strings.TrimSpace(secret)
	if s == "" {
		s = fallbackSigningKey
	}
	return []byte("promotions-impression-token\x00" + s)
}

// Sign serializes claims and appends a constant-time-verifiable HMAC-SHA256 tag.
func Sign(secret string, c Claims) (string, error) {
	if strings.TrimSpace(c.TokenID) == "" || strings.TrimSpace(c.CampaignID) == "" || c.ExpiresAt <= 0 {
		return "", api.ErrInvalidImpressionTok
	}
	rawPayload, err := json.Marshal(map[string]any{
		"t": c.TokenID,
		"c": c.CampaignID,
		"r": c.CreativeID,
		"v": c.ViewerAccountID,
		"m": c.BillingModel,
		"b": c.BidCents,
		"i": c.IssuedAt,
		"e": c.ExpiresAt,
	})
	if err != nil {
		return "", err
	}
	enc := base64.RawURLEncoding.EncodeToString(rawPayload)
	signingInput := tokenVersion + "." + enc
	mac := hmac.New(sha256.New, effectiveKey(secret))
	_, _ = mac.Write([]byte(signingInput)) // hash.Hash.Write never returns an error.
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return signingInput + "." + sig, nil
}

// Verify checks format, HMAC-SHA256 signature, and expiration at nowMillis.
func Verify(secret, rawToken string, nowMillis int64) (Claims, error) {
	parts := strings.Split(strings.TrimSpace(rawToken), ".")
	if len(parts) != 3 || parts[0] != tokenVersion {
		return Claims{}, api.ErrInvalidImpressionTok
	}
	signingInput := parts[0] + "." + parts[1]
	sigBytes, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(sigBytes) != sha256.Size {
		return Claims{}, api.ErrInvalidImpressionTok
	}
	mac := hmac.New(sha256.New, effectiveKey(secret))
	_, _ = mac.Write([]byte(signingInput)) // hash.Hash.Write never returns an error.
	if !hmac.Equal(sigBytes, mac.Sum(nil)) {
		return Claims{}, api.ErrInvalidImpressionTok
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return Claims{}, api.ErrInvalidImpressionTok
	}
	var raw map[string]any
	if err := json.Unmarshal(payloadBytes, &raw); err != nil {
		return Claims{}, api.ErrInvalidImpressionTok
	}
	claims := Claims{
		TokenID:         strVal(raw["t"]),
		CampaignID:      strVal(raw["c"]),
		CreativeID:      strVal(raw["r"]),
		ViewerAccountID: strVal(raw["v"]),
		BillingModel:    strVal(raw["m"]),
		BidCents:        int64Val(raw["b"]),
		IssuedAt:        int64Val(raw["i"]),
		ExpiresAt:       int64Val(raw["e"]),
	}
	if claims.TokenID == "" || claims.CampaignID == "" || claims.ExpiresAt <= 0 {
		return Claims{}, api.ErrInvalidImpressionTok
	}
	if nowMillis > claims.ExpiresAt {
		return Claims{}, api.ErrExpiredImpressionTok
	}
	return claims, nil
}

func strVal(v any) string {
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

func int64Val(v any) int64 {
	switch n := v.(type) {
	case float64:
		return int64(n)
	case int64:
		return n
	default:
		return 0
	}
}

// IsTokenError reports whether err is either an invalid or expired token failure.
func IsTokenError(err error) bool {
	return errors.Is(err, api.ErrInvalidImpressionTok) || errors.Is(err, api.ErrExpiredImpressionTok)
}
