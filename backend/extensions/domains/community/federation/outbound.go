package federation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-fed/httpsig"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/federation/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/federation/internal/engine"
)

const (
	outboundDeliverTimeout = 10 * time.Second
	maxRemoteActorBytes    = 256 << 10
)

// SafeHTTPClient structurally matches outboundhttp.safe-client@1 without cross-leaf imports.
type SafeHTTPClient interface {
	Do(*http.Request) (*http.Response, error)
	Fetch(ctx context.Context, rawURL string, headers map[string]string, maxBytes int64) (statusCode int, finalURL string, body []byte, err error)
}

// SignActivityPubRequest signs an outbound ActivityPub HTTP request using github.com/go-fed/httpsig
// (RSA-SHA256 + SHA-256 Digest header covering request-target, host, date, and digest).
func SignActivityPubRequest(req *http.Request, body []byte, keyID, privateKeyPEM string, now time.Time) error {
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
	if req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "application/activity+json; charset=utf-8")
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

func adaptSignedDeliver(client SafeHTTPClient) api.SignedDeliverFunc {
	if client == nil {
		return nil
	}
	return func(ctx context.Context, inboxURL, keyID, privateKeyPEM string, body []byte, now time.Time) (int, error) {
		reqCtx, cancel := context.WithTimeout(ctx, outboundDeliverTimeout)
		defer cancel()
		req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, inboxURL, bytes.NewReader(body))
		if err != nil {
			return 0, err
		}
		req.Header.Set("Accept", "application/activity+json")
		req.Header.Set("User-Agent", "DokiDoki-Federation/1.0")
		if err := SignActivityPubRequest(req, body, keyID, privateKeyPEM, now); err != nil {
			return 0, err
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, err
		}
		defer func() {
			// Delivery response body is discarded after status code inspection.
			_ = resp.Body.Close()
		}()
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return resp.StatusCode, nil
	}
}

func adaptRemoteKeyFetcher(client SafeHTTPClient) api.RemoteKeyFetcher {
	if client == nil {
		return nil
	}
	return func(ctx context.Context, keyID string) (string, error) {
		actorURL := keyID
		if idx := strings.IndexByte(actorURL, '#'); idx > 0 {
			actorURL = actorURL[:idx]
		}
		statusCode, _, body, err := client.Fetch(ctx, actorURL, map[string]string{
			"Accept":     "application/activity+json, application/ld+json",
			"User-Agent": "DokiDoki-Federation/1.0",
		}, maxRemoteActorBytes)
		if err != nil {
			return "", err
		}
		if statusCode < 200 || statusCode >= 300 {
			return "", errors.New("remote actor fetch failed")
		}
		var doc struct {
			PublicKey struct {
				ID           string
				PublicKeyPEM string
			}
		}
		if err := json.Unmarshal(body, &doc); err != nil {
			return "", err
		}
		pemStr := strings.TrimSpace(doc.PublicKey.PublicKeyPEM)
		if pemStr == "" {
			return "", errors.New("remote actor missing publicKeyPem")
		}
		return pemStr, nil
	}
}
