package assets

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/internal/issue"
)

type ImageInputs struct {
	Adapter api.ImageAdapter
	Journal api.Journal
}
type Avatar interface {
	AvatarUpload(context.Context, int64) (string, string, error)
}

func BindAvatar(in ImageInputs) (avatar Avatar, err error) {
	return issue.Images{Adapter: in.Adapter, Journal: in.Journal}, nil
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
	svc := issue.Images{Adapter: in.Adapter, Journal: in.Journal}
	return Covers{Group: svc, Video: svc}, nil
}
