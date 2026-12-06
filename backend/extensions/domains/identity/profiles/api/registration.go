// Package api describes the profile operations used outside this extension.
package api

import "context"

// Names checks whether a username is available, optionally excluding the current profile.
type Names interface {
	NameAvailable(ctx context.Context, name, excludeUUID string) (bool, error)
}

// UsernameMatch is the unnamed struct alias exposed via profiles.username-lookup@1
// so sibling domains (accounts multi-identifier login, @mention resolvers) resolve
// usernames without cross-domain Go imports.
type UsernameMatch = struct {
	AccountID string
	UID       int64
	Username  string
}

type UsernameLookup interface {
	ResolveByUsername(ctx context.Context, username string) (UsernameMatch, bool, error)
	BatchByUsernames(ctx context.Context, usernames []string) (map[string]UsernameMatch, error)
}

type Registration interface {
	NormalizeUsername(string) string
	Seed(ctx context.Context, uuid string, uid int64, username string, nickname *string, created int64) error
}
