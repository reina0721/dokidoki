package api

import "strings"

func NormalizeVisibility(v string) string {
	switch strings.TrimSpace(v) {
	case "", VisibilityPublic:
		return VisibilityPublic
	case VisibilityFollowersOnly:
		return VisibilityFollowersOnly
	case VisibilityUnlisted:
		return VisibilityUnlisted
	case VisibilityPassword:
		return VisibilityPassword
	case VisibilityPrivate:
		return VisibilityPrivate
	case VisibilitySponsorsOnly:
		return VisibilitySponsorsOnly
	case VisibilityVIPOnly:
		return VisibilityVIPOnly
	case VisibilityPaid:
		return VisibilityPaid
	default:
		return ""
	}
}

func NormalizeFormat(f string) string {
	switch strings.TrimSpace(f) {
	case "", FormatStandard:
		return FormatStandard
	case FormatShortVertical:
		return FormatShortVertical
	case FormatStory:
		return FormatStory
	default:
		return ""
	}
}

func NormalizeAgeRating(r string) string {
	switch strings.TrimSpace(r) {
	case "", "all":
		return "all"
	case "teen", "mature", "adult":
		return strings.TrimSpace(r)
	default:
		return ""
	}
}

func NormalizeCommentPolicy(p *CommentPolicy) (CommentPolicy, bool) {
	if p == nil {
		return CommentPolicy{Mode: CommentPolicyOpen}, true
	}
	mode := strings.TrimSpace(p.Mode)
	if mode == "" {
		mode = CommentPolicyOpen
	}
	switch mode {
	case CommentPolicyOpen, CommentPolicyFollowersOnly, CommentPolicyPreModeration, CommentPolicyClosed:
		return CommentPolicy{Mode: mode, MinFollowDays: 0}, true
	case CommentPolicyFollowersMinDays:
		if p.MinFollowDays < 1 || p.MinFollowDays > 3650 {
			return CommentPolicy{}, false
		}
		return CommentPolicy{Mode: mode, MinFollowDays: p.MinFollowDays}, true
	default:
		return CommentPolicy{}, false
	}
}
