package api

import (
	"context"
)

// Authors reads members of a group owned by the supplied principal.
type Authors interface {
	GroupAuthors(ctx context.Context, owner, group string) ([]string, error)
}

// MembershipChecker verifies whether a member account belongs to at least one
// of the specified feed groups owned by ownerAccountID.
type MembershipChecker interface {
	IsMemberOfAny(ctx context.Context, ownerAccountID string, groupIDs []string, memberAccountID string) (bool, error)
}
