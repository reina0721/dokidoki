package auditstore

import (
	"context"
	"errors"
	"maps"
	"path/filepath"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/extensions/system/auditstore/internal/ledger"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type section map[string]string

func (s section) Lookup(k string) (string, bool) { v, ok := s[k]; return v, ok }

type sink struct{ unit host.Unit }

func (s *sink) Add(u host.Unit) error { s.unit = u; return nil }
func TestDisabledAndExplicitPolicy(t *testing.T) {
	cfg, err := Load(t.Context(), section{})
	if err != nil {
		t.Fatal(err)
	}
	store := ledger.New(cfg, nil, nil, nil)
	if store.Enabled() || !errors.Is(store.Store(context.Background(), audit.Fact{}), audit.ErrDisabled) {
		t.Fatal("unconfigured storage activated resources")
	}
	base := section{"AUDIT_DATABASE": "audit_only", "AUDIT_READER_USER": "reviewer", "AUDIT_READER_ROLE": "facts_reader", "AUDIT_RETENTION_DAYS": "30", "AUDIT_JOURNAL_PATH": filepath.Join(t.TempDir(), "journal.db")}
	cfg, err = Load(t.Context(), base)
	if err != nil || cfg.Capacity != 10000 {
		t.Fatal("explicit retention and default technical capacity")
	}
	for _, tc := range []struct{ key, value string }{{"AUDIT_JOURNAL_PATH", "relative/journal"}, {"AUDIT_JOURNAL_CAPACITY", "0"}} {
		input := maps.Clone(base)
		input[tc.key] = tc.value
		_, err := Load(t.Context(), input)
		var field *config.FieldError
		if !errors.As(err, &field) || field.Field != tc.key {
			t.Fatalf("failed to identify %s", tc.key)
		}
	}
}
