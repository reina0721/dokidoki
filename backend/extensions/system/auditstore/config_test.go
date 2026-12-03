package auditstore

import (
	"context"
	"errors"
	"maps"
	"path/filepath"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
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
	owner := new(sink)
	store, err := BindClock(Inputs{Units: owner, Settings: cfg})
	if err != nil || owner.unit.Init != nil || owner.unit.Start != nil || !errors.Is(store.Store(context.Background(), audit.Fact{}), audit.ErrDisabled) {
		t.Fatal("unconfigured storage activated resources")
	}
	base := section{"AUDIT_DATABASE": "audit_only", "AUDIT_READER_USER": "reviewer", "AUDIT_READER_ROLE": "facts_reader", "AUDIT_RETENTION_DAYS": "30", "AUDIT_JOURNAL_PATH": filepath.Join(t.TempDir(), "journal.db")}
	cfg, err = Load(t.Context(), base)
	if err != nil || cfg.Days != 30 || cfg.Capacity != 10000 {
		t.Fatal("explicit retention and default technical capacity")
	}
	for _, tc := range []struct{ key, value string }{{"AUDIT_DATABASE", "admin"}, {"AUDIT_READER_USER", ""}, {"AUDIT_READER_ROLE", "any role"}, {"AUDIT_RETENTION_DAYS", "0"}, {"AUDIT_RETENTION_DAYS", "9999999999999"}, {"AUDIT_JOURNAL_PATH", "relative/journal"}, {"AUDIT_JOURNAL_CAPACITY", "0"}} {
		input := maps.Clone(base)
		input[tc.key] = tc.value
		_, err := Load(t.Context(), input)
		var field *config.FieldError
		if !errors.As(err, &field) || field.Field != tc.key {
			t.Fatalf("failed to identify %s", tc.key)
		}
	}
}
