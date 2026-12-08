package httpapi

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/http"
	"slices"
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

// VerifyInboundSignature binds the signed target and body to one remote actor.
func VerifyInboundSignature(ctx context.Context, r *http.Request, bodyBytes []byte, actor string, now time.Time, fetchKey api.RemoteKeyFetcher) (api.RemoteKey, error) {
	invalid := api.ErrInvalidSignature
	if fetchKey == nil || r.Host == "" || len(r.Header.Values("Date")) != 1 || len(r.Header.Values("Digest")) != 1 ||
		len(r.Header.Values("Host")) > 1 || (len(r.Header.Values("Host")) == 1 && r.Header.Get("Host") != r.Host) {
		return api.RemoteKey{}, invalid
	}
	date, err := http.ParseTime(r.Header.Get("Date"))
	if err != nil || now.Sub(date).Abs() > 5*time.Minute || !signedInboxHeaders(r.Header) {
		return api.RemoteKey{}, invalid
	}
	verifier, err := httpsig.NewVerifier(r)
	if err != nil {
		return api.RemoteKey{}, invalid
	}
	keyID := verifier.KeyId()
	owner, fragment, ok := strings.Cut(keyID, "#")
	if !ok || fragment == "" || owner != actor || len(keyID) > 2048 {
		return api.RemoteKey{}, invalid
	}
	if err := verifySHA256Digest(r.Header.Get("Digest"), bodyBytes); err != nil {
		return api.RemoteKey{}, err
	}
	key, err := fetchKey(ctx, keyID)
	if err != nil {
		return api.RemoteKey{}, err
	}
	pubKey, err := engine.ParseRSAPublicKeyPEM(key.PublicKeyPEM)
	if err != nil || verifier.Verify(pubKey, httpsig.RSA_SHA256) != nil {
		return api.RemoteKey{}, invalid
	}
	return key, nil
}

// go-fed/httpsig splits parameters on commas and defaults to signing Date alone.
// Reject ambiguous parameters before passing the same header to its verifier.
func signedInboxHeaders(h http.Header) bool {
	if len(h.Values("Signature"))+len(h.Values("Authorization")) != 1 {
		return false
	}
	raw := h.Get("Signature")
	if raw == "" {
		var ok bool
		raw, ok = strings.CutPrefix(h.Get("Authorization"), "Signature ")
		if !ok {
			return false
		}
	}
	params := make(map[string]string)
	for part := range strings.SplitSeq(raw, ",") {
		name, value, ok := strings.Cut(part, "=")
		if !ok || name == "" || strings.TrimSpace(name) != name {
			return false
		}
		if _, dup := params[name]; dup {
			return false
		}
		params[name] = strings.Trim(value, `"`)
	}
	fields := strings.Split(strings.ToLower(params["headers"]), " ")
	for _, field := range []string{httpsig.RequestTarget, "host", "date", "digest"} {
		if !slices.Contains(fields, field) {
			return false
		}
	}
	return true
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
