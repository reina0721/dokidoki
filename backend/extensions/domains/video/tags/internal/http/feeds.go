package httpapi

import (
	"cmp"
	"context"
	"errors"
	"math"
	"net/http"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
)

type featuredFeedCursor struct {
	Offset int `json:"o"`
}

type workFeedCursor struct {
	Tab         string `json:"t"`
	Popularity  int64  `json:"p,omitempty"`
	PublishedAt int64  `json:"ts"`
	Kind        string `json:"k"`
	ID          string `json:"id"`
}

func (h Handlers) resolveViewerBlocking(ctx context.Context, viewer *access.Principal) (blockedAuthors []string, blockedAuthorSet map[string]struct{}, blockedTags []int64, blockedTagSet map[int64]struct{}, textFilter func(string) bool) {
	if viewer == nil || viewer.AccountID == "" || h.ContentPolicy == nil {
		return nil, nil, nil, nil, nil
	}
	rules, err := h.ContentPolicy.ForAccount(ctx, viewer.AccountID)
	if err != nil {
		return nil, nil, nil, nil, nil
	}
	if len(rules.Authors) > 0 {
		blockedAuthorSet = make(map[string]struct{}, len(rules.Authors))
		blockedAuthors = make([]string, 0, len(rules.Authors))
		for _, a := range rules.Authors {
			if a != nil && *a != "" {
				if _, dup := blockedAuthorSet[*a]; !dup {
					blockedAuthorSet[*a] = struct{}{}
					blockedAuthors = append(blockedAuthors, *a)
				}
			}
		}
	}
	if len(rules.Tags) > 0 {
		rawTagIDs := make([]int64, 0, len(rules.Tags))
		seen := make(map[int64]struct{}, len(rules.Tags))
		for _, t := range rules.Tags {
			if !math.IsNaN(t) && !math.IsInf(t, 0) && t > 0 && t == math.Trunc(t) {
				tid := int64(t)
				if _, dup := seen[tid]; !dup {
					seen[tid] = struct{}{}
					rawTagIDs = append(rawTagIDs, tid)
				}
			}
		}
		if len(rawTagIDs) > 0 {
			expanded, expErr := h.Store.ExpandQueryIDs(ctx, rawTagIDs, false)
			if expErr != nil || len(expanded) == 0 {
				expanded = rawTagIDs
			}
			blockedTags = expanded
			blockedTagSet = make(map[int64]struct{}, len(expanded))
			for _, tid := range expanded {
				blockedTagSet[tid] = struct{}{}
			}
		}
	}
	textFilter, _ = h.ContentPolicy.TextFilter(ctx, viewer.AccountID)
	return blockedAuthors, blockedAuthorSet, blockedTags, blockedTagSet, textFilter
}

func compareTagWorkItems(tab string, a, b content.TagWorkItem) int {
	if tab == "hot" {
		if c := cmp.Compare(b.Popularity, a.Popularity); c != 0 {
			return c
		}
	}
	if c := cmp.Compare(b.PublishedAt, a.PublishedAt); c != 0 {
		return c
	}
	if c := cmp.Compare(a.Kind, b.Kind); c != 0 {
		return c
	}
	return cmp.Compare(b.ID, a.ID)
}

func isAfterFeedCursor(tab string, item content.TagWorkItem, cur workFeedCursor) bool {
	pivot := content.TagWorkItem{
		Popularity:  cur.Popularity,
		PublishedAt: cur.PublishedAt,
		Kind:        cur.Kind,
		ID:          cur.ID,
	}
	return compareTagWorkItems(tab, item, pivot) > 0
}

func (h Handlers) listTagWorks(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	id, ok := parsePositiveTagID(r.PathValue("tagId"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_id")
		return
	}
	q := r.URL.Query()
	tab := strings.ToLower(strings.TrimSpace(q.Get("tab")))
	if tab == "" {
		tab = "latest"
	}
	if tab != "featured" && tab != "latest" && tab != "hot" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_input")
		return
	}
	kind := strings.ToLower(strings.TrimSpace(q.Get("kind")))
	if kind != "" && !validWorkKindRe.MatchString(kind) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_input")
		return
	}
	includeChildren := false
	if rawInc := strings.ToLower(strings.TrimSpace(q.Get("includeChildren"))); rawInc != "" {
		switch rawInc {
		case "true", "1":
			includeChildren = true
		case "false", "0":
			includeChildren = false
		default:
			h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_input")
			return
		}
	}

	cp, errs := transport.ParseCursorPage(q, 20, 50)
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_pagination", errs...)
		return
	}

	youthOnly := false
	if h.Guard != nil {
		dec, allowed := h.Guard.CheckCompliance(w, r, viewer, access.RatingAll, true)
		if !allowed {
			return
		}
		youthOnly = dec.YouthOnly
	} else if viewer != nil && viewer.YouthMode {
		youthOnly = true
	}

	tag, err := h.Store.GetByID(r.Context(), id, nil)
	if errors.Is(err, api.ErrNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "tags.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "tags.service_unavailable")
		return
	}
	canonicalTag := tag
	if tag.MergedIntoTagID > 0 {
		canonIDs, cErr := h.Store.CanonicalizeIDs(r.Context(), []int64{id})
		if cErr != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "tags.service_unavailable")
			return
		}
		if len(canonIDs) > 0 && canonIDs[0] != id {
			if cTag, gErr := h.Store.GetByID(r.Context(), canonIDs[0], nil); gErr == nil {
				canonicalTag = cTag
			} else if !errors.Is(gErr, api.ErrNotFound) {
				h.writeErr(w, r, http.StatusServiceUnavailable, "tags.service_unavailable")
				return
			}
		}
	}

	viewerID := ""
	if viewer != nil {
		viewerID = viewer.AccountID
	}
	blockedAuthors, blockedAuthorSet, blockedTags, blockedTagSet, textFilter := h.resolveViewerBlocking(r.Context(), viewer)

	if tab == "featured" {
		h.serveFeaturedWorks(w, r, canonicalTag, viewer, viewerID, kind, cp, youthOnly, blockedAuthorSet, textFilter)
		return
	}

	var cur workFeedCursor
	hasCursor := false
	if cp.Cursor != "" {
		if err := transport.DecodeCursor(cp.Cursor, &cur); err != nil || cur.Tab != tab || cur.Kind == "" || cur.ID == "" {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_cursor")
			return
		}
		hasCursor = true
	}

	expandedIDs, err := h.Store.ExpandQueryIDs(r.Context(), []int64{canonicalTag.TagID}, includeChildren)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "tags.service_unavailable")
		return
	}

	var sources []content.TagContentSource
	if h.ContentSources != nil {
		if kind != "" {
			if src, ok := h.ContentSources.Lookup(kind); ok {
				sources = []content.TagContentSource{src}
			}
		} else {
			sources = h.ContentSources.ListSources()
		}
	}

	if len(sources) == 0 {
		h.Responder.OK(w, r, []TagWorkDTO{}, &transport.Meta{Page: &transport.PageMeta{PageSize: cp.Limit, HasMore: false}})
		return
	}

	fetchLimit := cp.Limit + 1
	if tab == "hot" && hasCursor {
		fetchLimit = min(cp.Limit*4+20, 200)
	}

	type workKey struct {
		kind string
		id   string
	}
	seen := make(map[workKey]struct{})
	merged := make([]content.TagWorkItem, 0, fetchLimit)
	var lastErr error
	succeeded := 0

	for _, src := range sources {
		if src.ListByTagIDs == nil {
			continue
		}
		srcQuery := content.TagContentQuery{
			TagIDs:          expandedIDs,
			ViewerAccountID: viewerID,
			Sort:            tab,
			YouthOnly:       youthOnly,
			BlockedAuthors:  blockedAuthors,
			BlockedTagIDs:   blockedTags,
			Limit:           fetchLimit,
		}
		if tab == "latest" && hasCursor {
			srcQuery.BeforeTime = cur.PublishedAt
			srcQuery.BeforeID = cur.ID
			srcQuery.HasCursor = true
		}
		rows, _, srcErr := src.ListByTagIDs(r.Context(), srcQuery)
		if srcErr != nil {
			lastErr = srcErr
			continue
		}
		succeeded++
		for _, item := range rows {
			if item.Kind == "" {
				item.Kind = src.Kind
			}
			item.Kind = strings.ToLower(strings.TrimSpace(item.Kind))
			if item.ID == "" || (kind != "" && item.Kind != kind) {
				continue
			}
			if item.AuthorAccountID != "" {
				if _, blocked := blockedAuthorSet[item.AuthorAccountID]; blocked {
					continue
				}
			}
			if len(blockedTagSet) > 0 && slices.ContainsFunc(item.TagIDs, func(tid int64) bool {
				_, blocked := blockedTagSet[tid]
				return blocked
			}) {
				continue
			}
			if textFilter != nil && (textFilter(item.Title) || textFilter(item.Summary)) {
				continue
			}
			if hasCursor && !isAfterFeedCursor(tab, item, cur) {
				continue
			}
			k := workKey{kind: item.Kind, id: item.ID}
			if _, dup := seen[k]; dup {
				continue
			}
			seen[k] = struct{}{}
			merged = append(merged, item)
		}
	}
	if succeeded == 0 && lastErr != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "tags.service_unavailable")
		return
	}

	slices.SortFunc(merged, func(a, b content.TagWorkItem) int {
		return compareTagWorkItems(tab, a, b)
	})

	hasMore := len(merged) > cp.Limit
	if hasMore {
		merged = merged[:cp.Limit]
	}

	var nextCursor string
	if hasMore && len(merged) > 0 {
		last := merged[len(merged)-1]
		if encoded, encErr := transport.EncodeCursor(workFeedCursor{
			Tab:         tab,
			Popularity:  last.Popularity,
			PublishedAt: last.PublishedAt,
			Kind:        last.Kind,
			ID:          last.ID,
		}); encErr == nil {
			nextCursor = encoded
		}
	}

	out := make([]TagWorkDTO, 0, len(merged))
	for _, it := range merged {
		out = append(out, TagWorkDTO{
			Kind:        it.Kind,
			ID:          it.ID,
			ShortCode:   it.ShortCode,
			Title:       it.Title,
			Summary:     it.Summary,
			CoverURL:    it.CoverURL,
			AuthorUID:   it.AuthorUID,
			TagIDs:      it.TagIDs,
			Popularity:  it.Popularity,
			PublishedAt: formatMillis(it.PublishedAt),
		})
	}
	h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
		PageSize:   cp.Limit,
		HasMore:    hasMore,
		NextCursor: nextCursor,
	}})
}

func (h Handlers) serveFeaturedWorks(
	w http.ResponseWriter,
	r *http.Request,
	canonicalTag api.Tag,
	viewer *access.Principal,
	viewerID string,
	kind string,
	cp transport.CursorPage,
	youthOnly bool,
	blockedAuthorSet map[string]struct{},
	textFilter func(string) bool,
) {
	offset := 0
	if cp.Cursor != "" {
		var cur featuredFeedCursor
		if err := transport.DecodeCursor(cp.Cursor, &cur); err != nil || cur.Offset < 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_cursor")
			return
		}
		offset = cur.Offset
	}

	ordered := slices.Clone(canonicalTag.FeaturedWorks)
	slices.SortFunc(ordered, func(a, b api.TagFeaturedWork) int {
		if c := cmp.Compare(a.Order, b.Order); c != 0 {
			return c
		}
		if c := cmp.Compare(b.AddedAt, a.AddedAt); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Kind, b.Kind); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})

	hydrated := make([]TagWorkDTO, 0, len(ordered))
	for _, fw := range ordered {
		fwKind := strings.ToLower(strings.TrimSpace(fw.Kind))
		if kind != "" && fwKind != kind {
			continue
		}
		if h.Works == nil {
			hydrated = append(hydrated, TagWorkDTO{
				Kind:     fwKind,
				ID:       fw.ID,
				Featured: true,
				Order:    fw.Order,
			})
			continue
		}
		summary, found, err := h.Works.ResolveWork(r.Context(), viewerID, fwKind, fw.ID)
		if err != nil || !found {
			continue
		}
		if summary.AuthorAccountID != "" {
			if _, blocked := blockedAuthorSet[summary.AuthorAccountID]; blocked {
				continue
			}
		}
		if youthOnly && !summary.YouthApproved {
			continue
		}
		if summary.AgeRating == access.RatingAdult && (viewer == nil || !viewer.AgeVerified || viewer.IsMinor) {
			continue
		}
		if textFilter != nil && (textFilter(summary.Title) || textFilter(summary.Summary)) {
			continue
		}
		hydrated = append(hydrated, TagWorkDTO{
			Kind:        fwKind,
			ID:          summary.ID,
			ShortCode:   summary.ShortCode,
			Title:       summary.Title,
			Summary:     summary.Summary,
			CoverURL:    summary.CoverURL,
			AuthorUID:   summary.AuthorUID,
			Popularity:  summary.Popularity,
			PublishedAt: formatMillis(summary.CreatedAt),
			Featured:    true,
			Order:       fw.Order,
		})
	}

	if offset >= len(hydrated) {
		h.Responder.OK(w, r, []TagWorkDTO{}, &transport.Meta{Page: &transport.PageMeta{PageSize: cp.Limit, HasMore: false}})
		return
	}
	end := min(offset+cp.Limit, len(hydrated))
	pageItems := hydrated[offset:end]
	hasMore := end < len(hydrated)
	var nextCursor string
	if hasMore {
		if encoded, err := transport.EncodeCursor(featuredFeedCursor{Offset: end}); err == nil {
			nextCursor = encoded
		}
	}
	h.Responder.OK(w, r, pageItems, &transport.Meta{Page: &transport.PageMeta{
		PageSize:   cp.Limit,
		HasMore:    hasMore,
		NextCursor: nextCursor,
	}})
}
