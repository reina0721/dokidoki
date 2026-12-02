// Package api describes the profile operations used outside this extension.
package api

import "context"

// Names checks whether a username is available, optionally excluding the current profile.
type Names interface {
	NameAvailable(ctx context.Context, name, excludeUUID string) (bool, error)
}

type Registration interface {
	NormalizeUsername(string) string
	Seed(ctx context.Context, uuid string, uid int64, username string, nickname *string, created int64) error
}
