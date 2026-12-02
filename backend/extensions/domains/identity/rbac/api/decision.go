package api

import (
	"context"
)

type Subject = struct {
	UUID string
	UID  *int64
}
type Permission interface {
	AllowedPath(context.Context, Subject, string) (bool, error)
}
