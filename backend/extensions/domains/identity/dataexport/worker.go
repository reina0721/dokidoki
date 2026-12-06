package dataexport

import (
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/dataexport/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/dataexport/internal/worker"
)

// Sources collects passive dataexport.sources@1 contributions before RegisterWorker seals them.
type Sources struct {
	seen    map[string]bool
	sources []content.ExportSource
}

func NewSources() *Sources {
	return &Sources{seen: map[string]bool{}}
}

func (*Sources) SourceID(src content.ExportSource) string { return src.ID }

func (s *Sources) AddExportSource(src content.ExportSource) error {
	if src.ID == "" || src.Export == nil {
		return errors.New("invalid dataexport source")
	}
	if s.seen[src.ID] {
		return errors.New("duplicate dataexport source: " + src.ID)
	}
	s.seen[src.ID] = true
	s.sources = append(s.sources, src)
	return nil
}

type WorkerInputs struct {
	Sources   *Sources
	Store     api.Store
	Objects   objectstore.Store
	Clock     clock.Source
	Handlers  jobs.HandlerSink
	Schedules jobs.ScheduleSink
}

func RegisterWorker(in WorkerInputs) error {
	var sources []content.ExportSource
	if in.Sources != nil {
		sources = in.Sources.sources
	}
	if err := in.Handlers.AddHandler(worker.PackageHandler(in.Store, in.Objects, sources, in.Clock)); err != nil {
		return err
	}
	if err := in.Handlers.AddHandler(worker.ExpireCleanupHandler(in.Store, in.Objects, in.Clock)); err != nil {
		return err
	}
	return in.Schedules.AddSchedule(worker.ExpireSweepSchedule())
}
