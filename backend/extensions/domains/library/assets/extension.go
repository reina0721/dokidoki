package assets

import (
	"context"
	"io"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/internal/issue"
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
	ReserveFor(context.Context, int64, string, string) (string, error)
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
