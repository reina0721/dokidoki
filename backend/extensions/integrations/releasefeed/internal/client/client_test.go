package client

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/release"
)

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

func TestUniversalSchemaRootAndDeepGatewayMultiOriginFallbackAndSSRF(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	pub, priv, err := release.GenerateSigningKey()
	if err != nil {
		t.Fatal(err)
	}

	serverPayload := []byte("zstd-server-payload-v1.5.0-universal")
	serverSum := sha256.Sum256(serverPayload)
	serverSHA := hex.EncodeToString(serverSum[:])

	consolePayload := []byte("console-static-bundle-v1.5.0")
	consoleSum := sha256.Sum256(consolePayload)
	consoleSHA := hex.EncodeToString(consoleSum[:])

	// Stand up an external CDN server on a separate port/origin to verify:
	// 1. Custom cross-origin extensionless presigned URLs work;
	// 2. Private feed Bearer credentials are NEVER leaked to the external CDN;
	// 3. Primary URL 502 seamlessly fails over to the secondary relative URL.
	var cdnSawAuth atomic.Bool
	var brokenHits atomic.Int32
	cdnMux := http.NewServeMux()
	cdnMux.HandleFunc("/objects/a8f9c2", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			cdnSawAuth.Store(true)
		}
		if r.URL.Query().Get("sig") != "presigned123" {
			http.Error(w, "missing signature query", http.StatusForbidden)
			return
		}
		_, _ = w.Write(consolePayload)
	})
	cdnMux.HandleFunc("/broken-primary", func(w http.ResponseWriter, _ *http.Request) {
		brokenHits.Add(1)
		http.Error(w, "bad gateway", http.StatusBadGateway)
	})
	cdnSrv := httptest.NewTLSServer(cdnMux)
	defer cdnSrv.Close()

	exp := now.Add(24 * time.Hour)
	idx := release.UpdateIndex{
		SchemaVersion: release.FeedSchemaVersion,
		Sequence:      12,
		GeneratedAt:   now,
		ExpiresAt:     &exp,
		BaseURL:       "/ops/ota/dokidoki/",
		Channels: map[string]release.ChannelEntry{
			"stable": {
				LatestVersion: "1.5.0",
				Releases: []release.ReleaseEntry{
					{
						Version:     "1.5.0",
						PublishedAt: now,
						NotesURL:    "notes/1.5.0.md",
						Resources: []release.ResourceSpec{
							{
								ID:        "server-linux-amd64",
								Component: "server",
								Kind:      "executable",
								Match:     release.ResourceSelector{Profile: "serverfull", OS: "linux", Arch: "amd64"},
								URLs: []string{
									cdnSrv.URL + "/broken-primary",
									"pkgs/1.5.0/server-linux.tar.zst",
								},
								Size:    int64(len(serverPayload)),
								Digest:  "sha256:" + serverSHA,
								Format:  "tar.zst",
								Extract: release.ExtractSpec{Mode: "single_file", Entry: "bin/dokidoki"},
							},
							{
								ID:        "console-bundle",
								Component: "console",
								Kind:      "bundle",
								Match:     release.ResourceSelector{OS: "*", Arch: "*"},
								URL:       cdnSrv.URL + "/objects/a8f9c2?sig=presigned123",
								Size:      int64(len(consolePayload)),
								Digest:    consoleSHA,
								Format:    "tar.zst",
								Extract:   release.ExtractSpec{Mode: "directory", StripComponents: 1},
							},
						},
					},
				},
			},
		},
	}
	if err := release.SignUpdateIndex([]ed25519.PrivateKey{priv}, &idx); err != nil {
		t.Fatal(err)
	}
	idxJSON, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		t.Fatal(err)
	}

	feedMux := http.NewServeMux()
	requireFeedAuth := func(w http.ResponseWriter, r *http.Request) bool {
		if r.Header.Get("Authorization") != "Bearer feed-secret-token" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return false
		}
		return true
	}
	// Serve the exact same universal schema at BOTH root "/" and deep route "/ops/ota/dokidoki".
	feedMux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		if !requireFeedAuth(w, r) {
			return
		}
		_, _ = w.Write(idxJSON)
	})
	feedMux.HandleFunc("/ops/ota/dokidoki", func(w http.ResponseWriter, r *http.Request) {
		if !requireFeedAuth(w, r) {
			return
		}
		_, _ = w.Write(idxJSON)
	})
	feedMux.HandleFunc("/ops/ota/dokidoki/pkgs/1.5.0/server-linux.tar.zst", func(w http.ResponseWriter, r *http.Request) {
		if !requireFeedAuth(w, r) {
			return
		}
		_, _ = w.Write(serverPayload)
	})
	feedMux.HandleFunc("/ops/ota/dokidoki/notes/1.5.0.md", func(w http.ResponseWriter, r *http.Request) {
		if !requireFeedAuth(w, r) {
			return
		}
		_, _ = w.Write([]byte("Release 1.5.0 universal schema notes"))
	})
	feedSrv := httptest.NewTLSServer(feedMux)
	defer feedSrv.Close()

	// Build a shared TLS test client trusting both httptest servers.
	baseTransport := feedSrv.Client().Transport.(*http.Transport).Clone()
	pool := baseTransport.TLSClientConfig.RootCAs
	pool.AddCert(cdnSrv.Certificate())
	sharedHTTP := &http.Client{Transport: baseTransport}

	// 1. SSRF Negative Control: without loopback CIDR allowlist, 127.0.0.1 and 169.254.169.254 are blocked.
	strictClient := New(Settings{TrustedKeys: []release.PublicKey{pub}}, sharedHTTP, fixedClock{now}, nil)
	if _, err := strictClient.FetchIndex(t.Context(), release.Endpoint{
		URL:     feedSrv.URL,
		Channel: "stable",
	}); err == nil {
		t.Fatal("expected SSRF block on loopback without allowlist")
	} else if kind, _ := release.ClassifyError(err); kind != release.ErrBlockedAddress {
		t.Fatalf("expected ErrBlockedAddress, got %v (%v)", kind, err)
	}
	if _, err := strictClient.FetchIndex(t.Context(), release.Endpoint{
		URL:     "https://169.254.169.254/latest/meta-data",
		Channel: "stable",
	}); err == nil {
		t.Fatal("cloud metadata IP was not blocked")
	}

	// 2. Allow loopback for local test servers and test BOTH root domain entry and /ops/ota/dokidoki?env=prod entry!
	loopbackCIDRs := []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("::1/128")}
	c := New(Settings{
		TrustedKeys:         []release.PublicKey{pub},
		AllowedCIDRs:        loopbackCIDRs,
		PerURLRetryAttempts: 2,
	}, sharedHTTP, fixedClock{now}, nil)

	for _, entryURL := range []string{feedSrv.URL, feedSrv.URL + "/ops/ota/dokidoki?env=prod"} {
		ep := release.Endpoint{
			URL:         entryURL,
			Channel:     "stable",
			Auth:        release.AuthBearer,
			BearerToken: "feed-secret-token",
			MinSequence: 12,
		}
		verified, err := c.FetchIndex(t.Context(), ep)
		if err != nil {
			t.Fatalf("FetchIndex(%s): %v", entryURL, err)
		}
		if verified.LatestVersion != "1.5.0" || verified.MatchedKeyID != pub.ID || len(verified.Releases) != 1 {
			t.Fatalf("unexpected verified index: %+v", verified)
		}

		rel := verified.Releases[0]
		noteText, err := c.FetchText(t.Context(), ep, verified.EffectiveDocURL, verified.EffectiveBase, rel.NotesURL, 4096)
		if err != nil || noteText != "Release 1.5.0 universal schema notes" {
			t.Fatalf("FetchText notesUrl failed: %q (%v)", noteText, err)
		}

		// Match server resource and verify fallback from broken primary CDN to secondary relative mirror + progress callback!
		srvRes, ok, err := release.MatchResource(rel.Resources, release.RuntimeCoordinates{
			Component: "server",
			Profile:   "serverfull",
			OS:        "linux",
			Arch:      "amd64",
		})
		if err != nil || !ok {
			t.Fatalf("MatchResource server: ok=%v err=%v", ok, err)
		}
		dstFile, err := os.Create(filepath.Join(t.TempDir(), "server.tar.zst"))
		if err != nil {
			t.Fatal(err)
		}
		var progressCalls int
		usedURL, err := c.DownloadResource(t.Context(), ep, verified.EffectiveDocURL, verified.EffectiveBase, srvRes, dstFile, func(got, total int64, _ string) {
			progressCalls++
			if got > total {
				t.Errorf("progress exceeded total: %d > %d", got, total)
			}
		})
		_ = dstFile.Close() // Test file closed after verifying download completion.
		if err != nil {
			t.Fatalf("DownloadResource server with fallback: %v", err)
		}
		if usedURL != feedSrv.URL+"/ops/ota/dokidoki/pkgs/1.5.0/server-linux.tar.zst" || progressCalls == 0 || brokenHits.Load() < 2 {
			t.Fatalf("unexpected fallback result: used=%q progressCalls=%d brokenHits=%d", usedURL, progressCalls, brokenHits.Load())
		}

		// Match cross-platform console resource from cross-origin presigned URL and ensure Bearer token did NOT leak!
		uiRes, ok, err := release.MatchResource(rel.Resources, release.RuntimeCoordinates{
			Component: "console",
			OS:        "darwin",
			Arch:      "arm64",
		})
		if err != nil || !ok {
			t.Fatalf("MatchResource console: ok=%v err=%v", ok, err)
		}
		var uiBuf bytes.Buffer
		_, err = c.DownloadResource(t.Context(), ep, verified.EffectiveDocURL, verified.EffectiveBase, uiRes, &uiBuf, nil)
		if err != nil || !bytes.Equal(uiBuf.Bytes(), consolePayload) {
			t.Fatalf("DownloadResource console failed: %v", err)
		}
		if cdnSawAuth.Load() {
			t.Fatal("SECURITY VIOLATION: private feed Bearer token leaked to cross-origin CDN")
		}
	}
}
