package api

import "context"

// RelationshipPrivacy exposes the persisted visibility settings used by
// the owner of follow and follower lists.
type RelationshipPrivacy interface {
	RelationshipPrivacy(context.Context, string) ([]struct{ Key, Visibility string }, error)
}
