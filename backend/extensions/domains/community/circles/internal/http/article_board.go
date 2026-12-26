package httpapi

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/api"
)

type resolvedBoardPost struct {
	post       api.CirclePost
	articleNo  int64
	shortCode  string
	circleOnly bool
	fromBoard  bool
}

func fromBoardPost(bp domain.CircleBoardPost) resolvedBoardPost {
	var ip *api.IPRegion
	if bp.IPCountryCode != "" || bp.IPRegionName != "" {
		ip = &api.IPRegion{
			CountryCode: bp.IPCountryCode,
			RegionName:  bp.IPRegionName,
		}
	}
	return resolvedBoardPost{
		post: api.CirclePost{
			PostID:          bp.PostID,
			CircleID:        bp.CircleID,
			FlairID:         bp.FlairID,
			AuthorAccountID: bp.AuthorAccountID,
			AuthorUID:       bp.AuthorUID,
			Title:           bp.Title,
			Body:            bp.Body,
			TemplateValues:  maps.Clone(bp.TemplateValues),
			MediaKeys:       slices.Clone(bp.MediaKeys),
			TagIDs:          slices.Clone(bp.TagIDs),
			Status:          bp.Status,
			Pinned:          bp.Pinned,
			Essence:         bp.Essence,
			EssenceCategory: bp.EssenceCategory,
			Locked:          bp.Locked,
			Flagged:         bp.Flagged,
			ReplyCount:      bp.ReplyCount,
			LikeCount:       bp.LikeCount,
			ViewCount:       bp.ViewCount,
			HotScore:        bp.HotScore,
			IPRegion:        ip,
			LastRepliedAt:   bp.LastRepliedAt,
			CreatedAt:       bp.CreatedAt,
			UpdatedAt:       bp.UpdatedAt,
		},
		articleNo:  bp.ArticleNo,
		shortCode:  bp.ShortCode,
		circleOnly: bp.CircleOnly,
		fromBoard:  true,
	}
}

func toResolvedPostDTO(rp resolvedBoardPost, author *AuthorCardDTO) PostDTO {
	dto := toPostDTO(rp.post, author)
	dto.ArticleNo = rp.articleNo
	dto.ShortCode = rp.shortCode
	dto.CircleOnly = rp.circleOnly
	return dto
}

func mapBoardError(err error) (int, string) {
	if err == nil {
		return 0, ""
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "not found"):
		return 404, "circles.post_not_found"
	case strings.Contains(msg, "locked"):
		return 409, "circles.post_locked"
	case strings.Contains(msg, "ownership mismatch"):
		return 403, "circles.asset_ownership_mismatch"
	case strings.Contains(msg, "forbidden"):
		return 403, "circles.forbidden"
	default:
		return 503, "circles.service_unavailable"
	}
}

func mergeBoardAndLegacyPosts(boardRows []domain.CircleBoardPost, legacyRows []api.CirclePost, sortMode string, limit int) []resolvedBoardPost {
	seen := make(map[string]struct{}, len(boardRows)+len(legacyRows))
	merged := make([]resolvedBoardPost, 0, len(boardRows)+len(legacyRows))
	for _, bp := range boardRows {
		if bp.PostID == "" {
			continue
		}
		seen[bp.PostID] = struct{}{}
		merged = append(merged, fromBoardPost(bp))
	}
	for _, lp := range legacyRows {
		if lp.PostID == "" {
			continue
		}
		if _, dup := seen[lp.PostID]; dup {
			continue
		}
		seen[lp.PostID] = struct{}{}
		merged = append(merged, resolvedBoardPost{post: lp})
	}
	slices.SortFunc(merged, func(a, b resolvedBoardPost) int {
		if a.post.Pinned != b.post.Pinned {
			if a.post.Pinned {
				return -1
			}
			return 1
		}
		switch sortMode {
		case api.PostSortHot:
			if c := cmp.Compare(b.post.HotScore, a.post.HotScore); c != 0 {
				return c
			}
		case api.PostSortLatest:
			if c := cmp.Compare(b.post.CreatedAt, a.post.CreatedAt); c != 0 {
				return c
			}
		default:
			if c := cmp.Compare(b.post.LastRepliedAt, a.post.LastRepliedAt); c != 0 {
				return c
			}
		}
		return cmp.Compare(b.post.PostID, a.post.PostID)
	})
	if limit > 0 && len(merged) > limit {
		merged = merged[:limit]
	}
	return merged
}
