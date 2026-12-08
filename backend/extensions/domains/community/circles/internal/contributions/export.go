package contributions

import (
	"encoding/json"
	"maps"
	"slices"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/api"
)

// marshalExportBundle serializes ExportBundle as camelCase JSON without introducing
// wire json tags on non-HTTP structs.
func marshalExportBundle(bundle api.ExportBundle) ([]byte, error) {
	circles := make([]map[string]any, 0, len(bundle.Circles))
	for _, c := range bundle.Circles {
		item := map[string]any{
			"circleId":       c.CircleID,
			"slug":           c.Slug,
			"name":           c.Name,
			"description":    c.Description,
			"category":       c.Category,
			"joinMode":       c.JoinMode,
			"status":         c.Status,
			"ownerAccountId": c.OwnerAccountID,
			"ownerUid":       c.OwnerUID,
			"memberCount":    c.MemberCount,
			"postCount":      c.PostCount,
			"createdAt":      c.CreatedAt,
			"updatedAt":      c.UpdatedAt,
		}
		if c.Icon != "" {
			item["icon"] = c.Icon
		}
		if c.Banner != "" {
			item["banner"] = c.Banner
		}
		if c.Rules != "" {
			item["rules"] = c.Rules
		}
		circles = append(circles, item)
	}

	memberships := make([]map[string]any, 0, len(bundle.Memberships))
	for _, m := range bundle.Memberships {
		item := map[string]any{
			"circleId":      m.CircleID,
			"accountId":     m.AccountID,
			"uid":           m.UID,
			"role":          m.Role,
			"exp":           m.Exp,
			"rankLevel":     m.RankLevel,
			"rankTitle":     m.RankTitle,
			"streakDays":    m.StreakDays,
			"totalCheckins": m.TotalCheckins,
			"joinedAt":      m.JoinedAt,
			"updatedAt":     m.UpdatedAt,
		}
		if m.LastCheckinDay != "" {
			item["lastCheckinDay"] = m.LastCheckinDay
		}
		memberships = append(memberships, item)
	}

	posts := make([]map[string]any, 0, len(bundle.Posts))
	for _, p := range bundle.Posts {
		mediaKeys := slices.Clone(p.MediaKeys)
		if mediaKeys == nil {
			mediaKeys = []string{}
		}
		tagIDs := slices.Clone(p.TagIDs)
		if tagIDs == nil {
			tagIDs = []int64{}
		}
		tmplVals := maps.Clone(p.TemplateValues)
		if tmplVals == nil {
			tmplVals = map[string]string{}
		}
		item := map[string]any{
			"postId":          p.PostID,
			"circleId":        p.CircleID,
			"flairId":         p.FlairID,
			"authorAccountId": p.AuthorAccountID,
			"authorUid":       p.AuthorUID,
			"title":           p.Title,
			"body":            p.Body,
			"templateValues":  tmplVals,
			"mediaKeys":       mediaKeys,
			"tagIds":          tagIDs,
			"status":          p.Status,
			"pinned":          p.Pinned,
			"essence":         p.Essence,
			"locked":          p.Locked,
			"replyCount":      p.ReplyCount,
			"likeCount":       p.LikeCount,
			"lastRepliedAt":   p.LastRepliedAt,
			"createdAt":       p.CreatedAt,
			"updatedAt":       p.UpdatedAt,
		}
		if p.EssenceCategory != "" {
			item["essenceCategory"] = p.EssenceCategory
		}
		posts = append(posts, item)
	}

	requests := make([]map[string]any, 0, len(bundle.JoinRequests))
	for _, r := range bundle.JoinRequests {
		item := map[string]any{
			"requestId": r.RequestID,
			"circleId":  r.CircleID,
			"accountId": r.AccountID,
			"uid":       r.UID,
			"message":   r.Message,
			"status":    r.Status,
			"createdAt": r.CreatedAt,
		}
		if r.ReviewNote != "" {
			item["reviewNote"] = r.ReviewNote
		}
		if r.ReviewedAt > 0 {
			item["reviewedAt"] = r.ReviewedAt
		}
		requests = append(requests, item)
	}

	checkins := make([]map[string]any, 0, len(bundle.Checkins))
	for _, k := range bundle.Checkins {
		checkins = append(checkins, map[string]any{
			"circleId":   k.CircleID,
			"accountId":  k.AccountID,
			"uid":        k.UID,
			"dayKey":     k.DayKey,
			"expAwarded": k.ExpAwarded,
			"streakDays": k.StreakDays,
			"createdAt":  k.CreatedAt,
		})
	}

	return json.MarshalIndent(map[string]any{
		"circles":      circles,
		"memberships":  memberships,
		"posts":        posts,
		"joinRequests": requests,
		"checkins":     checkins,
	}, "", "  ")
}
