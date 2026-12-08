package config

import (
	"context"
	"testing"
)

type stubReader struct {
	raw []byte
}

func (s stubReader) GetRaw(_ context.Context, ns string) ([]byte, int64, bool, error) {
	if ns != Namespace || len(s.raw) == 0 {
		return nil, 0, false, nil
	}
	return s.raw, 1, true, nil
}

func TestConfigLoadAndClamping(t *testing.T) {
	def := Load(t.Context(), nil)
	if !def.Enabled ||
		def.MaxPendingProposalsPerUser != 20 ||
		def.MaxAliasesPerEntry != 20 ||
		def.GlossaryBatchMaxSize != 50 ||
		def.GlossaryCacheTTLSeconds != 60 ||
		def.MaxBodyRunes != 100000 ||
		def.MaxTagsPerEntry != 15 {
		t.Fatalf("unexpected defaults: %+v", def)
	}

	loaded := Load(t.Context(), stubReader{raw: []byte(`{
		"enabled": false,
		"maxPendingProposalsPerUser": 500,
		"maxAliasesPerEntry": 10,
		"glossaryBatchMaxSize": 100,
		"glossaryCacheTTLSeconds": 120,
		"maxBodyRunes": 50,
		"maxTagsPerEntry": 99
	}`)})
	if loaded.Enabled {
		t.Fatalf("expected enabled=false")
	}
	if loaded.MaxPendingProposalsPerUser != MaxPendingProposalsPerUser {
		t.Fatalf("maxPendingProposalsPerUser = %d, want clamped %d", loaded.MaxPendingProposalsPerUser, MaxPendingProposalsPerUser)
	}
	if loaded.MaxAliasesPerEntry != 10 {
		t.Fatalf("maxAliasesPerEntry = %d, want 10", loaded.MaxAliasesPerEntry)
	}
	if loaded.GlossaryBatchMaxSize != 100 {
		t.Fatalf("glossaryBatchMaxSize = %d, want 100", loaded.GlossaryBatchMaxSize)
	}
	if loaded.GlossaryCacheTTLSeconds != 120 {
		t.Fatalf("glossaryCacheTTLSeconds = %d, want 120", loaded.GlossaryCacheTTLSeconds)
	}
	if loaded.MaxBodyRunes != DefaultMaxBodyRunes {
		t.Fatalf("maxBodyRunes = %d, want default fallback %d", loaded.MaxBodyRunes, DefaultMaxBodyRunes)
	}
	if loaded.MaxTagsPerEntry != MaxTagsPerEntry {
		t.Fatalf("maxTagsPerEntry = %d, want clamped %d", loaded.MaxTagsPerEntry, MaxTagsPerEntry)
	}

	spec := SchemaSpec()
	if spec.Namespace != "wiki" || spec.Owner != "domains.wiki" || len(spec.Fields) != 7 {
		t.Fatalf("unexpected schema spec: %+v", spec)
	}
}
