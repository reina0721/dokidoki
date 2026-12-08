package auditstore

import (
	"context"
	"errors"
	"maps"
	"path/filepath"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/manifestfile"
)

type section map[string]string

func (s section) Lookup(k string) (string, bool) { v, ok := s[k]; return v, ok }

type sink struct{ unit host.Unit }

func (s *sink) Add(u host.Unit) error { s.unit = u; return nil }

type schemaSink struct{ schemas []datastore.SchemaSpec }

func (s *schemaSink) AddSchema(spec datastore.SchemaSpec) error {
	s.schemas = append(s.schemas, spec)
	return nil
}

type dummyStore struct{ datastore.Store }

func TestZeroConfigDefaultsExplicitPolicyAndBinding(t *testing.T) {
	cfg, err := Load(t.Context(), section{})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Days != DefaultRetentionDays || cfg.Capacity != DefaultJournalCapacity || cfg.Journal != "" {
		t.Fatalf("unexpected zero-config defaults: %+v", cfg)
	}

	// Nil section also yields clean zero-config defaults.
	nilCfg, err := Load(t.Context(), nil)
	if err != nil || nilCfg != cfg {
		t.Fatalf("Load(nil) = (%+v, %v), want (%+v, nil)", nilCfg, err, cfg)
	}

	// Without a bound Store, audit storage stays disabled and allocates no lifecycle hooks.
	owner := new(sink)
	out, err := BindClock(Inputs{Units: owner, Settings: cfg})
	if err != nil || owner.unit.Init != nil || owner.unit.Start != nil || out.Sink == nil || out.Reader == nil || !errors.Is(out.Sink.Store(context.Background(), audit.Fact{}), audit.ErrDisabled) {
		t.Fatal("unbound storage activated resources")
	}
	if _, err := out.Reader.Query(context.Background(), audit.QueryFilter{}); !errors.Is(err, audit.ErrDisabled) {
		t.Fatalf("disabled reader query err = %v, want audit.ErrDisabled", err)
	}

	// With a Store, BindClock registers lifecycle hooks without I/O; RegisterSchema registers the auditstore schema.
	activeOwner := new(sink)
	schemas := new(schemaSink)
	if err := RegisterSchema(SchemaInputs{Schemas: schemas}); err != nil {
		t.Fatalf("RegisterSchema failed: %v", err)
	}
	out, err = BindClock(Inputs{Units: activeOwner, Settings: cfg, Store: dummyStore{}})
	if err != nil || activeOwner.unit.Init == nil || activeOwner.unit.Start == nil || out.Sink == nil || out.Reader == nil {
		t.Fatalf("active BindClock failed: unit=%+v out=%+v err=%v", activeOwner.unit, out, err)
	}
	if len(schemas.schemas) != 1 || schemas.schemas[0].ID != "auditstore" {
		t.Fatalf("unexpected registered schemas: %+v", schemas.schemas)
	}

	// Explicit valid overrides and field-level validation errors.
	base := section{
		"AUDIT_RETENTION_DAYS":   "30",
		"AUDIT_JOURNAL_PATH":     filepath.Join(t.TempDir(), "journal.db"),
		"AUDIT_JOURNAL_CAPACITY": "5000",
	}
	cfg, err = Load(t.Context(), base)
	if err != nil || cfg.Days != 30 || cfg.Capacity != 5000 || cfg.Journal != base["AUDIT_JOURNAL_PATH"] {
		t.Fatalf("explicit config = (%+v, %v)", cfg, err)
	}
	for _, tc := range []struct{ key, value string }{
		{"AUDIT_RETENTION_DAYS", "0"},
		{"AUDIT_RETENTION_DAYS", "9999999999999"},
		{"AUDIT_RETENTION_DAYS", "abc"},
		{"AUDIT_JOURNAL_PATH", "relative/journal"},
		{"AUDIT_JOURNAL_CAPACITY", "0"},
		{"AUDIT_JOURNAL_CAPACITY", "1000001"},
	} {
		input := maps.Clone(base)
		input[tc.key] = tc.value
		_, err := Load(t.Context(), input)
		var field *config.FieldError
		if !errors.As(err, &field) || field.Field != tc.key {
			t.Fatalf("failed to identify %s=%q (got %v)", tc.key, tc.value, err)
		}
	}
}

func TestManifestProvidesSinkAndReaderOverDatastore(t *testing.T) {
	var manifest spi.Manifest
	if err := manifestfile.Read("extension.json", &manifest); err != nil {
		t.Fatalf("read extension.json: %v", err)
	}
	datastoreManifest := spi.Manifest{
		Format: spi.NamedFormat,
		ID:     "system.datastore",
		SPI:    spi.Span{Major: 1},
		Units: []spi.Declaration{{
			ID:       "system.datastore.coordinator",
			Register: "Register",
			Provides: []spi.Capability{{Name: "datastore.store", Version: spi.Version{Major: 1}, From: "result.BindStore", Scoped: true}},
			Accepts: []spi.Contribution{{
				Slot:         "datastore.schemas",
				Major:        1,
				Factory:      "NewSchemas",
				Method:       "AddSchema",
				ScopedMethod: "AddScopedSchema",
				Identity:     "SchemaID",
				To:           "in.Schemas",
			}},
		}},
	}
	logManifest := spi.Manifest{
		Format: spi.NamedFormat,
		ID:     "system.logging",
		SPI:    spi.Span{Major: 1},
		Units: []spi.Declaration{{
			ID:       "system.logging.logger",
			Register: "BindLogger",
			Provides: []spi.Capability{{Name: "telemetry.logger", Version: spi.Version{Major: 1}, From: "logger"}},
		}},
	}
	consumerManifest := spi.Manifest{
		Format: spi.NamedFormat,
		ID:     "platform.auditquery",
		SPI:    spi.Span{Major: 1},
		Units: []spi.Declaration{{
			ID:       "platform.auditquery.service",
			Register: "Bind",
			Requires: []spi.Need{
				{Name: "audit.sink", Range: spi.Span{Major: 1}, To: "in.Sink"},
				{Name: "audit.reader", Range: spi.Span{Major: 1}, To: "in.Reader"},
			},
		}},
	}
	profile := spi.Profile{
		Format: spi.Format,
		ID:     "audit-datastore-check",
		Selected: []string{
			"system.datastore.coordinator",
			"system.logging.logger",
			"system.auditstore.sink",
			"platform.auditquery.service",
		},
	}
	plan, err := assemble.Resolve(profile, []spi.Manifest{datastoreManifest, logManifest, manifest, consumerManifest})
	if err != nil {
		t.Fatalf("assemble.Resolve: %v", err)
	}
	if got := plan.Providers["platform.auditquery.service"]["audit.reader@1"]; got != "system.auditstore.sink" {
		t.Fatalf("audit.reader@1 provider = %q, want system.auditstore.sink", got)
	}
	if got := plan.Providers["system.auditstore.sink"]["datastore.store@1"]; got != "system.datastore.coordinator" {
		t.Fatalf("datastore.store@1 provider = %q, want system.datastore.coordinator", got)
	}
}
