package federation

import (
	"bytes"
	"context"
	"encoding/json"

	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-fed/httpsig"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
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
	DoNoRedirect(*http.Request) (*http.Response, error)
	Fetch(ctx context.Context, rawURL string, headers map[string]string, maxBytes int64) (statusCode int, finalURL string, body []byte, err error)
	FetchWithRedirectCheck(ctx context.Context, rawURL string, headers map[string]string, maxBytes int64, allowTarget func(ctx context.Context, target *url.URL) error) (statusCode int, finalURL string, body []byte, err error)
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

func adaptSignedDeliver(client SafeHTTPClient, store api.Store, runtimeCfg runtimecfg.Reader) api.SignedDeliverFunc {
	if client == nil {
		return nil
	}
	return func(ctx context.Context, inboxURL, keyID, privateKeyPEM string, body []byte, now time.Time) (int, error) {
		target, err := url.Parse(inboxURL)
		if err != nil || !strings.EqualFold(target.Scheme, "https") || target.Hostname() == "" || target.User != nil {
			return 0, api.ErrInvalidActivity
		}
		dec, err := engine.EvaluateDomainWith(ctx, store, runtimeCfg, target.Hostname())
		if err != nil {
			return 0, err
		}
		if !dec.Allowed {
			return 0, api.ErrDomainBlocked
		}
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
		// Signed ActivityPub POSTs cover (request-target) and host; never follow 3xx redirects.
		resp, err := client.DoNoRedirect(req)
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

func adaptRemoteKeyFetcher(client SafeHTTPClient, store api.Store, runtimeCfg runtimecfg.Reader) api.RemoteKeyFetcher {
	if client == nil {
		return nil
	}
	return func(ctx context.Context, keyID string) (api.RemoteKey, error) {
		actorURL, fragment, ok := strings.Cut(keyID, "#")
		actor, err := url.Parse(actorURL)
		if !ok || fragment == "" || err != nil || actor.Scheme != "https" || actor.User != nil || actor.Hostname() == "" {
			return api.RemoteKey{}, api.ErrInvalidSignature
		}
		reqCtx, cancel := context.WithTimeout(ctx, outboundDeliverTimeout)
		defer cancel()
		allowHop := func(hopCtx context.Context, target *url.URL) error {
			if target == nil || target.Scheme != "https" || target.User != nil || target.Hostname() == "" {
				return api.ErrInvalidSignature
			}
			dec, err := engine.EvaluateDomainWith(hopCtx, store, runtimeCfg, target.Hostname())
			if err != nil {
				return err
			}
			if !dec.Allowed {
				return api.ErrDomainBlocked
			}
			if !strings.EqualFold(target.Host, actor.Host) {
				return api.ErrInvalidSignature
			}
			return nil
		}
		statusCode, finalURL, body, err := client.FetchWithRedirectCheck(reqCtx, actorURL, map[string]string{
			"Accept":     "application/activity+json, application/ld+json",
			"User-Agent": "DokiDoki-Federation/1.0",
		}, maxRemoteActorBytes+1, allowHop)
		if err != nil {
			return api.RemoteKey{}, err
		}
		if statusCode < 200 || statusCode >= 300 || len(body) > maxRemoteActorBytes || finalURL != actorURL {
			return api.RemoteKey{}, api.ErrInvalidSignature
		}
		var doc struct {
			ID        string
			Inbox     string
			PublicKey struct {
				ID           string
				Owner        string
				PublicKeyPEM string
			}
		}
		if err := json.Unmarshal(body, &doc); err != nil {
			return api.RemoteKey{}, err
		}
		if doc.ID != actorURL || doc.PublicKey.Owner != doc.ID || doc.PublicKey.ID != keyID {
			return api.RemoteKey{}, api.ErrInvalidSignature
		}
		inbox, err := url.Parse(doc.Inbox)
		if err != nil || inbox.Scheme != "https" || !strings.EqualFold(inbox.Host, actor.Host) || inbox.User != nil || inbox.Fragment != "" {
			return api.RemoteKey{}, api.ErrInvalidSignature
		}
		key, err := engine.ParseRSAPublicKeyPEM(doc.PublicKey.PublicKeyPEM)
		if err != nil || key.N.BitLen() < 2048 || key.N.BitLen() > 8192 {
			return api.RemoteKey{}, api.ErrInvalidSignature
		}
		return api.RemoteKey{PublicKeyPEM: doc.PublicKey.PublicKeyPEM, InboxURL: doc.Inbox}, nil
	}
}
