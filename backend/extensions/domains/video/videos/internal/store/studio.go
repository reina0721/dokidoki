package store

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/identifier"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/shortcode"
)

func buildReplacementParts(existing []videoPartDoc, incoming []api.StudioPartSource) ([]videoPartDoc, float64, error) {
	if len(incoming) == 0 {
		return nil, 0, api.ErrInvalidInput
	}
	existingByID := make(map[int]videoPartDoc, len(existing))
	for _, p := range existing {
		existingByID[p.PartID] = p
	}
	out := make([]videoPartDoc, 0, len(incoming))
	seenIDs := make(map[int]struct{}, len(incoming))
	var totalDuration float64
	for i, src := range incoming {
		link := strings.TrimSpace(src.Link)
		if link == "" || math.IsNaN(src.Duration) || math.IsInf(src.Duration, 0) || src.Duration < 0 {
			return nil, 0, api.ErrInvalidInput
		}
		pid := src.PartID
		if pid <= 0 {
			pid = i + 1
		}
		if _, dup := seenIDs[pid]; dup {
			return nil, 0, api.ErrInvalidInput
		}
		seenIDs[pid] = struct{}{}
		title := strings.TrimSpace(src.Title)
		var chapters []chapterDoc
		var segments *partSegmentsDoc
		if prev, ok := existingByID[pid]; ok {
			if title == "" {
				title = prev.Title
			}
			// Preserve existing chapters and OP/ED segments when they remain within the replacement duration.
			if len(prev.Chapters) > 0 {
				kept := make([]chapterDoc, 0, len(prev.Chapters))
				for _, ch := range prev.Chapters {
					if src.Duration <= 0 || ch.EndSeconds <= src.Duration {
						kept = append(kept, ch)
					}
				}
				chapters = kept
			}
			if prev.Segments != nil {
				validSeg := true
				if src.Duration > 0 {
					if prev.Segments.IntroEndSeconds != nil && *prev.Segments.IntroEndSeconds > src.Duration {
						validSeg = false
					}
					if prev.Segments.OutroEndSeconds != nil && *prev.Segments.OutroEndSeconds > src.Duration {
						validSeg = false
					}
				}
				if validSeg {
					segments = prev.Segments
				}
			}
		}
		out = append(out, videoPartDoc{
			PartID:   pid,
			Title:    title,
			Link:     link,
			Duration: src.Duration,
			Chapters: chapters,
			Segments: segments,
		})
		totalDuration += src.Duration
	}
	return out, totalDuration, nil
}

func mergeVideoTagIDs(current, addTags, removeTags []int64) []int64 {
	removed := make(map[int64]struct{}, len(removeTags))
	for _, id := range removeTags {
		if id > 0 {
			removed[id] = struct{}{}
		}
	}
	seen := make(map[int64]struct{}, len(current)+len(addTags))
	out := make([]int64, 0, len(current)+len(addTags))
	for _, id := range current {
		if id <= 0 {
			continue
		}
		if _, drop := removed[id]; drop {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	for _, id := range addTags {
		if id <= 0 {
			continue
		}
		if _, drop := removed[id]; drop {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func validateStudioBatchPatch(patch api.StudioBatchPatch) (normVisibility *string, err error) {
	hasOp := len(patch.AddTags) > 0 || len(patch.RemoveTags) > 0 ||
		patch.Partition != nil || patch.SubPartition != nil || patch.Visibility != nil
	if !hasOp {
		return nil, api.ErrInvalidInput
	}
	if patch.Visibility != nil {
		v := NormalizeVisibility(*patch.Visibility)
		// Batch edits cannot set password visibility without an explicit per-video password.
		if v == "" || v == api.VisibilityPassword {
			return nil, api.ErrInvalidInput
		}
		normVisibility = &v
	}
	return normVisibility, nil
}

// ReplaceStreamSource atomically swaps video part stream links and durations while preserving
// videoId, ShortCode, watchedCount, comments, and danmaku, and invalidating the L1 video cache.
func (s *VideoStore) ReplaceStreamSource(ctx context.Context, videoUUID string, parts []api.StudioPartSource, now int64) (int64, error) {
	filter, _, ok := parseVideoRefFilter(videoUUID)
	if !ok {
		trimmed := strings.ToLower(strings.TrimSpace(videoUUID))
		if trimmed == "" {
			return 0, api.ErrInvalidInput
		}
		filter = datastore.Eq("videoUuid", trimmed)
	}
	if len(parts) == 0 {
		return 0, api.ErrInvalidInput
	}
	st, err := s.requireStore()
	if err != nil {
		return 0, err
	}
	if now <= 0 {
		now = s.nowMillis()
	}
	var updated videoDoc
	err = s.withTx(ctx, func(tx context.Context) error {
		col := st.Collection("videos")
		var cur videoDoc
		if err := col.FindOne(tx, filter, datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		newParts, totalDur, buildErr := buildReplacementParts(cur.Parts, parts)
		if buildErr != nil {
			return buildErr
		}
		mut := datastore.NewMutation().
			Set("videoPart", newParts).
			Set("editDateTime", now)
		if totalDur > 0 {
			mut = mut.Set("duration", totalDur)
		}
		if err := col.FindOneAndUpdate(
			tx,
			datastore.Eq("videoUuid", cur.VideoUUID),
			mut,
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updated,
		); err != nil {
			return err
		}
		if s.References != nil {
			entity := "video/" + cur.VideoUUID
			owner := strconv.FormatInt(cur.AuthorUID, 10)
			for i, p := range newParts {
				if p.Link != "" {
					if err := s.References.Attach(tx, owner, "video-stream", entity, "part/"+strconv.Itoa(i), p.Link); err != nil {
						return err
					}
				}
			}
		}
		if updated.VideoID > 0 && s.Intents != nil && s.Index != nil && s.Index.Enabled() {
			if err := s.Intents.Fence(tx, updated.VideoID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	s.invalidateCache(updated.VideoUUID, updated.VideoID)
	s.syncSearchIndex(ctx, updated, now)
	return updated.VideoID, nil
}

// BatchUpdate atomically verifies author ownership across all target videos and applies
// tag additions/removals, partition/subPartition updates, and/or visibility changes.
func (s *VideoStore) BatchUpdate(ctx context.Context, authorAccountID string, videoUUIDs []string, patch api.StudioBatchPatch, now int64) (int, error) {
	authorAccountID = strings.TrimSpace(authorAccountID)
	if authorAccountID == "" || len(videoUUIDs) == 0 {
		return 0, api.ErrInvalidInput
	}
	normVis, err := validateStudioBatchPatch(patch)
	if err != nil {
		return 0, err
	}
	uniqueUUIDs := make([]string, 0, len(videoUUIDs))
	seen := make(map[string]struct{}, len(videoUUIDs))
	for _, raw := range videoUUIDs {
		id := strings.ToLower(strings.TrimSpace(raw))
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		uniqueUUIDs = append(uniqueUUIDs, id)
	}
	if len(uniqueUUIDs) == 0 {
		return 0, api.ErrInvalidInput
	}
	st, err := s.requireStore()
	if err != nil {
		return 0, err
	}
	if now <= 0 {
		now = s.nowMillis()
	}
	var updatedDocs []videoDoc
	err = s.withTx(ctx, func(tx context.Context) error {
		col := st.Collection("videos")
		var docs []videoDoc
		if err := col.Find(tx, datastore.In("videoUuid", uniqueUUIDs), datastore.FindOptions{}, &docs); err != nil {
			return err
		}
		if len(docs) != len(uniqueUUIDs) {
			return api.ErrNotFound
		}
		for _, d := range docs {
			if d.AuthorAccountID != authorAccountID {
				return api.ErrForbidden
			}
		}
		updatedDocs = make([]videoDoc, 0, len(docs))
		for _, d := range docs {
			mut := datastore.NewMutation().Set("editDateTime", now)
			if len(patch.AddTags) > 0 || len(patch.RemoveTags) > 0 {
				mut = mut.Set("tagIds", mergeVideoTagIDs(d.TagIDs, patch.AddTags, patch.RemoveTags))
			}
			if patch.Partition != nil {
				p := strings.TrimSpace(*patch.Partition)
				mut = mut.Set("partition", p)
				if p != "" {
					mut = mut.Set("videoCategory", p)
				}
			}
			if patch.SubPartition != nil {
				mut = mut.Set("subPartition", strings.TrimSpace(*patch.SubPartition))
			}
			if normVis != nil {
				mut = mut.Set("visibility", *normVis)
				if *normVis != api.VisibilityPassword {
					mut = mut.Unset("accessPasswordHash", "unlockSecret")
				}
			}
			var nextDoc videoDoc
			if err := col.FindOneAndUpdate(
				tx,
				datastore.And(datastore.Eq("videoUuid", d.VideoUUID), datastore.Eq("uploaderUUID", authorAccountID)),
				mut,
				datastore.FindOneAndUpdateOptions{ReturnAfter: true},
				&nextDoc,
			); err != nil {
				return err
			}
			if nextDoc.VideoID > 0 && s.Intents != nil && s.Index != nil && s.Index.Enabled() {
				if err := s.Intents.Fence(tx, nextDoc.VideoID); err != nil {
					return err
				}
			}
			updatedDocs = append(updatedDocs, nextDoc)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	for _, doc := range updatedDocs {
		s.invalidateCache(doc.VideoUUID, doc.VideoID)
		s.syncSearchIndex(ctx, doc, now)
	}
	return len(updatedDocs), nil
}

// SetDMCAStatus applies a DMCA takedown or restoration to a video referenced by UUID, numeric videoId, or DK1 shortCode.
func (s *VideoStore) SetDMCAStatus(ctx context.Context, videoRef string, takedown bool, reason, actorID string, now int64) error {
	filter, _, ok := parseVideoRefFilter(videoRef)
	if !ok {
		trimmed := strings.ToLower(strings.TrimSpace(videoRef))
		if trimmed == "" {
			return api.ErrInvalidInput
		}
		filter = datastore.Eq("videoUuid", trimmed)
	}
	st, err := s.requireStore()
	if err != nil {
		return err
	}
	var cur videoDoc
	if err := st.Collection("videos").FindOne(ctx, filter, datastore.FindOneOptions{}, &cur); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.ErrNotFound
		}
		return err
	}
	if now <= 0 {
		now = s.nowMillis()
	}
	nextStatus := api.StatusPublished
	var rejectReason *string
	if takedown {
		nextStatus = api.StatusRejected
		msg := strings.TrimSpace(reason)
		if msg == "" {
			msg = "DMCA copyright takedown"
		} else if !strings.HasPrefix(strings.ToLower(msg), "dmca") {
			msg = "DMCA takedown: " + msg
		}
		rejectReason = &msg
	}
	_, err = s.AdminUpdate(ctx, api.AdminUpdateInput{
		VideoUUID:    cur.VideoUUID,
		Status:       &nextStatus,
		RejectReason: rejectReason,
		EditorID:     actorID,
		Now:          now,
	})
	return err
}

func scoreSearchVideo(d videoDoc, keyword string) float64 {
	kw := strings.ToLower(strings.TrimSpace(keyword))
	score := 1.0
	if kw != "" {
		lowerTitle := strings.ToLower(d.Title)
		switch {
		case lowerTitle == kw:
			score += 10.0
		case strings.HasPrefix(lowerTitle, kw):
			score += 6.0
		case strings.Contains(lowerTitle, kw):
			score += 4.0
		}
		if strings.Contains(strings.ToLower(d.Description), kw) {
			score += 1.5
		}
	}
	if d.WatchedCount > 0 {
		score += math.Log10(float64(d.WatchedCount) + 1.0)
	}
	return score
}

// SearchLocalVideos serves passive search.sources@1 (Kind: "video") for federated fallback search.
func (s *VideoStore) SearchLocalVideos(ctx context.Context, q content.SearchFallbackQuery, now int64) ([]content.SearchItem, error) {
	st, err := s.requireStore()
	if err != nil {
		return nil, err
	}
	if now <= 0 {
		now = s.nowMillis()
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	clauses := []datastore.Filter{
		publishedStatusFilter(),
		publicVisibilityFilter(),
		activeStoryFilter(now),
	}
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		clauses = append(clauses, datastore.Or(
			datastore.Contains("title", kw, true),
			datastore.Contains("description", kw, true),
			datastore.Contains("partition", kw, true),
			datastore.Contains("subPartition", kw, true),
			datastore.Contains("videoCategory", kw, true),
		))
	}
	if q.AuthorUID != nil {
		clauses = append(clauses, datastore.Or(
			datastore.Eq("uploaderId", *q.AuthorUID),
			datastore.Eq("acceptedParticipantUids", *q.AuthorUID),
		))
	}
	if p := strings.TrimSpace(q.Partition); p != "" {
		clauses = append(clauses, datastore.Or(
			datastore.Eq("partition", p),
			datastore.Eq("videoCategory", p),
		))
	}
	if q.MinDuration != nil {
		clauses = append(clauses, datastore.Gte("duration", *q.MinDuration))
	}
	if q.MaxDuration != nil {
		clauses = append(clauses, datastore.Lte("duration", *q.MaxDuration))
	}
	if q.PublishedFrom != nil {
		clauses = append(clauses, datastore.Gte("uploadDate", *q.PublishedFrom))
	}
	if q.PublishedTo != nil {
		clauses = append(clauses, datastore.Lte("uploadDate", *q.PublishedTo))
	}
	sortSpec := []datastore.SortField{datastore.Desc("watchedCount"), datastore.Desc("uploadDate")}
	switch strings.ToLower(strings.TrimSpace(q.SortBy)) {
	case "latest":
		sortSpec = []datastore.SortField{datastore.Desc("uploadDate"), datastore.Desc("videoId")}
	case "views":
		sortSpec = []datastore.SortField{datastore.Desc("watchedCount"), datastore.Desc("videoId")}
	}
	var docs []videoDoc
	if err := st.Collection("videos").Find(ctx, datastore.And(clauses...), datastore.FindOptions{
		Sort:  sortSpec,
		Limit: int64(limit),
	}, &docs); err != nil {
		return nil, err
	}
	out := make([]content.SearchItem, 0, len(docs))
	for _, d := range docs {
		sc := ""
		if d.VideoID > 0 {
			sc, _ = shortcode.Encode(d.VideoID)
		}
		partition := d.Partition
		if partition == "" {
			partition = d.Category
		}
		out = append(out, content.SearchItem{
			Kind:            "video",
			ID:              d.VideoUUID,
			ShortCode:       sc,
			Title:           d.Title,
			Snippet:         d.Description,
			CoverURL:        d.Cover,
			AuthorAccountID: d.AuthorAccountID,
			AuthorUID:       d.AuthorUID,
			Partition:       partition,
			Views:           d.WatchedCount,
			DurationSeconds: d.Duration,
			PublishedAt:     d.UploadedAt,
			Score:           scoreSearchVideo(d, q.Keyword),
		})
	}
	return out, nil
}

type studioPublishDraftPayload struct {
	Title        string
	Description  string
	Cover        string
	Category     string
	Partition    string
	SubPartition string
	Visibility   string
	Duration     float64
	AuthorUID    int64
	TagIDs       []int64
	Parts        []api.StudioPartSource
}

// PublishFromStudio fulfills passive studio.publish-hooks@1 (Kind: "video") by either
// promoting an existing author-owned video draft/scheduled entry to published, or materializing
// and publishing a video directly from a scheduled studio draft payload.
func (s *VideoStore) PublishFromStudio(ctx context.Context, authorAccountID, targetID string, payload []byte, now int64) (string, error) {
	authorAccountID = strings.TrimSpace(authorAccountID)
	targetID = strings.TrimSpace(targetID)
	if authorAccountID == "" {
		return "", api.ErrInvalidInput
	}
	st, err := s.requireStore()
	if err != nil {
		return "", err
	}
	if now <= 0 {
		now = s.nowMillis()
	}

	var published videoDoc
	var foundExisting bool
	err = s.withTx(ctx, func(tx context.Context) error {
		col := st.Collection("videos")
		if targetID != "" {
			filter, _, ok := parseVideoRefFilter(targetID)
			if !ok {
				filter = datastore.Eq("videoUuid", strings.ToLower(targetID))
			}
			var cur videoDoc
			findErr := col.FindOne(tx, filter, datastore.FindOneOptions{}, &cur)
			if findErr == nil {
				foundExisting = true
				if cur.AuthorAccountID != authorAccountID {
					return api.ErrForbidden
				}
				if effectiveStatus(cur) == api.StatusPublished && cur.VideoID > 0 {
					published = cur
					return nil
				}
				vidID := cur.VideoID
				if vidID <= 0 {
					allocated, allocErr := s.allocateVideoID(tx, st, nil)
					if allocErr != nil {
						return allocErr
					}
					vidID = allocated
				}
				if err := col.FindOneAndUpdate(
					tx,
					datastore.Eq("videoUuid", cur.VideoUUID),
					datastore.NewMutation().
						Set("videoId", vidID).
						Set("status", api.StatusPublished).
						Set("pendingReview", false).
						Set("uploadDate", now).
						Set("editDateTime", now).
						Unset("scheduledPublishAt", "rejectReason"),
					datastore.FindOneAndUpdateOptions{ReturnAfter: true},
					&published,
				); err != nil {
					return err
				}
				if s.References != nil {
					if err := s.References.Mark(tx, "video/"+published.VideoUUID, "approved"); err != nil {
						return err
					}
				}
				if published.VideoID > 0 && s.Intents != nil && s.Index != nil && s.Index.Enabled() && isSearchIndexable(published, now) {
					if err := s.Intents.Fence(tx, published.VideoID); err != nil {
						return err
					}
				}
				return nil
			}
			if !errors.Is(findErr, datastore.ErrNotFound) {
				return findErr
			}
		}

		if len(payload) == 0 {
			return api.ErrNotFound
		}
		var draft studioPublishDraftPayload
		if err := json.Unmarshal(payload, &draft); err != nil {
			return api.ErrInvalidInput
		}
		title := strings.TrimSpace(draft.Title)
		if title == "" {
			return api.ErrInvalidInput
		}
		vis := NormalizeVisibility(draft.Visibility)
		if vis == "" || vis == api.VisibilityPassword {
			vis = api.VisibilityPublic
		}
		vidUUID, uuidErr := identifier.NewVideoUUID()
		if uuidErr != nil {
			return uuidErr
		}
		vidID, allocErr := s.allocateVideoID(tx, st, nil)
		if allocErr != nil {
			return allocErr
		}
		parts := make([]videoPartDoc, 0, len(draft.Parts))
		var totalDur float64
		for i, p := range draft.Parts {
			pid := p.PartID
			if pid <= 0 {
				pid = i + 1
			}
			parts = append(parts, videoPartDoc{
				PartID:   pid,
				Title:    strings.TrimSpace(p.Title),
				Link:     strings.TrimSpace(p.Link),
				Duration: p.Duration,
			})
			totalDur += p.Duration
		}
		dur := draft.Duration
		if dur <= 0 {
			dur = totalDur
		}
		partition := strings.TrimSpace(draft.Partition)
		if partition == "" {
			partition = strings.TrimSpace(draft.Category)
		}
		var accUIDs []int64
		if draft.AuthorUID > 0 {
			accUIDs = []int64{draft.AuthorUID}
		}
		published = videoDoc{
			VideoUUID:                     vidUUID,
			VideoID:                       vidID,
			PendingReview:                 false,
			Status:                        api.StatusPublished,
			Visibility:                    vis,
			AgeRating:                     "all",
			CommentPolicy:                 &commentPolicyDoc{Mode: api.CommentPolicyOpen},
			Format:                        api.FormatStandard,
			AcceptedParticipantAccountIDs: []string{authorAccountID},
			AcceptedParticipantUIDs:       accUIDs,
			Title:                         title,
			Description:                   draft.Description,
			Cover:                         draft.Cover,
			Category:                      draft.Category,
			Partition:                     partition,
			SubPartition:                  strings.TrimSpace(draft.SubPartition),
			Duration:                      dur,
			TagIDs:                        slices.Clone(draft.TagIDs),
			Parts:                         parts,
			AuthorAccountID:               authorAccountID,
			AuthorUID:                     draft.AuthorUID,
			UploadedAt:                    now,
			UpdatedAt:                     now,
		}
		if err := col.InsertOne(tx, published); err != nil {
			return err
		}
		if published.VideoID > 0 && s.Intents != nil && s.Index != nil && s.Index.Enabled() && isSearchIndexable(published, now) {
			if err := s.Intents.Fence(tx, published.VideoID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if foundExisting || published.VideoUUID != "" {
		s.invalidateCache(published.VideoUUID, published.VideoID)
		if isSearchIndexable(published, now) {
			s.syncSearchIndex(ctx, published, now)
		}
	}
	return published.VideoUUID, nil
}
