package systemupdate

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"
)

type fakePublicOnlySafeClient struct{}

func (fakePublicOnlySafeClient) Do(*http.Request) (*http.Response, error) {
	return nil, errors.New("public-only safe client should be bypassed for operator targets")
}

func (fakePublicOnlySafeClient) DoNoRedirect(*http.Request) (*http.Response, error) {
	return nil, errors.New("public-only safe client should be bypassed for operator targets")
}

func TestOperatorTargetAddressPolicyAllowsClusterNetworksAndBlocksCloudMetadata(t *testing.T) {
	allowed := []string{
		"8.8.8.8",
		"10.24.1.15",
		"172.16.0.10",
		"172.31.255.254",
		"192.168.50.4",
		"100.64.0.1",
		"100.100.100.100",
		"127.0.0.1",
		"::1",
		"fd12:3456:789a::1",
		"2606:4700:4700::1111",
	}
	for _, raw := range allowed {
		ip := netip.MustParseAddr(raw)
		if !isAllowedOperatorTargetAddr(ip) {
			t.Errorf("expected operator cluster address %s to be allowed", raw)
		}
	}

	blocked := []string{
		"169.254.169.254",
		"169.254.170.2",
		"169.254.0.1",
		"::ffff:169.254.169.254",
		"fd00:ec2::254",
		"fd00:ec2::1",
		"fe80::1",
		"0.0.0.0",
		"0.1.2.3",
		"255.255.255.255",
		"224.0.0.1",
		"::",
		"ff02::1",
	}
	for _, raw := range blocked {
		ip := netip.MustParseAddr(raw)
		if isAllowedOperatorTargetAddr(ip) {
			t.Errorf("expected cloud metadata or invalid address %s to be blocked", raw)
		}
	}
}

func TestOperatorTargetClientAllowsLoopbackHTTPDisablesRedirectsAndHonorsTimeout(t *testing.T) {
	var redirectFollowed atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/deploy":
			if r.Header.Get("X-DokiDoki-Signature") == "" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"accepted":true}`))
		case "/redirect-to-imds":
			http.Redirect(w, r, "http://169.254.169.254/latest/meta-data/", http.StatusFound)
		case "/redirect-target":
			redirectFollowed.Store(true)
			w.WriteHeader(http.StatusOK)
		case "/redirect-local":
			http.Redirect(w, r, "/redirect-target", http.StatusTemporaryRedirect)
		case "/slow":
			select {
			case <-r.Context().Done():
			case <-time.After(300 * time.Millisecond):
				w.WriteHeader(http.StatusOK)
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client, cleanup := resolveOperatorHTTPClient(fakePublicOnlySafeClient{})
	if cleanup != nil {
		defer cleanup()
	}
	post := adaptSafeHTTPPoster(client)
	get := adaptSafeHTTPGetter(client)

	// 1. Plain HTTP loopback/cluster webhook POST with HMAC header succeeds instead of failing public-only scheme/IP block.
	code, err := post(t.Context(), srv.URL+"/deploy", map[string]string{"X-DokiDoki-Signature": "sha256=abc"}, []byte(`{}`), 5*time.Second)
	if err != nil || code != http.StatusAccepted {
		t.Fatalf("operator loopback HTTP POST failed: code=%d err=%v", code, err)
	}

	// 2. HTTP redirects are NEVER followed (neither to local targets nor to cloud metadata 169.254.169.254).
	code, err = post(t.Context(), srv.URL+"/redirect-local", map[string]string{"X-DokiDoki-Signature": "sha256=abc"}, []byte(`{}`), 5*time.Second)
	if err != nil || code != http.StatusTemporaryRedirect || redirectFollowed.Load() {
		t.Fatalf("expected 307 without following redirect, got code=%d err=%v followed=%v", code, err, redirectFollowed.Load())
	}
	code, _, err = get(t.Context(), srv.URL+"/redirect-to-imds", 1024, 5*time.Second)
	if err != nil || code != http.StatusFound {
		t.Fatalf("expected unfollowed 302 response from redirect-to-imds, got code=%d err=%v", code, err)
	}

	// 3. Direct cloud metadata targets are blocked before dialing.
	for _, blockedURL := range []string{
		"http://169.254.169.254/latest/meta-data/",
		"http://[fd00:ec2::254]/latest/meta-data/",
		"http://metadata.google.internal/computeMetadata/v1/",
		"http://user:pass@127.0.0.1:8080/deploy",
	} {
		if _, bErr := post(t.Context(), blockedURL, nil, []byte(`{}`), 2*time.Second); bErr == nil {
			t.Fatalf("expected blocked URL %s to be rejected", blockedURL)
		}
	}

	// 4. Per-request timeout context cancels slow target within configured timeout.
	if _, tErr := post(t.Context(), srv.URL+"/slow", nil, []byte(`{}`), 40*time.Millisecond); !errors.Is(tErr, context.DeadlineExceeded) {
		t.Fatalf("expected context.DeadlineExceeded on slow webhook, got %v", tErr)
	}
}
