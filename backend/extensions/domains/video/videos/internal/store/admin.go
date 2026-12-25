package store

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/shortcode"
)

// ListAdmin returns a paginated multi-state directory of videos for console moderation,
// bypassing public visibility, viewer blocklists, and youth-mode compliance gates.
func (s *VideoStore) ListAdmin(ctx context.Context, q api.AdminListQuery) ([]api.Video, int64, error) {
	st, err := s.requireStore()
	if err != nil {
		return nil, 0, err
	}
	col := st.Collection("videos")
	var clauses []datastore.Filter

	switch strings.ToLower(strings.TrimSpace(q.Status)) {
	case "", "all":
	case api.StatusPublished:
		clauses = append(clauses, publishedStatusFilter())
	case api.StatusPending:
		clauses = append(clauses,
			datastore.Eq("pendingReview", true),
			datastore.Nin("status", []string{api.StatusRejected, api.StatusDraft}),
		)
	case api.StatusDraft:
		clauses = append(clauses, datastore.Eq("status", api.StatusDraft))
	case api.StatusRejected:
		clauses = append(clauses, datastore.Eq("status", api.StatusRejected))
	case api.StatusScheduled:
		clauses = append(clauses, datastore.Eq("status", api.StatusScheduled))
	default:
		return nil, 0, api.ErrInvalidInput
	}

	if v := strings.TrimSpace(q.Visibility); v != "" && v != "all" {
		norm := NormalizeVisibility(v)
		if norm == "" {
			return nil, 0, api.ErrInvalidInput
		}
		if norm == api.VisibilityPublic {
			clauses = append(clauses, publicVisibilityFilter())
		} else {
			clauses = append(clauses, datastore.Eq("visibility", norm))
		}
	}

	if f := strings.TrimSpace(q.Format); f != "" && f != "all" {
		norm := NormalizeFormat(f)
		if norm == "" {
			return nil, 0, api.ErrInvalidInput
		}
		if norm == api.FormatStandard {
			clauses = append(clauses, datastore.Or(
				datastore.Exists("format", false),
				datastore.Eq("format", ""),
				datastore.Eq("format", api.FormatStandard),
			))
		} else {
			clauses = append(clauses, datastore.Eq("format", norm))
		}
	}

	if p := strings.TrimSpace(q.Partition); p != "" {
		clauses = append(clauses, datastore.Or(
			datastore.Eq("partition", p),
			datastore.Eq("videoCategory", p),
		))
	}

	if ar := strings.TrimSpace(q.AgeRating); ar != "" && ar != "all_ratings" {
		norm := NormalizeAgeRating(ar)
		if norm == "" {
			return nil, 0, api.ErrInvalidInput
		}
		if norm == "all" {
			clauses = append(clauses, datastore.Or(
				datastore.Exists("ageRating", false),
				datastore.Eq("ageRating", ""),
				datastore.Eq("ageRating", "all"),
			))
		} else {
			clauses = append(clauses, datastore.Eq("ageRating", norm))
		}
	}

	if q.AuthorUID != nil && *q.AuthorUID > 0 {
		authorAccountID := s.ResolveAccountIDByUID(ctx, *q.AuthorUID)
		clauses = append(clauses, authorIdentityFilter(authorAccountID, q.AuthorUID))
	}

	if kw := strings.TrimSpace(q.Query); kw != "" {
		orParts := []datastore.Filter{
			datastore.Contains("title", kw, true),
			datastore.Contains("description", kw, true),
		}
		if strings.HasPrefix(kw, shortcode.Prefix) {
			if id, decErr := shortcode.Decode(kw); decErr == nil && id > 0 {
				orParts = append(orParts, datastore.Eq("videoId", id))
			}
		}
		if id, numErr := strconv.ParseInt(kw, 10, 64); numErr == nil && id > 0 {
			orParts = append(orParts, datastore.Eq("videoId", id), datastore.Eq("uploaderId", id))
		}
		if len(kw) == 36 && strings.Count(kw, "-") == 4 {
			orParts = append(orParts, datastore.Eq("videoUuid", strings.ToLower(kw)))
		}
		clauses = append(clauses, datastore.Or(orParts...))
	}

	var filter datastore.Filter
	if len(clauses) > 0 {
		filter = datastore.And(clauses...)
	}

	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Video{}, 0, nil
	}

	page := max(q.Page, 1)
	pageSize := q.PageSize
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	desc := q.SortOrder != "asc"
	sortField := "editDateTime"
	switch q.SortBy {
	case "uploadedAt":
		sortField = "uploadDate"
	case "watchedCount":
		sortField = "watchedCount"
	}

	var docs []videoDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{{Field: sortField, Desc: desc}, {Field: "videoUuid", Desc: desc}},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}

	out := make([]api.Video, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIVideo(d))
	}
	return out, total, nil
}

// AdminUpdate applies moderator governance edits (soft takedown, restore, partition,
// visibility, ageRating, youthPoolApproved, commentPolicy) with search index reconciliation.
func (s *VideoStore) AdminUpdate(ctx context.Context, in api.AdminUpdateInput) (api.Video, error) {
	st, err := s.requireStore()
	if err != nil {
		return api.Video{}, err
	}
	var updated videoDoc
	err = s.withTx(ctx, func(tx context.Context) error {
		col := st.Collection("videos")
		var cur videoDoc
		if err := col.FindOne(tx, datastore.Eq("videoUuid", in.VideoUUID), datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}

		mut := datastore.NewMutation().Set("editDateTime", in.Now)

		if in.Status != nil {
			nextStatus := strings.ToLower(strings.TrimSpace(*in.Status))
			switch nextStatus {
			case api.StatusPublished:
				vidID := cur.VideoID
				if vidID <= 0 {
					allocated, aErr := s.allocateVideoID(tx, st, nil)
					if aErr != nil {
						return aErr
					}
					vidID = allocated
					mut = mut.Set("videoId", vidID)
				}
				mut = mut.Set("status", api.StatusPublished).Set("pendingReview", false).Unset("rejectReason")
			case api.StatusRejected:
				mut = mut.Set("status", api.StatusRejected).Set("pendingReview", true)
				if in.RejectReason != nil {
					mut = mut.Set("rejectReason", strings.TrimSpace(*in.RejectReason))
				}
			case api.StatusPending:
				mut = mut.Set("status", api.StatusPending).Set("pendingReview", true).Unset("rejectReason")
			case api.StatusDraft:
				mut = mut.Set("status", api.StatusDraft).Set("pendingReview", false)
			default:
				return api.ErrInvalidInput
			}
		} else if in.RejectReason != nil {
			mut = mut.Set("rejectReason", strings.TrimSpace(*in.RejectReason))
		}

		if in.Partition != nil {
			mut = mut.Set("partition", strings.TrimSpace(*in.Partition))
		}
		if in.SubPartition != nil {
			mut = mut.Set("subPartition", strings.TrimSpace(*in.SubPartition))
		}
		if in.Category != nil {
			mut = mut.Set("videoCategory", strings.TrimSpace(*in.Category))
		}
		if in.Visibility != nil {
			v := NormalizeVisibility(*in.Visibility)
			if v == "" {
				return api.ErrInvalidInput
			}
			mut = mut.Set("visibility", v)
		}
		if in.AgeRating != nil {
			r := NormalizeAgeRating(*in.AgeRating)
			if r == "" {
				return api.ErrInvalidInput
			}
			mut = mut.Set("ageRating", r)
		}
		if in.YouthPoolApproved != nil {
			mut = mut.Set("youthPoolApproved", *in.YouthPoolApproved)
		}
		if in.CommentPolicy != nil {
			cp, ok := NormalizeCommentPolicy(in.CommentPolicy)
			if !ok {
				return api.ErrInvalidInput
			}
			mut = mut.Set("commentPolicy", commentPolicyDoc{Mode: cp.Mode, MinFollowDays: cp.MinFollowDays})
		}

		if err := col.FindOneAndUpdate(
			tx,
			datastore.Eq("videoUuid", in.VideoUUID),
			mut,
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updated,
		); err != nil {
			return err
		}

		if updated.VideoID > 0 && s.Intents != nil && s.Index != nil && s.Index.Enabled() {
			if err := s.Intents.Fence(tx, updated.VideoID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return api.Video{}, err
	}
	s.invalidateCache(updated.VideoUUID, updated.VideoID)
	s.syncSearchIndex(ctx, updated, in.Now)
	return toAPIVideo(updated), nil
}
