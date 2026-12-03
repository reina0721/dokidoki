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
