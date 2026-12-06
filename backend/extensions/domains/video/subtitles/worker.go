package subtitles

import (
	"io"

	"github.com/reina0721/dokidoki/backend/contracts/infra/asr"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/subtitles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/subtitles/internal/worker"
)

type ManifestReader = worker.ManifestReader

type WorkerInputs struct {
	Store     api.Store
	Objects   objectstore.Store
	ASR       asr.Transcriber
	Manifests ManifestReader
	Clock     clock.Source
	Random    io.Reader
	Handlers  jobs.HandlerSink
}

func RegisterWorker(in WorkerInputs) error {
	return in.Handlers.AddHandler(worker.Handler(in.Store, in.Objects, in.ASR, in.Manifests, in.Clock, in.Random))
}
