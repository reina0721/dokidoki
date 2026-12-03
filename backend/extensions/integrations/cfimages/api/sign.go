package api

import (
	"context"
	"time"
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

type Planned interface {
	PlanImage(context.Context, string, string) (string, time.Time, time.Time, error)
	SignImage(context.Context, string, time.Time) (string, error)
}
