// Package visibility implements the single authoritative access, blocking,
// entitlement, youth-mode sensitivity, and original-image download policy evaluator
// shared across all domains.visualworks surfaces.
package visibility

import (
	"context"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/visualworks/api"
)

// Following structurally matches relationships.following@1.0.0.
type Following interface {
	IsFollowing(ctx context.Context, follower, target string) (bool, error)
}

// BlockRelations structurally matches blocking.relations@1.0.0.
type BlockRelations interface {
	BlockRelations(ctx context.Context, viewer, target string, targetUID int64) (bool, bool, bool, error)
}

// InteractionPrivacy structurally matches profiles.interaction-privacy@1.0.0.
type InteractionPrivacy = struct {
	TimelineRange                string
	AllowDirectMessage           string
	AllowMention                 string
	DefaultOriginalImageDownload string
	DefaultWatermarkEnabled      bool
	WatermarkText                string
	DisallowSearchIndexing       bool
	DisallowAICrawling           bool
}

// InteractionPrivacyReader structurally matches profiles.interaction-privacy@1.0.0.
type InteractionPrivacyReader interface {
	InteractionPrivacy(ctx context.Context, accountID string) (InteractionPrivacy, error)
}

// Checker enforces visibility, mutual blocking, commerce entitlements, and download policies.
type Checker struct {
	Following    Following
	Blocking     BlockRelations
	Entitlements entitlement.Evaluator
	Privacy      InteractionPrivacyReader
}

// DownloadDecision captures the outcome of evaluating original-image download permissions.
type DownloadDecision struct {
	Allowed         bool
	EffectivePolicy string
	Reason          string // "", "owner", "auth_required", "blocked", "access_denied", "youth_mode_restricted", "download_forbidden", "followers_only", "entitlement_required"
}

// IsBlockedBetween reports whether either party has blocked the other.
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

// CanView evaluates whether viewerAccountID may view work w.
// When allowAuthorNonPublished is true, the author may inspect their own pending/rejected work.
// Returned deny reasons: "archived", "unavailable", "blocked", "private", "followers_only",
// "sponsors_only", "vip_only", "paid".
func (c Checker) CanView(ctx context.Context, viewerAccountID string, w api.VisualWork, allowAuthorNonPublished bool) (bool, string, error) {
	if w.Status == api.StatusArchived {
		return false, "archived", nil
	}
	isAuthor := viewerAccountID != "" && viewerAccountID == w.AuthorAccountID
	if w.Status != api.StatusPublished {
		if allowAuthorNonPublished && isAuthor {
			return true, "", nil
		}
		return false, "unavailable", nil
	}
	if isAuthor {
		return true, "", nil
	}
	blocked, err := c.IsBlockedBetween(ctx, viewerAccountID, w.AuthorAccountID, w.AuthorUID)
	if err != nil {
		return false, "", err
	}
	if blocked {
		return false, "blocked", nil
	}
	switch w.Visibility {
	case "", api.VisibilityPublic:
		return true, "", nil
	case api.VisibilityPrivate:
		return false, "private", nil
	case api.VisibilityFollowersOnly:
		if viewerAccountID == "" || c.Following == nil {
			return false, "followers_only", nil
		}
		ok, err := c.Following.IsFollowing(ctx, viewerAccountID, w.AuthorAccountID)
		if err != nil {
			return false, "", err
		}
		if !ok {
			return false, "followers_only", nil
		}
		return true, "", nil
	case api.VisibilitySponsorsOnly:
		return c.checkEntitlement(ctx, viewerAccountID, w, entitlement.GateSponsorsOnly, "sponsors_only")
	case api.VisibilityVIPOnly:
		return c.checkEntitlement(ctx, viewerAccountID, w, entitlement.GateVIPOnly, "vip_only")
	case api.VisibilityPaid:
		return c.checkEntitlement(ctx, viewerAccountID, w, entitlement.GatePaid, "paid")
	default:
		return false, "unavailable", nil
	}
}

func (c Checker) checkEntitlement(ctx context.Context, viewerAccountID string, w api.VisualWork, gate, denyReason string) (bool, string, error) {
	// Fail closed if unauthenticated or entitlement evaluator is not wired.
	if viewerAccountID == "" || c.Entitlements == nil {
		return false, denyReason, nil
	}
	dec, err := c.Entitlements.CheckWorkAccess(ctx, entitlement.WorkAccessRequest{
		ViewerAccountID:  viewerAccountID,
		CreatorAccountID: w.AuthorAccountID,
		WorkKind:         "visual_work",
		WorkID:           w.WorkID,
		RequiredGate:     gate,
		RequiredTierID:   w.RequiredTierID,
	})
	if err != nil {
		return false, "", err
	}
	if !dec.Allowed {
		return false, denyReason, nil
	}
	return true, "", nil
}

// ResolveDownloadPolicy computes the effective original-image download policy for work w,
// falling back to the author's profiles.interaction-privacy@1 default when policy is "inherit_profile".
func (c Checker) ResolveDownloadPolicy(ctx context.Context, w api.VisualWork) (string, error) {
	policy := strings.TrimSpace(w.DownloadPolicy)
	if policy == "" || policy == api.DownloadPolicyInheritProfile {
		if c.Privacy == nil {
			return api.DownloadPolicyDeny, nil
		}
		priv, err := c.Privacy.InteractionPrivacy(ctx, w.AuthorAccountID)
		if err != nil {
			return "", err
		}
		switch strings.ToLower(strings.TrimSpace(priv.DefaultOriginalImageDownload)) {
		case api.DownloadPolicyAllow:
			return api.DownloadPolicyAllow, nil
		case api.DownloadPolicyFollowers:
			return api.DownloadPolicyFollowers, nil
		default:
			return api.DownloadPolicyDeny, nil
		}
	}
	if !api.ValidDownloadPolicy(policy) {
		return api.DownloadPolicyDeny, nil
	}
	return policy, nil
}

// CanDownloadOriginal evaluates the full original-image download permission gate:
// owner bypass, work visibility, mutual blocking, youth-mode sensitivity restriction,
// profile policy inheritance, follower check, and fail-closed sponsor/paid entitlement checks.
func (c Checker) CanDownloadOriginal(ctx context.Context, viewerAccountID string, w api.VisualWork, youthOnly bool) (DownloadDecision, error) {
	isOwner := viewerAccountID != "" && viewerAccountID == w.AuthorAccountID
	if isOwner {
		if w.Status == api.StatusArchived {
			return DownloadDecision{Allowed: false, Reason: "access_denied"}, nil
		}
		return DownloadDecision{Allowed: true, EffectivePolicy: api.DownloadPolicyAllow, Reason: "owner"}, nil
	}

	if w.Status != api.StatusPublished {
		return DownloadDecision{Allowed: false, Reason: "access_denied"}, nil
	}

	blocked, err := c.IsBlockedBetween(ctx, viewerAccountID, w.AuthorAccountID, w.AuthorUID)
	if err != nil {
		return DownloadDecision{}, err
	}
	if blocked {
		return DownloadDecision{Allowed: false, Reason: "blocked"}, nil
	}

	if youthOnly && w.SensitivityRating == api.SensitivitySensitiveMask {
		return DownloadDecision{Allowed: false, Reason: "youth_mode_restricted"}, nil
	}

	canView, viewDeny, err := c.CanView(ctx, viewerAccountID, w, false)
	if err != nil {
		return DownloadDecision{}, err
	}
	if !canView {
		if viewDeny == "blocked" {
			return DownloadDecision{Allowed: false, Reason: "blocked"}, nil
		}
		return DownloadDecision{Allowed: false, Reason: "access_denied"}, nil
	}

	effective, err := c.ResolveDownloadPolicy(ctx, w)
	if err != nil {
		return DownloadDecision{}, err
	}

	switch effective {
	case api.DownloadPolicyAllow:
		return DownloadDecision{Allowed: true, EffectivePolicy: effective}, nil
	case api.DownloadPolicyDeny:
		return DownloadDecision{Allowed: false, EffectivePolicy: effective, Reason: "download_forbidden"}, nil
	case api.DownloadPolicyFollowers:
		if viewerAccountID == "" {
			return DownloadDecision{Allowed: false, EffectivePolicy: effective, Reason: "auth_required"}, nil
		}
		if c.Following == nil {
			return DownloadDecision{Allowed: false, EffectivePolicy: effective, Reason: "followers_only"}, nil
		}
		ok, err := c.Following.IsFollowing(ctx, viewerAccountID, w.AuthorAccountID)
		if err != nil {
			return DownloadDecision{}, err
		}
		if !ok {
			return DownloadDecision{Allowed: false, EffectivePolicy: effective, Reason: "followers_only"}, nil
		}
		return DownloadDecision{Allowed: true, EffectivePolicy: effective}, nil
	case api.DownloadPolicySponsors:
		if viewerAccountID == "" {
			return DownloadDecision{Allowed: false, EffectivePolicy: effective, Reason: "auth_required"}, nil
		}
		if c.Entitlements == nil {
			// Fail closed when commerce.entitlements@1 is absent.
			return DownloadDecision{Allowed: false, EffectivePolicy: effective, Reason: "entitlement_required"}, nil
		}
		dec, err := c.Entitlements.CheckWorkAccess(ctx, entitlement.WorkAccessRequest{
			ViewerAccountID:  viewerAccountID,
			CreatorAccountID: w.AuthorAccountID,
			WorkKind:         "visual_work",
			WorkID:           w.WorkID,
			RequiredGate:     entitlement.GateSponsorsOnly,
			RequiredTierID:   w.RequiredTierID,
		})
		if err != nil {
			return DownloadDecision{}, err
		}
		if !dec.Allowed {
			return DownloadDecision{Allowed: false, EffectivePolicy: effective, Reason: "entitlement_required"}, nil
		}
		return DownloadDecision{Allowed: true, EffectivePolicy: effective}, nil
	case api.DownloadPolicyPaid:
		if viewerAccountID == "" {
			return DownloadDecision{Allowed: false, EffectivePolicy: effective, Reason: "auth_required"}, nil
		}
		if c.Entitlements == nil {
			// Fail closed when commerce.entitlements@1 is absent.
			return DownloadDecision{Allowed: false, EffectivePolicy: effective, Reason: "entitlement_required"}, nil
		}
		dec, err := c.Entitlements.CheckWorkAccess(ctx, entitlement.WorkAccessRequest{
			ViewerAccountID:  viewerAccountID,
			CreatorAccountID: w.AuthorAccountID,
			WorkKind:         "visual_work",
			WorkID:           w.WorkID,
			RequiredGate:     entitlement.GatePaid,
			RequiredTierID:   w.RequiredTierID,
		})
		if err != nil {
			return DownloadDecision{}, err
		}
		if !dec.Allowed {
			return DownloadDecision{Allowed: false, EffectivePolicy: effective, Reason: "entitlement_required"}, nil
		}
		return DownloadDecision{Allowed: true, EffectivePolicy: effective}, nil
	default:
		return DownloadDecision{Allowed: false, EffectivePolicy: api.DownloadPolicyDeny, Reason: "download_forbidden"}, nil
	}
}
