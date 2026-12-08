package config

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/api"
)

type stubReader struct {
	raw map[string][]byte
}

func (s stubReader) GetRaw(_ context.Context, ns string) ([]byte, int64, bool, error) {
	b, ok := s.raw[ns]
	return b, 1, ok, nil
}

func TestSchemaSpecAndDefaults(t *testing.T) {
	spec := SchemaSpec()
	if spec.Namespace != "qa" || spec.Owner != "domains.qa" {
		t.Fatalf("unexpected spec identity: %+v", spec)
	}
	if len(spec.Fields) != 11 {
		t.Fatalf("expected 11 runtimecfg fields, got %d", len(spec.Fields))
	}
	for _, f := range spec.Fields {
		if !strings.HasPrefix(f.DescriptionKey, "qa.cfg_") {
			t.Errorf("field %q missing qa.cfg_ description key: %q", f.Key, f.DescriptionKey)
		}
		if !f.HotReload {
			t.Errorf("field %q should support hot reload", f.Key)
		}
	}

	def := Load(t.Context(), nil)
	if !def.Enabled || !def.BountyEnabled || def.MinBountyCoins != 1 || def.MaxBountyCoins != 10000 ||
		def.DefaultBountyTTLHours != 168 || def.MaxBountyTTLHours != 720 ||
		def.TimeoutZeroEligiblePolicy != api.ZeroEligibleRefund ||
		def.MaxInvitationsPerQuestion != 10 || def.LowQualityDownvoteRatio != 0.65 ||
		def.LowQualityMinDownvotes != 5 || def.MaxTagsPerQuestion != 10 {
		t.Fatalf("unexpected defaults: %+v", def)
	}

	// Out-of-bounds overrides normalize cleanly.
	raw, _ := json.Marshal(map[string]any{
		"enabled":                   false,
		"bountyEnabled":             false,
		"minBountyCoins":            -5,
		"maxBountyCoins":            9999999,
		"defaultBountyTTLHours":     9999,
		"maxBountyTTLHours":         100,
		"timeoutZeroEligiblePolicy": "treasury",
		"maxInvitationsPerQuestion": 0,
		"lowQualityDownvoteRatio":   2.5,
		"lowQualityMinDownvotes":    0,
		"maxTagsPerQuestion":        500,
	})
	loaded := Load(t.Context(), stubReader{raw: map[string][]byte{"qa": raw}})
	if loaded.Enabled || loaded.BountyEnabled {
		t.Fatalf("expected bool overrides honored: %+v", loaded)
	}
	if loaded.MinBountyCoins != 1 || loaded.MaxBountyCoins != hardMaxBountyCoins {
		t.Fatalf("expected normalized bounty bounds: %+v", loaded)
	}
	if loaded.MaxBountyTTLHours != 100 || loaded.DefaultBountyTTLHours != 100 {
		t.Fatalf("expected default TTL clamped to max TTL: %+v", loaded)
	}
	if loaded.TimeoutZeroEligiblePolicy != api.ZeroEligibleTreasury {
		t.Fatalf("expected treasury policy: %+v", loaded)
	}
	if loaded.MaxInvitationsPerQuestion != 10 || loaded.LowQualityDownvoteRatio != 0.65 || loaded.LowQualityMinDownvotes != 5 || loaded.MaxTagsPerQuestion != hardMaxTagsPerQuestion {
		t.Fatalf("unexpected normalized thresholds: %+v", loaded)
	}
}
