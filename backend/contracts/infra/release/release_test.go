package release

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestSemVerParsingAndPrecedence(t *testing.T) {
	ordered := []string{
		"0.0.0-dev",
		"1.0.0-alpha",
		"1.0.0-alpha.1",
		"1.0.0-alpha.beta",
		"1.0.0-beta",
		"1.0.0-beta.2",
		"1.0.0-beta.11",
		"1.0.0-rc.1",
		"1.0.0",
		"v1.2.0",
		"1.2.1",
		"1.10.0",
		"2.0.0+20261214",
	}
	parsed := make([]SemVer, len(ordered))
	for i, raw := range ordered {
		v, err := ParseSemVer(raw)
		if err != nil {
			t.Fatalf("ParseSemVer(%q): %v", raw, err)
		}
		parsed[i] = v
	}
	for i := 0; i < len(parsed)-1; i++ {
		if CompareSemVer(parsed[i], parsed[i+1]) >= 0 {
			t.Fatalf("expected %s < %s", ordered[i], ordered[i+1])
		}
		if CompareSemVer(parsed[i+1], parsed[i]) <= 0 {
			t.Fatalf("expected %s > %s", ordered[i+1], ordered[i])
		}
	}

	a, _ := ParseSemVer("1.3.0+build.1")
	b, _ := ParseSemVer("1.3.0+build.2")
	if CompareSemVer(a, b) != 0 {
		t.Fatal("build metadata altered version precedence")
	}

	invalid := []string{"", "1.2", "01.2.3", "1.02.3", "1.2.03", "1.2.3-01", "1.2.3-", "1.2.3+", "1.2.3-a..b", "1.2.3-a_b"}
	for _, bad := range invalid {
		if _, err := ParseSemVer(bad); err == nil {
			t.Fatalf("expected invalid SemVer %q to be rejected", bad)
		}
	}
}

func TestInlineCanonicalAndDetachedSignatureVerification(t *testing.T) {
	oldPub, _, err := GenerateSigningKey()
	if err != nil {
		t.Fatal(err)
	}
	newPub, newPriv, err := GenerateSigningKey()
	if err != nil {
		t.Fatal(err)
	}
	_, untrustedPriv, err := GenerateSigningKey()
	if err != nil {
		t.Fatal(err)
	}

	spec := FormatPublicKey(oldPub.Key) + "," + base64.StdEncoding.EncodeToString(newPub.Key)
	trusted, err := ParseTrustedKeys(spec)
	if err != nil || len(trusted) != 2 {
		t.Fatalf("ParseTrustedKeys: %v (len=%d)", err, len(trusted))
	}

	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	hash := strings.Repeat("b", 64)
	idx := UpdateIndex{
		SchemaVersion: FeedSchemaVersion,
		Sequence:      5,
		GeneratedAt:   now,
		Channels: map[string]ChannelEntry{
			"stable": {
				LatestVersion: "1.5.0",
				Releases: []ReleaseEntry{
					{
						Version:     "1.5.0",
						PublishedAt: now,
						Resources: []ResourceSpec{
							{
								ID:        "server-linux-amd64",
								Component: "server",
								Kind:      "executable",
								Match:     ResourceSelector{Profile: "serverfull", OS: "linux", Arch: "amd64"},
								URL:       "pkgs/server.tar.zst",
								Size:      1024,
								Digest:    "sha256:" + hash,
								Format:    "tar.zst",
								Extract:   ExtractSpec{Mode: "single_file", Entry: "bin/dokidoki"},
							},
						},
					},
				},
			},
		},
	}

	if err := SignUpdateIndex([]ed25519.PrivateKey{untrustedPriv, newPriv}, &idx); err != nil {
		t.Fatalf("SignUpdateIndex: %v", err)
	}
	// Pretty-print with arbitrary indentation to prove canonical signature survives JSON reformatting.
	prettyRaw, err := json.MarshalIndent(idx, "", "    ")
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseAndValidateUpdateIndex(prettyRaw, "stable", now, 5, false)
	if err != nil {
		t.Fatalf("ParseAndValidateUpdateIndex: %v", err)
	}
	matchedID, err := VerifyUpdateIndex(trusted, parsed, prettyRaw, nil)
	if err != nil || matchedID != newPub.ID {
		t.Fatalf("expected inline signature match %s, got %q (%v)", newPub.ID, matchedID, err)
	}

	// Tampering any resource URL or digest must fail canonical verification.
	tampered := parsed
	tampered.Channels["stable"].Releases[0].Resources[0].URL = "https://evil.example/trojan.bin"
	if _, err := VerifyUpdateIndex(trusted, tampered, prettyRaw, nil); err == nil {
		t.Fatal("tampered inline update index accepted")
	}
}

func TestTwoStepRFC3986URIResolutionAcrossTopologies(t *testing.T) {
	cases := []struct {
		name      string
		docURL    string
		baseURL   string
		ref       string
		allowHTTP bool
		want      string
		wantErr   bool
	}{
		{
			name:   "root domain + relative path",
			docURL: "https://ota.dokidoki.io",
			ref:    "pkgs/1.5.0/linux-amd64.tar.zst",
			want:   "https://ota.dokidoki.io/pkgs/1.5.0/linux-amd64.tar.zst",
		},
		{
			name:   "root domain + cross-origin extensionless presigned URL",
			docURL: "https://ota.dokidoki.io",
			ref:    "https://r2.cloudflarestorage.example/blobs/a8f9c2?X-Amz-Signature=deadbeef&token=1",
			want:   "https://r2.cloudflarestorage.example/blobs/a8f9c2?X-Amz-Signature=deadbeef&token=1",
		},
		{
			name:    "deep dynamic gateway /xx/xx/xx + baseUrl + relative path",
			docURL:  "https://portal.corp.example/ops/ota/dokidoki?tenant=prod",
			baseURL: "/ops/ota/dokidoki/",
			ref:     "v1.5.0/server.bin",
			want:    "https://portal.corp.example/ops/ota/dokidoki/v1.5.0/server.bin",
		},
		{
			name:   "deep path + origin-root relative path",
			docURL: "https://portal.corp.example/ops/ota/dokidoki/feed.json",
			ref:    "/static-dl/console-1.5.0.tar.zst",
			want:   "https://portal.corp.example/static-dl/console-1.5.0.tar.zst",
		},
		{
			name:    "external CDN baseUrl + per-artifact custom URL override",
			docURL:  "https://meta.dokidoki.io/feed",
			baseURL: "https://cdn-primary.example/releases/",
			ref:     "https://github.com/org/repo/releases/download/v1.5.0/win.zip",
			want:    "https://github.com/org/repo/releases/download/v1.5.0/win.zip",
		},
		{
			name:    "reject file scheme",
			docURL:  "https://ota.dokidoki.io",
			ref:     "file:///etc/passwd",
			wantErr: true,
		},
		{
			name:    "reject http downgrade when allowInsecureHTTP is false",
			docURL:  "https://ota.dokidoki.io",
			ref:     "http://insecure-cdn.example/pkg.tar.zst",
			wantErr: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ResolveURI(tc.docURL, tc.baseURL, tc.ref, tc.allowHTTP)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %q", got)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("ResolveURI() = (%q, %v), want %q", got, err, tc.want)
			}
		})
	}
}

func TestFieldDrivenResourceMatchingSpecificityAndRollout(t *testing.T) {
	hash := strings.Repeat("c", 64)
	resources := []ResourceSpec{
		{
			ID:        "server-generic-linux",
			Component: "server",
			Kind:      "executable",
			Match:     ResourceSelector{Profile: "*", OS: "linux", Arch: "amd64"},
			URL:       "generic.tar.zst",
			Size:      100,
			Digest:    hash,
			Format:    "tar.zst",
			Extract:   ExtractSpec{Mode: "single_file", Entry: "dokidoki"},
		},
		{
			ID:        "server-full-linux",
			Component: "server",
			Kind:      "executable",
			Match:     ResourceSelector{Profile: "serverfull", OS: "linux", Arch: "amd64"},
			URL:       "serverfull.tar.zst",
			Size:      120,
			Digest:    hash,
			Format:    "tar.zst",
			Extract:   ExtractSpec{Mode: "single_file", Entry: "dokidoki"},
		},
		{
			ID:        "console-universal",
			Component: "console",
			Kind:      "bundle",
			Match:     ResourceSelector{OS: "*", Arch: "*"},
			URL:       "https://cdn.example/console.tar.zst",
			Size:      200,
			Digest:    hash,
			Format:    "tar.zst",
			Extract:   ExtractSpec{Mode: "directory", StripComponents: 1},
		},
	}

	// Higher specificity (profile=serverfull) beats wildcard profile=*.
	matched, ok, err := MatchResource(resources, RuntimeCoordinates{
		Component: "server",
		Profile:   "serverfull",
		OS:        "linux",
		Arch:      "amd64",
	})
	if err != nil || !ok || matched.ID != "server-full-linux" {
		t.Fatalf("expected server-full-linux, got %+v (ok=%v err=%v)", matched, ok, err)
	}

	// serverlite falls back cleanly to generic wildcard profile=*.
	liteMatch, ok, err := MatchResource(resources, RuntimeCoordinates{
		Component: "server",
		Profile:   "serverlite",
		OS:        "linux",
		Arch:      "amd64",
	})
	if err != nil || !ok || liteMatch.ID != "server-generic-linux" {
		t.Fatalf("expected server-generic-linux fallback, got %+v", liteMatch)
	}

	// Cross-platform bundle matches any OS/Arch.
	uiMatch, ok, err := MatchResource(resources, RuntimeCoordinates{
		Component: "console",
		OS:        "windows",
		Arch:      "arm64",
	})
	if err != nil || !ok || uiMatch.ID != "console-universal" {
		t.Fatalf("expected console-universal, got %+v", uiMatch)
	}

	// Transition policy: retracted release and blockedFromVersions must be rejected.
	retractedPol := ReleasePolicy{Retracted: &RetractionPolicy{Active: true, Reason: "regression", RedirectVersion: "1.5.1"}}
	if act, issue := EvaluateTransition("1.4.0", "", "1.5.0", retractedPol); act != ActionUpgrade || issue != CompatReleaseRetracted {
		t.Fatalf("expected CompatReleaseRetracted, got %v %v", act, issue)
	}
	blockedPol := ReleasePolicy{Constraints: TransitionConstraints{BlockedFromVersions: []string{"1.3.2"}}}
	if _, issue := EvaluateTransition("1.3.2", "", "1.5.0", blockedPol); issue != CompatBlockedSourceVersion {
		t.Fatalf("expected CompatBlockedSourceVersion, got %v", issue)
	}

	// Deterministic rollout percentage & manual bypass.
	roll0 := &RolloutPolicy{Percentage: 0, Seed: "v1.5.0", AllowManualBypass: true}
	if elig, _ := EvaluateRollout("node-1", "1.5.0", roll0, false); elig {
		t.Fatal("0% rollout should not be eligible automatically")
	}
	if elig, _ := EvaluateRollout("node-1", "1.5.0", roll0, true); !elig {
		t.Fatal("manual bypass should be eligible when AllowManualBypass=true")
	}
}
