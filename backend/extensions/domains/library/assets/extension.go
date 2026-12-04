package assets

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"io"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/internal/issue"
)

type ImageInputs struct {
	Adapter media.ImageIssuer
	Clock   clock.Source
	Random  io.Reader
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
	ReserveSession(context.Context, int64, *int64, media.OpenSession) (media.Session, error)
}
type StreamInputs struct {
	Journal api.Journal
	Clock   clock.Source
	Random  io.Reader
}

func BindStreams(in StreamInputs) (stream Streams, err error) {
	return issue.Streams{Journal: in.Journal, Clock: in.Clock, Random: in.Random}, nil
}
