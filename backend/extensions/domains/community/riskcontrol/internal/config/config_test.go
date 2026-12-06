package config

import (
	"context"
	"testing"
)

type stubReader struct {
	raw   []byte
	found bool
	err   error
}

func (s stubReader) GetRaw(_ context.Context, namespace string) ([]byte, int64, bool, error) {
	if namespace != Namespace {
		return nil, 0, false, nil
	}
	return s.raw, 1, s.found, s.err
}

func TestConfigLoadAndNormalize(t *testing.T) {
	def := Load(context.Background(), nil)
	if !def.Enabled || def.RegisterMaxPerWindow != DefaultRegisterMaxPerWindow ||
		def.LoginFailMaxPerWindow != DefaultLoginFailMaxPerWindow ||
		def.CommentBurstMaxPerWindow != DefaultCommentBurstMaxPerWindow ||
		def.RiskScoreThreshold != DefaultRiskScoreThreshold ||
		def.AntifraudWindowMinutes != DefaultAntifraudWindowMinutes ||
		def.ViewSpikeMultiplier != DefaultViewSpikeMultiplier ||
		def.AutoRollbackEnabled != DefaultAutoRollbackEnabled ||
		def.AutoRollbackConfidence != DefaultAutoRollbackConfidence {
		t.Fatalf("unexpected defaults: %+v", def)
	}

	override := stubReader{
		found: true,
		raw: []byte(`{
			"enabled": false,
			"registerMaxPerWindow": 3,
			"loginFailMaxPerWindow": 99999,
			"commentBurstMaxPerWindow": 0,
			"alwaysRequireActions": [" Register ", "login", "register", ""],
			"riskScoreThreshold": 0.55,
			"antifraudWindowMinutes": 30,
			"viewSpikeMultiplier": 4.5,
			"autoRollbackEnabled": true,
			"autoRollbackConfidence": 0.90
		}`),
	}
	got := Load(context.Background(), override)
	if got.Enabled {
		t.Fatal("expected enabled=false override to be preserved")
	}
	if got.RegisterMaxPerWindow != 3 {
		t.Fatalf("registerMaxPerWindow = %d, want 3", got.RegisterMaxPerWindow)
	}
	if got.LoginFailMaxPerWindow != MaxLoginFailPerWindowCap {
		t.Fatalf("loginFailMaxPerWindow = %d, want cap %d", got.LoginFailMaxPerWindow, MaxLoginFailPerWindowCap)
	}
	if got.CommentBurstMaxPerWindow != DefaultCommentBurstMaxPerWindow {
		t.Fatalf("commentBurstMaxPerWindow = %d, want default %d", got.CommentBurstMaxPerWindow, DefaultCommentBurstMaxPerWindow)
	}
	if len(got.AlwaysRequireActions) != 2 || got.AlwaysRequireActions[0] != "register" || got.AlwaysRequireActions[1] != "login" {
		t.Fatalf("alwaysRequireActions = %v, want [register login]", got.AlwaysRequireActions)
	}
	if got.RiskScoreThreshold != 0.55 || got.AntifraudWindowMinutes != 30 || got.ViewSpikeMultiplier != 4.5 || !got.AutoRollbackEnabled || got.AutoRollbackConfidence != 0.90 {
		t.Fatalf("unexpected overrides: %+v", got)
	}
}

func TestSchemaSpec(t *testing.T) {
	spec := SchemaSpec()
	if spec.Namespace != Namespace || spec.Owner != "domains.riskcontrol" {
		t.Fatalf("unexpected schema header: %+v", spec)
	}
	if len(spec.Fields) != 17 {
		t.Fatalf("field count = %d, want 17", len(spec.Fields))
	}
	seen := make(map[string]bool, len(spec.Fields))
	for _, f := range spec.Fields {
		if f.Key == "" || f.DescriptionKey == "" {
			t.Fatalf("incomplete field spec: %+v", f)
		}
		if seen[f.Key] {
			t.Fatalf("duplicate field key %q", f.Key)
		}
		seen[f.Key] = true
	}
}
