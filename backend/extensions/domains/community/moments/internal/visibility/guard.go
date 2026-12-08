// Package visibility implements the single authoritative visibility, blocking,
// and mention-privacy evaluator shared across all moments surfaces.
package visibility

import (
	"context"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moments/api"
)

// Following structurally matches relationships.following@1.0.0.
type Following interface {
	IsFollowing(ctx context.Context, follower, target string) (bool, error)
}

// Mutual structurally matches relationships.mutual@1.0.0.
type Mutual interface {
	IsMutual(ctx context.Context, a, b string) (bool, error)
	FollowedSince(ctx context.Context, follower, target string) (int64, bool, error)
}

// FeedGroups structurally matches feedgroups.membership@1.0.0.
type FeedGroups interface {
	IsMemberOfAny(ctx context.Context, ownerAccountID string, groupIDs []string, memberAccountID string) (bool, error)
}

// BlockRelations structurally matches blocking.relations@1.0.0.
type BlockRelations interface {
	BlockRelations(ctx context.Context, viewer, target string, targetUID int64) (bool, bool, bool, error)
}

// Checker enforces fine-grained moment visibility, blocking, entitlement gating,
// and mention privacy uniformly.
type Checker struct {
	Following    Following
	Mutual       Mutual
	FeedGroups   FeedGroups
	Blocking     BlockRelations
	Entitlements entitlement.Evaluator
}

// CanView evaluates whether viewerAccountID may view moment m.
// When allowAuthorNonPublished is true, the author may view their own pending/rejected moments.
// When denied, reason is one of: "archived", "unavailable", "blocked", "private",
// "followers_only", "mutual_only", "groups_only", "sponsors_only", "vip_only", "paid".
func (c Checker) CanView(ctx context.Context, viewerAccountID string, m api.Moment, allowAuthorNonPublished bool) (bool, string, error) {
	if m.Status == api.StatusArchived {
		return false, "archived", nil
	}
	isAuthor := viewerAccountID != "" && viewerAccountID == m.AuthorAccountID
	if m.Status != api.StatusPublished {
		if allowAuthorNonPublished && isAuthor {
			return true, "", nil
		}
		return false, "unavailable", nil
	}
	if isAuthor {
		return true, "", nil
	}
	if viewerAccountID != "" && c.Blocking != nil {
		blocked, byOther, _, err := c.Blocking.BlockRelations(ctx, viewerAccountID, m.AuthorAccountID, m.AuthorUID)
		if err != nil {
			return false, "", err
		}
		if blocked || byOther {
			return false, "blocked", nil
		}
	}
	switch m.Visibility {
	case "", api.VisibilityPublic:
		return true, "", nil
	case api.VisibilityPrivate:
		return false, "private", nil
	case api.VisibilityFollowersOnly:
		if viewerAccountID == "" || c.Following == nil {
			return false, "followers_only", nil
		}
		ok, err := c.Following.IsFollowing(ctx, viewerAccountID, m.AuthorAccountID)
		if err != nil {
			return false, "", err
		}
		if !ok {
			return false, "followers_only", nil
		}
		return true, "", nil
	case api.VisibilityMutualOnly:
		if viewerAccountID == "" {
			return false, "mutual_only", nil
		}
		if c.Mutual != nil {
			ok, err := c.Mutual.IsMutual(ctx, viewerAccountID, m.AuthorAccountID)
			if err != nil {
				return false, "", err
			}
			if !ok {
				return false, "mutual_only", nil
			}
			return true, "", nil
		}
		if c.Following != nil {
			ab, err := c.Following.IsFollowing(ctx, viewerAccountID, m.AuthorAccountID)
			if err != nil {
				return false, "", err
			}
			if !ab {
				return false, "mutual_only", nil
			}
			ba, err := c.Following.IsFollowing(ctx, m.AuthorAccountID, viewerAccountID)
			if err != nil {
				return false, "", err
			}
			if !ba {
				return false, "mutual_only", nil
			}
			return true, "", nil
		}
		return false, "mutual_only", nil
	case api.VisibilityGroupsOnly:
		if viewerAccountID == "" || len(m.AllowedGroupIDs) == 0 || c.FeedGroups == nil {
			return false, "groups_only", nil
		}
		ok, err := c.FeedGroups.IsMemberOfAny(ctx, m.AuthorAccountID, m.AllowedGroupIDs, viewerAccountID)
		if err != nil {
			return false, "", err
		}
		if !ok {
			return false, "groups_only", nil
		}
		return true, "", nil
	case api.VisibilitySponsorsOnly:
		return c.checkEntitlement(ctx, viewerAccountID, m, entitlement.GateSponsorsOnly, "sponsors_only")
	case api.VisibilityVIPOnly:
		return c.checkEntitlement(ctx, viewerAccountID, m, entitlement.GateVIPOnly, "vip_only")
	case api.VisibilityPaid:
		return c.checkEntitlement(ctx, viewerAccountID, m, entitlement.GatePaid, "paid")
	default:
		return false, "unavailable", nil
	}
}

func (c Checker) checkEntitlement(ctx context.Context, viewerAccountID string, m api.Moment, gate, denyReason string) (bool, string, error) {
	if m.IsTrialPreview {
		return true, "", nil
	}
	// Fail closed when viewer is anonymous or commerce.entitlements@1 is not wired.
	if viewerAccountID == "" || c.Entitlements == nil {
		return false, denyReason, nil
	}
	dec, err := c.Entitlements.CheckWorkAccess(ctx, entitlement.WorkAccessRequest{
		ViewerAccountID:  viewerAccountID,
		CreatorAccountID: m.AuthorAccountID,
		WorkKind:         "moment",
		WorkID:           m.MomentID,
		RequiredGate:     gate,
		RequiredTierID:   m.RequiredTierID,
		IsTrialPreview:   m.IsTrialPreview,
	})
	if err != nil {
		return false, "", err
	}
	if !dec.Allowed {
		return false, denyReason, nil
	}
	return true, "", nil
}

// CanMention evaluates whether actorAccountID may mention/tag targetAccountID
// according to blocking relations and target's allowMention privacy policy.
func (c Checker) CanMention(ctx context.Context, actorAccountID, targetAccountID string, targetUID int64, allowMention string) (bool, error) {
	if targetAccountID == "" {
		return true, nil
	}
	if actorAccountID != "" && actorAccountID == targetAccountID {
		return true, nil
	}
	if actorAccountID != "" && c.Blocking != nil {
		blocked, byOther, _, err := c.Blocking.BlockRelations(ctx, actorAccountID, targetAccountID, targetUID)
		if err != nil {
			return false, err
		}
		if blocked || byOther {
			return false, nil
		}
	}
	switch strings.ToLower(strings.TrimSpace(allowMention)) {
	case "", "everyone":
		return true, nil
	case "none":
		return false, nil
	case "followers":
		if actorAccountID == "" || c.Following == nil {
			return false, nil
		}
		return c.Following.IsFollowing(ctx, actorAccountID, targetAccountID)
	case "mutual":
		if actorAccountID == "" {
			return false, nil
		}
		if c.Mutual != nil {
			return c.Mutual.IsMutual(ctx, actorAccountID, targetAccountID)
		}
		if c.Following != nil {
			ab, err := c.Following.IsFollowing(ctx, actorAccountID, targetAccountID)
			if err != nil || !ab {
				return false, err
			}
			return c.Following.IsFollowing(ctx, targetAccountID, actorAccountID)
		}
		return false, nil
	default:
		return false, nil
	}
}

// IsBlockedBetween checks bidirectional block status between two distinct accounts.
func (c Checker) IsBlockedBetween(ctx context.Context, viewerAccountID, targetAccountID string, targetUID int64) (bool, error) {
	if viewerAccountID == "" || targetAccountID == "" || viewerAccountID == targetAccountID || c.Blocking == nil {
		return false, nil
	}
	blocked, byOther, _, err := c.Blocking.BlockRelations(ctx, viewerAccountID, targetAccountID, targetUID)
	if err != nil {
		return false, err
	}
	return blocked || byOther, nil
}
