package identity

import (
	"context"
)

type Subject = struct {
	UUID string
	UID  *int64
}

type Accounts interface {
	ProfileAccount(context.Context, Subject, string) (string, int64, error)
}
type Bootstrap interface {
	RotateHints(context.Context, func() string) (int64, error)
}
type Blocking interface {
	BlockRelations(ctx context.Context, viewer, target string, uid int64) (blocked, byOther, hidden bool, err error)
}
type Following interface {
	IsFollowing(ctx context.Context, viewer, target string) (bool, error)
}
