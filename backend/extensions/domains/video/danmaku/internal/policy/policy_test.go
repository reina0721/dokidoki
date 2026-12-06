package policy

import (
	"context"
	"testing"
)

type stubReader struct {
	raw []byte
}

func (r stubReader) GetRaw(_ context.Context, namespace string) ([]byte, int64, bool, error) {
	if namespace != Namespace || len(r.raw) == 0 {
		return nil, 0, false, nil
	}
	return r.raw, 3, true, nil
}

func TestLoadOverlaysCamelCaseFieldsWithoutJSONTags(t *testing.T) {
	raw := []byte(`{
		"highUpvoteThreshold": 25,
		"advancedScriptQuotaPerVideo": 40,
		"advancedScriptQuotaPerUser": 5,
		"protectedSubtitleQuotaPerVideo": 150,
		"standardPoolLimitPerPart": 2000,
		"advancedScriptAllowedRoles": ["scripter", "moderator"]
	}`)
	cfg := Load(t.Context(), stubReader{raw: raw})
	if cfg.HighUpvoteThreshold != 25 || cfg.AdvancedScriptQuotaPerVideo != 40 || cfg.AdvancedScriptQuotaPerUser != 5 || cfg.ProtectedSubtitleQuotaPerVideo != 150 || cfg.StandardPoolLimitPerPart != 2000 {
		t.Fatalf("unexpected overlaid config: %+v", cfg)
	}
	if !cfg.HasAllowedRole([]string{"SCRIPTER"}) || cfg.HasAllowedRole([]string{"guest"}) {
		t.Fatalf("unexpected role matching for %+v", cfg.AdvancedScriptAllowedRoles)
	}

	spec := SchemaSpec()
	if spec.Namespace != Namespace || len(spec.Fields) != 6 {
		t.Fatalf("unexpected schema spec: %+v", spec)
	}
}
