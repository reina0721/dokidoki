package api

import (
	"context"
)

type Avatar interface {
	AvatarUpload(context.Context, int64) (string, string, error)
}

type VideoCover interface {
	VideoCover(context.Context, int64) (string, string, error)
}

type GroupCover interface {
	GroupCover(context.Context, string) (string, string, error)
}
