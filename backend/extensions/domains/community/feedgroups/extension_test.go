package feedgroups

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/maintenance"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

type schemaSink struct{ schema datastore.SchemaSpec }

func (s *schemaSink) AddSchema(spec datastore.SchemaSpec) error {
	s.schema = spec
	return nil
}

func TestZeroConfigAndSchemaInspection(t *testing.T) {
	cfg, err := LoadRepositorySettings(t.Context(), config.Values{})
	if err != nil || cfg.MaxMembers <= 0 {
		t.Fatalf("LoadRepositorySettings zero-config: cfg=%+v err=%v", cfg, err)
	}

	sink := &schemaSink{}
	if err := RegisterSetup(SetupInputs{Schemas: sink}); err != nil {
		t.Fatalf("RegisterSetup: %v", err)
	}
	ds := datastoretest.NewStore(t, "domains.feedgroups", sink.schema)
	findings, err := maintenance.Inspection(ds).Inspect(t.Context())
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	for _, f := range findings {
		if f.Class == "index.missing-definition" && f.Count > 0 {
			t.Fatalf("unexpected missing index finding: %+v", f)
		}
	}
}
