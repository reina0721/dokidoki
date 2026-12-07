package jobs_test

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	jobsport "github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"github.com/reina0721/dokidoki/backend/extensions/internal/sqlconn"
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

type fakeDocSetupSink struct {
	setups []docconn.Preparation
}

func (s *fakeDocSetupSink) AddSetup(p docconn.Preparation) error {
	s.setups = append(s.setups, p)
	return nil
}

type fakeSQLSetupSink struct {
	setups []sqlconn.Preparation
}

func (s *fakeSQLSetupSink) AddSetup(p sqlconn.Preparation) error {
	s.setups = append(s.setups, p)
	return nil
}

type dummyDocConn struct{ docconn.Connection }
type dummySQLConn struct{ sqlconn.Connection }

func TestManifestResolvesDocumentAndPureSQLProfiles(t *testing.T) {
	var jobsManifest spi.Manifest
	if err := manifestfile.Read("extension.json", &jobsManifest); err != nil {
		t.Fatalf("read extension.json: %v", err)
	}
	if jobsManifest.Format != spi.NamedFormat || jobsManifest.ID != "system.jobs" || len(jobsManifest.Units) != 6 {
		t.Fatalf("unexpected manifest header: format=%d id=%q units=%d", jobsManifest.Format, jobsManifest.ID, len(jobsManifest.Units))
	}

	docManifest := spi.Manifest{
		Format: spi.NamedFormat,
		ID:     "system.docstore",
		SPI:    spi.Span{Major: 1},
		Units: []spi.Declaration{{
			ID:       "system.docstore.pool",
			Register: "RegisterPool",
			Provides: []spi.Capability{{Name: "docstore.connection", Version: spi.Version{Major: 1}, From: "conn", Scoped: true}},
			Accepts: []spi.Contribution{{
				Slot:              "docstore.setup",
				Major:             1,
				Factory:           "NewSetups",
				Method:            "AddSetup",
				ScopedMethod:      "AddScopedSetup",
				Identity:          "Identity",
				AfterContributors: false,
				To:                "in.Setups",
			}},
		}},
	}
	sqlManifest := spi.Manifest{
		Format: spi.NamedFormat,
		ID:     "system.sqlstore",
		SPI:    spi.Span{Major: 1},
		Units: []spi.Declaration{{
			ID:       "system.sqlstore.pool",
			Register: "RegisterPool",
			Provides: []spi.Capability{{Name: "sqlstore.connection", Version: spi.Version{Major: 1}, From: "conn", Scoped: true}},
			Accepts: []spi.Contribution{{
				Slot:              "sqlstore.setup",
				Major:             1,
				Factory:           "NewSetups",
				Method:            "AddSetup",
				ScopedMethod:      "AddScopedSetup",
				Identity:          "Identity",
				AfterContributors: false,
				To:                "in.Setups",
			}},
		}},
	}

	// Document-backed general profile
	generalProfile := spi.Profile{
		Format: spi.Format,
		ID:     "general-doc-check",
		Selected: []string{
			"system.docstore.pool",
			"system.jobs.setup",
			"system.jobs.enqueuer",
			"system.jobs.general-worker",
		},
	}
	if _, err := assemble.Resolve(generalProfile, []spi.Manifest{docManifest, jobsManifest}); err != nil {
		t.Fatalf("resolve general document profile: %v", err)
	}

	// Pure-SQL profile with ZERO docstore / MongoDB selected
	pureSQLProfile := spi.Profile{
		Format: spi.Format,
		ID:     "general-sql-check",
		Selected: []string{
			"system.sqlstore.pool",
			"system.jobs.sql-setup",
			"system.jobs.enqueuer",
			"system.jobs.general-worker",
		},
	}
	if _, err := assemble.Resolve(pureSQLProfile, []spi.Manifest{sqlManifest, jobsManifest}); err != nil {
		t.Fatalf("resolve pure-SQL profile: %v", err)
	}

	mediaProfile := spi.Profile{
		Format: spi.Format,
		ID:     "media-check",
		Selected: []string{
			"system.docstore.pool",
			"system.jobs.setup",
			"system.jobs.enqueuer",
			"system.jobs.media-worker",
		},
	}
	if _, err := assemble.Resolve(mediaProfile, []spi.Manifest{docManifest, jobsManifest}); err != nil {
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
			"system.docstore.pool",
			"system.sqlstore.pool",
			"system.jobs.setup",
			"system.jobs.sql-setup",
			"system.jobs.enqueuer",
			"system.jobs.general-worker",
			"system.jobs.heavy-worker",
			"platform.batch.worker",
		},
	}
	if _, err := assemble.Resolve(combinedProfile, []spi.Manifest{docManifest, sqlManifest, jobsManifest, heavyContrib}); err != nil {
		t.Fatalf("resolve combined multi-engine profile: %v", err)
	}
}

func TestBindingsRegisterCleanlyWithoutIO(t *testing.T) {
	docSink := &fakeDocSetupSink{}
	if err := jobs.RegisterSetup(jobs.SetupInputs{Setups: docSink}); err != nil {
		t.Fatalf("RegisterSetup: %v", err)
	}
	if len(docSink.setups) != 1 || docSink.setups[0].ID != "jobs" {
		t.Fatalf("unexpected doc setups: %+v", docSink.setups)
	}

	sqlSink := &fakeSQLSetupSink{}
	if err := jobs.RegisterSQLSetup(jobs.SQLSetupInputs{Setups: sqlSink}); err != nil {
		t.Fatalf("RegisterSQLSetup: %v", err)
	}
	if len(sqlSink.setups) != 1 || sqlSink.setups[0].ID != "jobs-sql" {
		t.Fatalf("unexpected sql setups: %+v", sqlSink.setups)
	}

	if _, err := jobs.BindEnqueuer(jobs.EnqueuerInputs{}); err == nil {
		t.Fatal("expected BindEnqueuer without any store connection to fail")
	}
	enqDoc, err := jobs.BindEnqueuer(jobs.EnqueuerInputs{DocConnection: dummyDocConn{}})
	if err != nil || enqDoc == nil {
		t.Fatalf("BindEnqueuer(doc): (%v, %v)", enqDoc, err)
	}
	enqSQL, err := jobs.BindEnqueuer(jobs.EnqueuerInputs{SQLConnection: dummySQLConn{}})
	if err != nil || enqSQL == nil {
		t.Fatalf("BindEnqueuer(sql): (%v, %v)", enqSQL, err)
	}
	var _ jobsport.Enqueuer = enqSQL

	genSettings, err := jobs.LoadGeneralSettings(t.Context(), config.Values{})
	if err != nil {
		t.Fatal(err)
	}
	genUnits := &fakeUnitSink{}
	if err := jobs.BindGeneralWorker(jobs.GeneralWorkerInputs{
		Units:         genUnits,
		Settings:      genSettings,
		SQLConnection: dummySQLConn{},
		Handlers:      jobs.NewHandlers(),
		Schedules:     jobs.NewSchedules(),
	}); err != nil {
		t.Fatalf("BindGeneralWorker: %v", err)
	}
	if len(genUnits.units) != 1 || genUnits.units[0].ID != "system.jobs.general-worker" {
		t.Fatalf("unexpected general units: %+v", genUnits.units)
	}

	mediaSettings, err := jobs.LoadMediaSettings(t.Context(), config.Values{})
	if err != nil {
		t.Fatal(err)
	}
	mediaUnits := &fakeUnitSink{}
	if err := jobs.BindMediaWorker(jobs.MediaWorkerInputs{
		Units:         mediaUnits,
		Settings:      mediaSettings,
		DocConnection: dummyDocConn{},
		Handlers:      jobs.NewHandlers(),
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
		Units:         heavyUnits,
		Settings:      heavySettings,
		SQLConnection: dummySQLConn{},
		Handlers:      jobs.NewHandlers(),
		Schedules:     jobs.NewSchedules(),
	}); err != nil {
		t.Fatalf("BindHeavyWorker: %v", err)
	}
	if len(heavyUnits.units) != 1 || heavyUnits.units[0].ID != "system.jobs.heavy-worker" {
		t.Fatalf("unexpected heavy units: %+v", heavyUnits.units)
	}
}
