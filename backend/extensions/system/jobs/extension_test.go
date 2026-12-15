package jobs_test

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	jobsport "github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/extensions/system/jobs"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/manifestfile"
)

type fakeUnitSink struct {
	units []host.Unit
}

func (s *fakeUnitSink) Add(u host.Unit) error {
	s.units = append(s.units, u)
	return nil
}

type fakeSchemaSink struct {
	schemas []datastore.SchemaSpec
}

func (s *fakeSchemaSink) AddSchema(spec datastore.SchemaSpec) error {
	s.schemas = append(s.schemas, spec)
	return nil
}

type dummyStore struct{ datastore.Store }

func TestManifestResolvesWithDatastoreCoordinator(t *testing.T) {
	var jobsManifest spi.Manifest
	if err := manifestfile.Read("extension.json", &jobsManifest); err != nil {
		t.Fatalf("read extension.json: %v", err)
	}
	if jobsManifest.Format != spi.NamedFormat || jobsManifest.ID != "system.jobs" || len(jobsManifest.Units) != 6 {
		t.Fatalf("unexpected manifest header: format=%d id=%q units=%d", jobsManifest.Format, jobsManifest.ID, len(jobsManifest.Units))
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

	generalProfile := spi.Profile{
		Format: spi.Format,
		ID:     "general-check",
		Selected: []string{
			"system.datastore.coordinator",
			"system.jobs.schema",
			"system.jobs.enqueuer",
			"system.jobs.general-worker",
		},
	}
	if _, err := assemble.Resolve(generalProfile, []spi.Manifest{datastoreManifest, jobsManifest}); err != nil {
		t.Fatalf("resolve general profile: %v", err)
	}

	mediaProfile := spi.Profile{
		Format: spi.Format,
		ID:     "media-check",
		Selected: []string{
			"system.datastore.coordinator",
			"system.jobs.schema",
			"system.jobs.enqueuer",
			"system.jobs.media-worker",
		},
	}
	if _, err := assemble.Resolve(mediaProfile, []spi.Manifest{datastoreManifest, jobsManifest}); err != nil {
		t.Fatalf("resolve media profile: %v", err)
	}

	heavyContrib := spi.Manifest{
		Format: spi.NamedFormat,
		ID:     "platform.batch",
		SPI:    spi.Span{Major: 1},
		Units: []spi.Declaration{{
			ID:       "platform.batch.worker",
			Register: "BindBatch",
			Contributes: []spi.Contribution{
				{Slot: "jobs.heavy-handlers", Major: 1, IDs: []string{"batch.export"}, To: "in.Handlers"},
				{Slot: "jobs.heavy-schedules", Major: 1, IDs: []string{"batch.nightly"}, To: "in.Schedules"},
			},
		}},
	}

	combinedProfile := spi.Profile{
		Format: spi.Format,
		ID:     "combined-check",
		Selected: []string{
			"system.datastore.coordinator",
			"system.jobs.schema",
			"system.jobs.enqueuer",
			"system.jobs.general-worker",
			"system.jobs.attached-media-worker",
			"system.jobs.heavy-worker",
			"platform.batch.worker",
		},
	}
	if _, err := assemble.Resolve(combinedProfile, []spi.Manifest{datastoreManifest, jobsManifest, heavyContrib}); err != nil {
		t.Fatalf("resolve combined profile: %v", err)
	}
}

func TestBindingsRegisterCleanlyWithoutIO(t *testing.T) {
	if err := jobs.RegisterSchema(jobs.SchemaInputs{}); err == nil {
		t.Fatal("expected RegisterSchema without receiver to fail")
	}
	schemaSink := &fakeSchemaSink{}
	if err := jobs.RegisterSchema(jobs.SchemaInputs{Schemas: schemaSink}); err != nil {
		t.Fatalf("RegisterSchema: %v", err)
	}
	if len(schemaSink.schemas) != 1 || schemaSink.schemas[0].ID != "jobs" {
		t.Fatalf("unexpected schemas: %+v", schemaSink.schemas)
	}

	if _, err := jobs.BindEnqueuer(jobs.EnqueuerInputs{}); err == nil {
		t.Fatal("expected BindEnqueuer without datastore.store to fail")
	}
	enq, err := jobs.BindEnqueuer(jobs.EnqueuerInputs{Store: dummyStore{}})
	if err != nil || enq == nil {
		t.Fatalf("BindEnqueuer: (%v, %v)", enq, err)
	}
	var _ jobsport.Enqueuer = enq

	genSettings, err := jobs.LoadGeneralSettings(t.Context(), config.Values{})
	if err != nil {
		t.Fatal(err)
	}
	genUnits := &fakeUnitSink{}
	sharedHandlers, err := jobs.BindGeneralWorker(jobs.GeneralWorkerInputs{
		Units:     genUnits,
		Settings:  genSettings,
		Store:     dummyStore{},
		Handlers:  jobs.NewHandlers(),
		Schedules: jobs.NewSchedules(),
	})
	if err != nil {
		t.Fatalf("BindGeneralWorker: %v", err)
	}
	if len(genUnits.units) != 1 || genUnits.units[0].ID != "system.jobs.general-worker" {
		t.Fatalf("unexpected general units: %+v", genUnits.units)
	}

	mediaSettings, err := jobs.LoadMediaSettings(t.Context(), config.Values{})
	if err != nil {
		t.Fatal(err)
	}
	attachedMediaUnits := &fakeUnitSink{}
	if err := jobs.BindAttachedMediaWorker(jobs.MediaWorkerInputs{
		Units:    attachedMediaUnits,
		Settings: mediaSettings,
		Store:    dummyStore{},
		Handlers: sharedHandlers,
	}); err != nil {
		t.Fatalf("BindAttachedMediaWorker: %v", err)
	}
	if len(attachedMediaUnits.units) != 1 || attachedMediaUnits.units[0].ID != "system.jobs.attached-media-worker" {
		t.Fatalf("unexpected attached media units: %+v", attachedMediaUnits.units)
	}

	mediaUnits := &fakeUnitSink{}
	if err := jobs.BindMediaWorker(jobs.MediaWorkerInputs{
		Units:    mediaUnits,
		Settings: mediaSettings,
		Store:    dummyStore{},
		Handlers: jobs.NewHandlers(),
	}); err != nil {
		t.Fatalf("BindMediaWorker: %v", err)
	}
	if len(mediaUnits.units) != 1 || mediaUnits.units[0].ID != "system.jobs.media-worker" {
		t.Fatalf("unexpected media units: %+v", mediaUnits.units)
	}

	heavySettings, err := jobs.LoadHeavySettings(t.Context(), config.Values{})
	if err != nil {
		t.Fatal(err)
	}
	heavyUnits := &fakeUnitSink{}
	if err := jobs.BindHeavyWorker(jobs.HeavyWorkerInputs{
		Units:     heavyUnits,
		Settings:  heavySettings,
		Store:     dummyStore{},
		Handlers:  jobs.NewHandlers(),
		Schedules: jobs.NewSchedules(),
	}); err != nil {
		t.Fatalf("BindHeavyWorker: %v", err)
	}
	if len(heavyUnits.units) != 1 || heavyUnits.units[0].ID != "system.jobs.heavy-worker" {
		t.Fatalf("unexpected heavy units: %+v", heavyUnits.units)
	}
}
