package federation

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/federation/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/federation/internal/engine"
)

type stubRuntimeCfg struct {
	raw string
}

func (s stubRuntimeCfg) GetRaw(_ context.Context, ns string) ([]byte, int64, bool, error) {
	if ns != "federation" || s.raw == "" {
		return nil, 0, false, nil
	}
	return []byte(s.raw), 1, true, nil
}

type fakeRedirectSafeClient struct {
	dialedHosts    []string
	noRedirectUsed bool
	redirectTo     string
}

func (c *fakeRedirectSafeClient) Do(req *http.Request) (*http.Response, error) {
	c.dialedHosts = append(c.dialedHosts, req.URL.Hostname())
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("")), Request: req}, nil
}

func (c *fakeRedirectSafeClient) DoNoRedirect(req *http.Request) (*http.Response, error) {
	c.noRedirectUsed = true
	c.dialedHosts = append(c.dialedHosts, req.URL.Hostname())
	if c.redirectTo != "" {
		return nil, errors.New("outbound request redirect blocked by policy")
	}
	return &http.Response{StatusCode: http.StatusAccepted, Body: io.NopCloser(strings.NewReader("")), Request: req}, nil
}

func (c *fakeRedirectSafeClient) Fetch(ctx context.Context, rawURL string, headers map[string]string, maxBytes int64) (int, string, []byte, error) {
	return c.FetchWithRedirectCheck(ctx, rawURL, headers, maxBytes, nil)
}

func (c *fakeRedirectSafeClient) FetchWithRedirectCheck(
	ctx context.Context,
	rawURL string,
	_ map[string]string,
	_ int64,
	allowTarget func(ctx context.Context, target *url.URL) error,
) (int, string, []byte, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return 0, "", nil, err
	}
	if allowTarget != nil {
		if err := allowTarget(ctx, u); err != nil {
			return 0, "", nil, err
		}
	}
	c.dialedHosts = append(c.dialedHosts, u.Hostname())
	if c.redirectTo != "" {
		hop, err := url.Parse(c.redirectTo)
		if err != nil {
			return 0, "", nil, err
		}
		if allowTarget != nil {
			if err := allowTarget(ctx, hop); err != nil {
				return 0, "", nil, err
			}
		}
		c.dialedHosts = append(c.dialedHosts, hop.Hostname())
	}
	return http.StatusOK, rawURL, []byte(`{}`), nil
}

func TestFederationOutboundBlocksRedirectToBlockedHost(t *testing.T) {
	_, privPEM, err := engine.GenerateRSAKeyPairPEM(nil)
	if err != nil {
		t.Fatal(err)
	}
	cfg := stubRuntimeCfg{raw: `{"enabled":true,"blockedDomains":"evil.example"}`}

	// 1. Outbound signed POST must use DoNoRedirect and never dial a blocked domain.
	postClient := &fakeRedirectSafeClient{redirectTo: "https://evil.example/inbox"}
	deliver := adaptSignedDeliver(postClient, nil, cfg)
	if _, err := deliver(t.Context(), "https://evil.example/inbox", "https://doki.example/actors/a#main-key", privPEM, []byte(`{}`), time.Now()); !errors.Is(err, api.ErrDomainBlocked) {
		t.Fatalf("expected ErrDomainBlocked for blocked target, got %v", err)
	}
	if len(postClient.dialedHosts) != 0 {
		t.Fatalf("blocked domain must never be dialed: %v", postClient.dialedHosts)
	}
	if _, err := deliver(t.Context(), "https://good.example/inbox", "https://doki.example/actors/a#main-key", privPEM, []byte(`{}`), time.Now()); err == nil || !postClient.noRedirectUsed {
		t.Fatalf("expected DoNoRedirect to reject 307 redirect, noRedirectUsed=%v err=%v", postClient.noRedirectUsed, err)
	}

	// 2. Remote key GET redirecting allowed -> blocked must abort BEFORE dialing blocked host.
	getClient := &fakeRedirectSafeClient{redirectTo: "https://evil.example/bounce"}
	fetchKey := adaptRemoteKeyFetcher(getClient, nil, cfg)
	if _, err := fetchKey(t.Context(), "https://good.example/users/alice#main-key"); !errors.Is(err, api.ErrDomainBlocked) {
		t.Fatalf("expected ErrDomainBlocked on redirect hop to blocked domain, got %v", err)
	}
	for _, h := range getClient.dialedHosts {
		if h == "evil.example" {
			t.Fatalf("blocked redirect target evil.example was dialed: %v", getClient.dialedHosts)
		}
	}
}
