package secretreader

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/secrets"
)

func selected(cfg Config, h *http.Client) (secrets.Reader, error) {
	return Bind(Inputs{Settings: cfg, Client: h})
}
func readText(ctx context.Context, reader secrets.Reader, logical secrets.Resource) (string, bool, error) {
	v, err := reader.ReadResource(ctx, logical)
	return v.Value, v.State == secrets.Present, err
}

type section map[string]string

func (s section) Lookup(k string) (string, bool) { v, ok := s[k]; return v, ok }

func TestSiteEnvironmentIsOwnedByConsoleRoute(t *testing.T) {
	cfg, err := Load(t.Context(), section{"SERVER_ENV": "", "AWS_SECRET_REGION": "eu-west-1", "AWS_SECRET_ACCESS_KEY": "fixture", "AWS_SECRET_ACCESS_SECRET": "test-only"})
	if err != nil {
		t.Fatal(err)
	}
	client, err := selected(cfg, http.DefaultClient)
	if err != nil || !client.Configured() {
		t.Fatal("the adapter used site environment to decide its availability")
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
	cfg.Bindings = secrets.Bindings{"staging": "staging"}
	c, err := selected(cfg, h)
	if err != nil || !c.Configured() {
		t.Fatal("missing configured client")
	}
	v, ok, err := readText(context.Background(), c, "staging")
	if calls != 1 || err != nil || !ok || v != "{}" {
		t.Fatalf("SDK: %d/%t/%v", calls, ok, err)
	}
	for _, c := range []Config{{}, {Region: "", KeyID: "id", KeySecret: "secret"}, {Region: "us-east-1", KeyID: "", KeySecret: "secret"}, {Region: "us-east-1", KeyID: "id", KeySecret: ""}} {
		p, err := selected(c, h)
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
		if (err != nil) != tc.reject || cfg.Bindings["console.staging-backend"] != tc.physical {
			t.Fatal("unexpected physical binding")
		}
	}
	client := &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
		t.Fatal("unbound logical resource reached AWS")
		return nil, nil
	})}
	cfg := Config{Region: "us-east-1", KeyID: "fixture", KeySecret: "private"}
	for _, tc := range []struct {
		id       string
		resource secrets.Resource
	}{{"", "console.staging-backend"}, {"bound", "other.resource"}} {
		cfg.Bindings = secrets.Bindings{"console.staging-backend": tc.id}
		c, err := selected(cfg, client)
		if err != nil {
			t.Fatal(err)
		}
		res, err := c.ReadResource(t.Context(), tc.resource)
		if err != nil || res.State != secrets.Unbound || res.Value != "" {
			t.Fatal("unknown resource was bound")
		}
	}
}

func TestSelectedResourceMapControlsEveryPhysicalRequest(t *testing.T) {
	cfg, err := Load(t.Context(), section{"SECRET_RESOURCE_BINDINGS": `{"alpha":"id-one","beta":" id-two ","empty":""}`, "AWS_SECRET_REGION": "us-east-1", "AWS_SECRET_ACCESS_KEY": "test", "AWS_SECRET_ACCESS_SECRET": "fixture", "AWS_SECRET_NAME": " sid "})
	if err != nil {
		t.Fatal(err)
	}
	var seen []string
	c, err := selected(cfg, &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		var req struct{ SecretID string }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			return nil, err
		}
		seen = append(seen, req.SecretID)
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"SecretString":""}`)), Request: r}, nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	cfg.Bindings["alpha"] = "rebound"
	for _, k := range []secrets.Resource{"alpha", "beta", "console.staging-backend", "empty", "absent"} {
		text, e := c.ReadResource(t.Context(), k)
		if e != nil || text.State == secrets.Present != (k != "empty" && k != "absent") {
			t.Fatal(k, text.State, e)
		}
	}
	if !slices.Equal(seen, []string{"id-one", " id-two ", " sid "}) {
		t.Fatal("wrong physical requests")
	}
	for _, alias := range []string{"AWS_STAGING_BACKEND_SECRET_ID", "AWS_SECRET_NAME"} {
		_, e := Load(t.Context(), section{"SECRET_RESOURCE_BINDINGS": `{"console.staging-backend":"other"}`, alias: ""})
		if e == nil || e.Error() != "invalid configuration field SECRET_RESOURCE_BINDINGS" {
			t.Fatal(e)
		}
	}
}
