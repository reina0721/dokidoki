package awssecrets

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

var _ func(Config, *http.Client) (Client, error) = Register

type section map[string]string

func (s section) Lookup(k string) (string, bool) { v, ok := s[k]; return v, ok }

func TestExplicitEmptyEnvironmentDisablesSecretClient(t *testing.T) {
	cfg, err := Load(t.Context(), section{"SERVER_ENV": "", "AWS_SECRET_REGION": "eu-west-1", "AWS_SECRET_ACCESS_KEY": "fixture", "AWS_SECRET_ACCESS_SECRET": "test-only"})
	if err != nil {
		t.Fatal(err)
	}
	client, err := Register(cfg, http.DefaultClient)
	if err != nil || cfg.Environment != "" || client.Configured() {
		t.Fatal("explicitly empty environment enabled the secrets client")
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestConfiguredClientUsesSelectedTransport(t *testing.T) {
	calls := 0
	h := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Header.Get("X-Amz-Target") != "secretsmanager.GetSecretValue" || !strings.Contains(r.Header.Get("Authorization"), "Credential=fixture/") {
			t.Fatal("unsigned or unrelated SDK operation")
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"SecretString":"{}"}`)), Request: r}, nil
	})}
	cfg, err := Load(t.Context(), section{"AWS_SECRET_REGION": "us-east-1", "AWS_SECRET_ACCESS_KEY": "fixture", "AWS_SECRET_ACCESS_SECRET": "test-only"})
	if err != nil {
		t.Fatal(err)
	}
	c, err := Register(cfg, h)
	if err != nil || !c.Configured() {
		t.Fatal("missing configured client")
	}
	v, ok, err := c.GetString(context.Background(), "staging")
	if calls != 1 || err != nil || !ok || v != "{}" {
		t.Fatalf("SDK: %d/%t/%v", calls, ok, err)
	}
	for _, c := range []Config{{}, {"prod", "", "id", "secret"}, {"dev", "us-east-1", "", "secret"}, {"dev", "us-east-1", "id", ""}, {"stg", "us-east-1", "id", "secret"}} {
		p, err := Register(c, h)
		if err != nil || p.Configured() {
			t.Fatal("incomplete client consulted ambient configuration")
		}
	}
}
