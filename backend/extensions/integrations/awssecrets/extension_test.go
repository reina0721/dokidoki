package awssecrets

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/secrets"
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
	for _, c := range []Config{{}, {Environment: "prod", Region: "", KeyID: "id", KeySecret: "secret"}, {Environment: "dev", Region: "us-east-1", KeyID: "", KeySecret: "secret"}, {Environment: "dev", Region: "us-east-1", KeyID: "id", KeySecret: ""}, {Environment: "stg", Region: "us-east-1", KeyID: "id", KeySecret: "secret"}} {
		p, err := Register(c, h)
		if err != nil || p.Configured() {
			t.Fatal("incomplete client consulted ambient configuration")
		}
	}
}
func TestResourceBindingAndExplicitEmptySecretName(t *testing.T) {
	for _, tc := range []struct {
		input    section
		physical string
		reject   bool
	}{
		{nil, "", false}, {section{"AWS_SECRET_NAME": " x "}, " x ", false}, {section{"AWS_STAGING_BACKEND_SECRET_ID": "new"}, "new", false},
		{section{"AWS_STAGING_BACKEND_SECRET_ID": "", "AWS_SECRET_NAME": ""}, "", false},
		{section{"AWS_STAGING_BACKEND_SECRET_ID": "", "AWS_SECRET_NAME": "old"}, "", true},
	} {
		cfg, err := Load(t.Context(), tc.input)
		if (err != nil) != tc.reject || cfg.StagingSecretID != tc.physical {
			t.Fatal("unexpected physical binding")
		}
	}
	client := &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
		t.Fatal("unbound logical resource reached AWS")
		return nil, nil
	})}
	cfg := Config{Environment: "dev", Region: "us-east-1", KeyID: "fixture", KeySecret: "private"}
	for _, tc := range []struct {
		id       string
		resource secrets.Resource
	}{{"", "console.staging-backend"}, {"bound", "other.resource"}} {
		cfg.StagingSecretID = tc.id
		c, err := Register(cfg, client)
		if err != nil {
			t.Fatal(err)
		}
		res, err := c.ReadResource(t.Context(), tc.resource)
		if err != nil || res.State != secrets.Unbound || res.Value != "" {
			t.Fatal("unknown resource was bound")
		}
	}
}
