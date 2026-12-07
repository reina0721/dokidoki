package assets

import (
	"context"
	"io"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/mediaproc"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/internal/issue"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type ImageInputs struct {
	Clock   clock.Source
	Random  io.Reader
	Adapter api.ImageAdapter
	Journal api.Journal
}
type Avatar interface {
	AvatarUpload(context.Context, int64) (string, string, error)
}

func BindAvatar(in ImageInputs) (avatar Avatar, err error) {
	return issue.Images{Adapter: in.Adapter, Journal: in.Journal, Clock: in.Clock, Random: in.Random}, nil
}

type Covers struct {
	Group interface {
		GroupCover(context.Context, string) (string, string, error)
	}
	Video interface {
		VideoCover(context.Context, int64) (string, string, error)
	}
}

func BindCovers(in ImageInputs) (out Covers, err error) {
	svc := issue.Images{Adapter: in.Adapter, Journal: in.Journal, Clock: in.Clock, Random: in.Random}
	return Covers{Group: svc, Video: svc}, nil
}

type Streams interface {
	ReserveFor(context.Context, int64, issue.Request) (string, error)
}
type StreamInputs struct {
	Adapter issue.StreamAdapter
	Journal api.Journal
	Clock   clock.Source
	Random  io.Reader
}

func BindStreams(in StreamInputs) (stream Streams, err error) {
	return issue.Streams{Adapter: in.Adapter, Journal: in.Journal, Clock: in.Clock, Random: in.Random}, nil
}

type PurposeInputs struct {
	Clock        clock.Source
	Random       io.Reader
	Objects      objectstore.Store
	ImageAdapter api.ImageAdapter
	Journal      api.Journal
}

func BindPurpose(in PurposeInputs) (purpose api.PurposeSigner, err error) {
	return issue.PurposeUploads{
		Clock:        in.Clock,
		Random:       in.Random,
		Objects:      in.Objects,
		ImageAdapter: in.ImageAdapter,
		Journal:      in.Journal,
	}, nil
}

type MultipartInputs struct {
	Database docconn.Connection
	Objects  objectstore.Store
	Enqueuer jobs.Enqueuer
	Clock    clock.Source
	Random   io.Reader
}

func BindMultipart(in MultipartInputs) (mp api.MultipartManager, err error) {
	return issue.MultipartService{
		Clock:    in.Clock,
		Random:   in.Random,
		Store:    store.New(in.Database),
		Objects:  in.Objects,
		Enqueuer: in.Enqueuer,
	}, nil
}

type ImageWorkerInputs struct {
	Database  docconn.Connection
	Objects   objectstore.Store
	Processor mediaproc.Processor
	Clock     clock.Source
	Handlers  jobs.HandlerSink
}

func RegisterImageWorker(in ImageWorkerInputs) error {
	return in.Handlers.AddHandler(issue.ImageProcessHandler(store.New(in.Database), in.Objects, in.Processor, in.Clock))
}
