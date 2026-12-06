package transcode

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/mediaproc"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/transcode/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/transcode/internal/worker"
)

type WorkerInputs struct {
	Store     api.Store
	Objects   objectstore.Store
	Processor mediaproc.Processor
	Clock     clock.Source
	Handlers  jobs.HandlerSink
}

func RegisterWorker(in WorkerInputs) error {
	return in.Handlers.AddHandler(worker.Handler(in.Store, in.Objects, in.Processor, in.Clock))
}
