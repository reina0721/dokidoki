package runtimeconfig_test

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/runtimeconfig"
	"go.yaml.in/yaml/v3"
)

type schemaSink struct{ specs []runtimecfg.SchemaSpec }

func (s *schemaSink) AddSchema(spec runtimecfg.SchemaSpec) error {
	s.specs = append(s.specs, spec)
	return nil
}

type headerSink struct {
	providers []runtimeconfig.SecurityHeaderProvider
}

func (s *headerSink) AddSecurityHeaderProvider(p runtimeconfig.SecurityHeaderProvider) error {
	s.providers = append(s.providers, p)
	return nil
}

func TestManifestOpenAPIParityAndSecurityHeadersBinding(t *testing.T) {
	manifestBytes, err := os.ReadFile("extension.json")
	if err != nil {
		t.Fatalf("read extension.json: %v", err)
	}
	var m struct {
		Units []struct {
			ID       string `json:"id"`
			Requires []struct {
				Name     string `json:"name"`
				Range    string `json:"range"`
				Optional bool   `json:"optional"`
				Fallback string `json:"fallback"`
				To       string `json:"to"`
			} `json:"requires"`
			Contributes []struct {
				Slot string   `json:"slot"`
				IDs  []string `json:"ids"`
			} `json:"contributes"`
		} `json:"units"`
	}
	if err := json.Unmarshal(manifestBytes, &m); err != nil {
		t.Fatalf("parse extension.json: %v", err)
	}
	declared := map[string]bool{}
	hasManagerReq := false
	for _, u := range m.Units {
		if u.ID == "domains.runtimeconfig.http" {
			for _, req := range u.Requires {
				if req.Name == "storage.manager" && req.Range == "1.0" && req.Optional && req.Fallback == "empty" && req.To == "in.Manager" {
					hasManagerReq = true
				}
			}
		}
		for _, c := range u.Contributes {
			if c.Slot == "transport.http.routes" {
				for _, id := range c.IDs {
					declared[id] = true
				}
			}
		}
	}
	if !hasManagerReq {
		t.Fatalf("domains.runtimeconfig.http missing optional storage.manager@1.0 requirement to in.Manager")
	}
	raw, err := os.ReadFile("openapi.yaml")
	if err != nil {
		t.Fatalf("read openapi.yaml: %v", err)
	}
	var doc struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("parse openapi.yaml: %v", err)
	}
	documented := map[string]bool{}
	for p, methods := range doc.Paths {
		for method := range methods {
			documented[strings.ToUpper(method)+" "+p] = true
		}
	}
	for k := range declared {
		if !documented[k] {
			t.Errorf("declared route %q missing from openapi.yaml", k)
		}
	}
	for k := range documented {
		if !declared[k] {
			t.Errorf("openapi.yaml documents undeclared route %q", k)
		}
	}

	schemas := &schemaSink{}
	headers := &headerSink{}
	if err := runtimeconfig.RegisterSecurityHeaders(runtimeconfig.SecurityHeadersInputs{
		Schemas: schemas,
		Out:     headers,
	}); err != nil {
		t.Fatalf("RegisterSecurityHeaders: %v", err)
	}
	if len(schemas.specs) != 1 || schemas.specs[0].Namespace != "security.headers" {
		t.Fatalf("unexpected contributed schemas: %+v", schemas.specs)
	}
	if len(headers.providers) != 1 {
		t.Fatalf("expected 1 security header provider, got %d", len(headers.providers))
	}
	vals := headers.providers[0](context.Background())
	if vals.FrameOptions != "DENY" {
		t.Fatalf("default FrameOptions = %q, want DENY", vals.FrameOptions)
	}
}
