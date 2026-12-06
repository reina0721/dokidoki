package httpapi

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-fed/httpsig"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/federation/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/federation/internal/engine"
)

// SignRequest signs an HTTP request with RSA-SHA256 + SHA-256 Digest using github.com/go-fed/httpsig.
func SignRequest(req *http.Request, body []byte, keyID, privateKeyPEM string, now time.Time) error {
	privKey, err := engine.ParseRSAPrivateKeyPEM(privateKeyPEM)
	if err != nil {
		return err
	}
	if req.Header.Get("Date") == "" {
		req.Header.Set("Date", now.UTC().Format(http.TimeFormat))
	}
	if req.Host == "" && req.URL != nil {
		req.Host = req.URL.Host
	}
	if req.Header.Get("Host") == "" && req.Host != "" {
		req.Header.Set("Host", req.Host)
	}
	signer, _, err := httpsig.NewSigner(
		[]httpsig.Algorithm{httpsig.RSA_SHA256},
		httpsig.DigestSha256,
		[]string{httpsig.RequestTarget, "host", "date", "digest"},
		httpsig.Signature,
		0,
	)
	if err != nil {
		return err
	}
	return signer.SignRequest(privKey, keyID, req, body)
}

// VerifyInboundSignature verifies an ActivityPub inbox HTTP Signature via github.com/go-fed/httpsig
// and validates the SHA-256 Digest header against bodyBytes to prevent payload tampering.
func VerifyInboundSignature(ctx context.Context, r *http.Request, bodyBytes []byte, fetchKey func(ctx context.Context, keyID string) (string, error)) (keyID string, keyHost string, err error) {
	verifier, err := httpsig.NewVerifier(r)
	if err != nil {
		return "", "", api.ErrInvalidSignature
	}
	keyID = strings.TrimSpace(verifier.KeyId())
	if keyID == "" {
		return "", "", api.ErrInvalidSignature
	}
	u, err := url.Parse(keyID)
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Hostname() == "" {
		return "", "", api.ErrInvalidSignature
	}
	keyHost = strings.ToLower(u.Hostname())

	if err := verifySHA256Digest(r.Header.Get("Digest"), bodyBytes); err != nil {
		return "", "", err
	}
	if fetchKey == nil {
		return "", "", api.ErrInvalidSignature
	}
	pubPEM, err := fetchKey(ctx, keyID)
	if err != nil {
		return "", "", err
	}
	pubKey, err := engine.ParseRSAPublicKeyPEM(pubPEM)
	if err != nil {
		return "", "", api.ErrInvalidSignature
	}
	if err := verifier.Verify(pubKey, httpsig.RSA_SHA256); err != nil {
		return "", "", api.ErrInvalidSignature
	}
	return keyID, keyHost, nil
}

func verifySHA256Digest(headerVal string, body []byte) error {
	trimmed := strings.TrimSpace(headerVal)
	if trimmed == "" {
		return api.ErrInvalidSignature
	}
	sum := sha256.Sum256(body)
	expected := "SHA-256=" + base64.StdEncoding.EncodeToString(sum[:])
	for part := range strings.SplitSeq(trimmed, ",") {
		p := strings.TrimSpace(part)
		if len(p) >= 8 && strings.EqualFold(p[:8], "SHA-256=") {
			candidate := "SHA-256=" + p[8:]
			if subtle.ConstantTimeCompare([]byte(candidate), []byte(expected)) == 1 {
				return nil
			}
		}
	}
	return errors.Join(api.ErrInvalidSignature, errors.New("digest mismatch"))
}
