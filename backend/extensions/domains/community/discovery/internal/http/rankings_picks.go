package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/internal/ranking"
)

type cachedRankingsPage struct {
	Rows  []api.RankingEntry
	Total int64
}

func hasAuthOrCookieHeaders(r *http.Request) bool {
	if r == nil {
		return false
	}
	return strings.TrimSpace(r.Header.Get("Cookie")) != "" || strings.TrimSpace(r.Header.Get("Authorization")) != ""
}

func setPublicOrPersonalizedCache(w http.ResponseWriter, r *http.Request, viewer *access.Principal, personalized bool, maxAgeSeconds int) {
	h := w.Header()
	transport.MergeVary(h, "Accept-Language", "Cookie", "Authorization")
	if viewer != nil || personalized || hasAuthOrCookieHeaders(r) {
		h.Set("Cache-Control", "private, no-store")
		return
	}
	h.Set("Cache-Control", "public, max-age="+strconv.Itoa(maxAgeSeconds))
}

func isValidBoard(board string) bool {
	switch board {
	case api.BoardDaily, api.Board3Day, api.BoardWeekly, api.BoardPartition, api.BoardMomentsHot, api.BoardArticlesHot:
		return true
	default:
		return false
	}
}

func (h Handlers) getRankings(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	youthOnly, ok := h.checkListCompliance(w, r, viewer)
	if !ok {
		return
	}
	q := r.URL.Query()
	board := strings.ToLower(strings.TrimSpace(q.Get("board")))
	if board == "" {
		board = api.BoardDaily
	}
	partition := strings.ToLower(strings.TrimSpace(q.Get("partition")))
	if !isValidBoard(board) || (board == api.BoardPartition && partition == "") {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_board")
		return
	}
	if board != api.BoardPartition {
		partition = ""
	}
	pg, errs := transport.ParseOffsetPage(q, 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_pagination", errs...)
		return
	}

	ctx := r.Context()
	cacheKey := board + "|" + partition + "|" + strconv.FormatBool(youthOnly) + "|" + strconv.Itoa(pg.Page) + "|" + strconv.Itoa(pg.PageSize)
	page, err := hotcache.GetOrLoad(ctx, h.rankingsCache, cacheKey, func(loadCtx context.Context) (cachedRankingsPage, error) {
		rows, total, lErr := h.Store.ListRankings(loadCtx, api.RankingQuery{
			Board:     board,
			Partition: partition,
			YouthOnly: youthOnly,
			Page:      pg.Page,
			PageSize:  pg.PageSize,
		})
		if lErr != nil {
			return cachedRankingsPage{}, lErr
		}
		return cachedRankingsPage{Rows: rows, Total: total}, nil
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "discovery.service_unavailable")
		return
	}

	var filter *ranking.ContentFilter
	if viewer != nil {
		filter, err = h.buildContentFilter(ctx, viewer, youthOnly)
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "discovery.service_unavailable")
			return
		}
	}

	visibleRows := page.Rows
	if filter != nil {
		visibleRows = make([]api.RankingEntry, 0, len(page.Rows))
		for _, row := range page.Rows {
			if filter.AllowItem(row.Item) {
				visibleRows = append(visibleRows, row)
			}
		}
	}

	authorIDs := make([]string, 0, len(visibleRows))
	for _, row := range visibleRows {
		authorIDs = append(authorIDs, row.Item.AuthorAccountID)
	}
	cards := h.fetchProfileMap(ctx, authorIDs)

	items := make([]RankingEntryDTO, 0, len(visibleRows))
	for _, row := range visibleRows {
		card, hasCard := cards[row.Item.AuthorAccountID]
		items = append(items, RankingEntryDTO{
			Rank:  row.Rank,
			Board: row.Board,
			Score: row.Score,
			Item:  toDiscoveryItemDTO(row.Item, toAuthorCard(card, hasCard)),
		})
	}

	setPublicOrPersonalizedCache(w, r, viewer, youthOnly, 60)
	h.Responder.OK(w, r, items, &transport.Meta{
		Page: &transport.PageMeta{
			Page:     pg.Page,
			PageSize: pg.PageSize,
			Total:    page.Total,
			HasMore:  int64(pg.Page*pg.PageSize) < page.Total,
		},
	})
}

func (h Handlers) getSurging(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	youthOnly, ok := h.checkListCompliance(w, r, viewer)
	if !ok {
		return
	}
	q := r.URL.Query()
	kind := strings.ToLower(strings.TrimSpace(q.Get("kind")))
	if kind != "" && !isValidKind(kind) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_input")
		return
	}
	partition := strings.ToLower(strings.TrimSpace(q.Get("partition")))
	limit := 50
	if rawLimit := strings.TrimSpace(q.Get("limit")); rawLimit != "" {
		n, err := strconv.Atoi(rawLimit)
		if err != nil || n < 1 || n > 100 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_pagination")
			return
		}
		limit = n
	}

	ctx := r.Context()
	filter, err := h.buildContentFilter(ctx, viewer, youthOnly)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "discovery.service_unavailable")
		return
	}
	// Query latest two hour buckets so boundary minutes just past :00 never return an empty chart.
	minBucket := ranking.TruncateHourUTC(h.nowMillis()) - int64(time.Hour/time.Millisecond)
	snaps, err := h.Store.ListSurgingSnapshots(ctx, kind, partition, minBucket, limit*2)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "discovery.service_unavailable")
		return
	}
	keys := make([]string, 0, len(snaps))
	for _, s := range snaps {
		keys = append(keys, s.ItemKey)
	}
	hydrated, err := h.Store.BatchGetItems(ctx, keys)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "discovery.service_unavailable")
		return
	}

	// Sort strictly by VelocityScore descending across the active recent window.
	slices.SortFunc(snaps, func(a, b api.HourlySnapshot) int {
		if a.VelocityScore != b.VelocityScore {
			if a.VelocityScore > b.VelocityScore {
				return -1
			}
			return 1
		}
		return strings.Compare(a.ItemKey, b.ItemKey)
	})

	authorIDs := make([]string, 0, len(snaps))
	for _, s := range snaps {
		if it, found := hydrated[s.ItemKey]; found {
			authorIDs = append(authorIDs, it.AuthorAccountID)
		}
	}
	cards := h.fetchProfileMap(ctx, authorIDs)

	out := make([]SurgingEntryDTO, 0, min(len(snaps), limit))
	for _, s := range snaps {
		item, found := hydrated[s.ItemKey]
		if !found {
			item = api.DiscoveryItem{
				ItemKey:       s.ItemKey,
				Kind:          s.Kind,
				TargetID:      s.TargetID,
				Partition:     s.Partition,
				Views:         s.Views,
				Likes:         s.Likes,
				Coins:         s.Coins,
				Favorites:     s.Favorites,
				Comments:      s.Comments,
				Reposts:       s.Reposts,
				Status:        api.ItemStatusActive,
				AgeRating:     access.RatingAll,
				YouthApproved: true,
			}
		}
		if !filter.AllowItem(item) {
			continue
		}
		card, hasCard := cards[item.AuthorAccountID]
		out = append(out, SurgingEntryDTO{
			Rank:           len(out) + 1,
			VelocityScore:  s.VelocityScore,
			DeltaViews:     s.DeltaViews,
			DeltaLikes:     s.DeltaLikes,
			DeltaCoins:     s.DeltaCoins,
			DeltaFavorites: s.DeltaFavorites,
			DeltaComments:  s.DeltaComments,
			DeltaReposts:   s.DeltaReposts,
			HourBucket:     formatTime(s.HourBucket),
			Item:           toDiscoveryItemDTO(item, toAuthorCard(card, hasCard)),
		})
		if len(out) >= limit {
			break
		}
	}
	setPublicOrPersonalizedCache(w, r, viewer, youthOnly, 30)
	h.Responder.OK(w, r, out)
}

func (h Handlers) listNewbies(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	youthOnly, ok := h.checkListCompliance(w, r, viewer)
	if !ok {
		return
	}
	q := r.URL.Query()
	kind := strings.ToLower(strings.TrimSpace(q.Get("kind")))
	if kind != "" && !isValidKind(kind) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_input")
		return
	}
	partition := strings.ToLower(strings.TrimSpace(q.Get("partition")))
	pg, errs := transport.ParseOffsetPage(q, 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_pagination", errs...)
		return
	}

	ctx := r.Context()
	cfg := h.settings(ctx)
	maxFollowers := cfg.ColdStartMaxFollowers
	filter, err := h.buildContentFilter(ctx, viewer, youthOnly)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "discovery.service_unavailable")
		return
	}

	rawItems, err := h.Store.ListCandidateItems(ctx, api.ItemQuery{
		Kind:         kind,
		Partition:    partition,
		MaxFollowers: &maxFollowers,
		YouthOnly:    youthOnly,
		Limit:        300,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "discovery.service_unavailable")
		return
	}

	now := h.nowMillis()
	type newbieCandidate struct {
		item  api.DiscoveryItem
		score float64
	}
	eligible := make([]newbieCandidate, 0, len(rawItems))
	for _, it := range rawItems {
		if it.AuthorFollowers > maxFollowers || !filter.AllowItem(it) {
			continue
		}
		s := ranking.HotScore(it, cfg, now)
		if s == 0 {
			s = 0.01
		}
		s *= filter.AuthorMultiplier(it.AuthorAccountID, it.AuthorUID)
		it.HotScore = s
		eligible = append(eligible, newbieCandidate{item: it, score: s})
	}
	slices.SortFunc(eligible, func(a, b newbieCandidate) int {
		if a.item.PublishedAt != b.item.PublishedAt && a.score == b.score {
			if a.item.PublishedAt > b.item.PublishedAt {
				return -1
			}
			return 1
		}
		if a.score != b.score {
			if a.score > b.score {
				return -1
			}
			return 1
		}
		return strings.Compare(a.item.ItemKey, b.item.ItemKey)
	})

	total := int64(len(eligible))
	start := int(pg.Skip())
	if start >= len(eligible) {
		h.Responder.OK(w, r, []DiscoveryItemDTO{}, &transport.Meta{
			Page: &transport.PageMeta{Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: false},
		})
		return
	}
	end := min(start+pg.PageSize, len(eligible))
	slice := eligible[start:end]

	authorIDs := make([]string, 0, len(slice))
	for _, c := range slice {
		authorIDs = append(authorIDs, c.item.AuthorAccountID)
	}
	cards := h.fetchProfileMap(ctx, authorIDs)

	items := make([]DiscoveryItemDTO, 0, len(slice))
	for _, c := range slice {
		card, hasCard := cards[c.item.AuthorAccountID]
		items = append(items, toDiscoveryItemDTO(c.item, toAuthorCard(card, hasCard)))
	}
	h.Responder.OK(w, r, items, &transport.Meta{
		Page: &transport.PageMeta{
			Page:     pg.Page,
			PageSize: pg.PageSize,
			Total:    total,
			HasMore:  int64(end) < total,
		},
	})
}

func (h Handlers) listWeeklyPicks(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	youthOnly, ok := h.checkListCompliance(w, r, viewer)
	if !ok {
		return
	}
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_pagination", errs...)
		return
	}
	includeDraft := parseBoolQuery(r.URL.Query().Get("includeDraft")) && h.isAdminPrincipal(r.Context(), viewer)
	rows, total, err := h.Store.ListWeeklyPicks(r.Context(), includeDraft, pg.Page, pg.PageSize)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "discovery.service_unavailable")
		return
	}
	items := make([]WeeklyPickIssueDTO, 0, len(rows))
	for _, row := range rows {
		items = append(items, toWeeklyPickIssueDTO(row, nil, nil))
	}
	setPublicOrPersonalizedCache(w, r, viewer, youthOnly || includeDraft, 60)
	h.Responder.OK(w, r, items, &transport.Meta{
		Page: &transport.PageMeta{
			Page:     pg.Page,
			PageSize: pg.PageSize,
			Total:    total,
			HasMore:  int64(pg.Page*pg.PageSize) < total,
		},
	})
}

func (h Handlers) getWeeklyPick(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	youthOnly, ok := h.checkListCompliance(w, r, viewer)
	if !ok {
		return
	}
	issueNumber, err := strconv.Atoi(strings.TrimSpace(r.PathValue("issueNumber")))
	if err != nil || issueNumber < 1 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_input")
		return
	}
	ctx := r.Context()
	includeDraft := h.isAdminPrincipal(ctx, viewer)
	issue, err := h.Store.GetWeeklyPick(ctx, issueNumber, includeDraft)
	if errors.Is(err, api.ErrWeeklyPickNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "discovery.weekly_pick_not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "discovery.service_unavailable")
		return
	}

	keys := make([]string, 0, len(issue.Items))
	for _, it := range issue.Items {
		keys = append(keys, api.MakeItemKey(it.Kind, it.TargetID))
	}
	hydrated, _ := h.Store.BatchGetItems(ctx, keys)

	// Filter items under youth mode or viewer content blocklist if necessary.
	if (youthOnly || viewer != nil) && len(hydrated) > 0 {
		filter, fErr := h.buildContentFilter(ctx, viewer, youthOnly)
		if fErr != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "discovery.service_unavailable")
			return
		}
		filteredItems := make([]api.WeeklyPickItem, 0, len(issue.Items))
		for _, it := range issue.Items {
			full, exists := hydrated[api.MakeItemKey(it.Kind, it.TargetID)]
			if exists && !filter.AllowItem(full) {
				continue
			}
			filteredItems = append(filteredItems, it)
		}
		issue.Items = filteredItems
	}

	authorIDs := make([]string, 0, len(hydrated))
	for _, it := range hydrated {
		authorIDs = append(authorIDs, it.AuthorAccountID)
	}
	cards := h.fetchProfileMap(ctx, authorIDs)

	setPublicOrPersonalizedCache(w, r, viewer, youthOnly || includeDraft, 60)
	h.Responder.OK(w, r, toWeeklyPickIssueDTO(issue, hydrated, cards))
}

func (h Handlers) adminCreateWeeklyPick(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in CreateWeeklyPickRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	title := strings.TrimSpace(in.Title)
	if in.IssueNumber < 1 || title == "" || utf8.RuneCountInString(title) > maxTitleRunes ||
		utf8.RuneCountInString(strings.TrimSpace(in.Subtitle)) > maxDescRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_input")
		return
	}
	status := strings.ToLower(strings.TrimSpace(in.Status))
	if status == "" {
		status = api.WeeklyPickPublished
	}
	if status != api.WeeklyPickDraft && status != api.WeeklyPickPublished {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_input")
		return
	}
	items, ok := validateWeeklyPickItems(in.Items)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_input")
		return
	}
	now := h.nowMillis()
	var pubAt int64
	if status == api.WeeklyPickPublished {
		pubAt = now
	}
	created, err := h.Store.CreateWeeklyPick(r.Context(), api.WeeklyPickIssue{
		IssueNumber: in.IssueNumber,
		Title:       title,
		Subtitle:    strings.TrimSpace(in.Subtitle),
		CoverURL:    strings.TrimSpace(in.CoverURL),
		Status:      status,
		PublishedAt: pubAt,
		EditorID:    p.AccountID,
		Items:       items,
		CreatedAt:   now,
	})
	event := audit.Event{
		Action:  audit.Define("discovery.weekly_pick.create"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("weekly_pick", strconv.Itoa(in.IssueNumber)),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		// Audit emission is non-fatal after weekly pick creation succeeds.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.Responder.Created(w, r, toWeeklyPickIssueDTO(created, nil, nil))
	case errors.Is(err, api.ErrWeeklyPickExists):
		event.Outcome = audit.Denied
		// Audit emission is non-fatal for duplicate weekly pick issue attempts.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusConflict, "discovery.weekly_pick_exists")
	default:
		event.Outcome = audit.WriteFailure(err)
		// Audit emission is non-fatal on weekly pick create storage failures.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "discovery.service_unavailable")
	}
}

func (h Handlers) adminUpdateWeeklyPick(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	issueNumber, err := strconv.Atoi(strings.TrimSpace(r.PathValue("issueNumber")))
	if err != nil || issueNumber < 1 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_input")
		return
	}
	raw, rawObj, ok := decodeRawObject(w, r)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_input")
		return
	}
	var in UpdateWeeklyPickRequest
	if err := json.Unmarshal(raw, &in); err != nil {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_input")
		return
	}
	_, in.ItemsSet = rawObj["items"]

	patch := api.WeeklyPickPatch{
		EditorID:  p.AccountID,
		UpdatedAt: h.nowMillis(),
	}
	if in.Title != nil {
		t := strings.TrimSpace(*in.Title)
		if t == "" || utf8.RuneCountInString(t) > maxTitleRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_input")
			return
		}
		patch.Title = &t
	}
	if in.Subtitle != nil {
		sub := strings.TrimSpace(*in.Subtitle)
		if utf8.RuneCountInString(sub) > maxDescRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_input")
			return
		}
		patch.Subtitle = &sub
	}
	if in.CoverURL != nil {
		c := strings.TrimSpace(*in.CoverURL)
		patch.CoverURL = &c
	}
	if in.Status != nil {
		st := strings.ToLower(strings.TrimSpace(*in.Status))
		if st != api.WeeklyPickDraft && st != api.WeeklyPickPublished {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_input")
			return
		}
		patch.Status = &st
	}
	if in.ItemsSet {
		items, valid := validateWeeklyPickItems(in.Items)
		if !valid {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_input")
			return
		}
		patch.Items = items
		patch.ItemsSet = true
	}

	updated, err := h.Store.UpdateWeeklyPick(r.Context(), issueNumber, patch)
	event := audit.Event{
		Action:  audit.Define("discovery.weekly_pick.update"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("weekly_pick", strconv.Itoa(issueNumber)),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		// Audit emission is non-fatal after weekly pick update succeeds.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.Responder.OK(w, r, toWeeklyPickIssueDTO(updated, nil, nil))
	case errors.Is(err, api.ErrWeeklyPickNotFound):
		event.Outcome = audit.Denied
		// Audit emission is non-fatal for missing weekly pick update attempts.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "discovery.weekly_pick_not_found")
	default:
		event.Outcome = audit.WriteFailure(err)
		// Audit emission is non-fatal on weekly pick update storage errors.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "discovery.service_unavailable")
	}
}

func (h Handlers) adminDeleteWeeklyPick(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	issueNumber, err := strconv.Atoi(strings.TrimSpace(r.PathValue("issueNumber")))
	if err != nil || issueNumber < 1 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_input")
		return
	}
	err = h.Store.DeleteWeeklyPick(r.Context(), issueNumber)
	event := audit.Event{
		Action:  audit.Define("discovery.weekly_pick.delete"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("weekly_pick", strconv.Itoa(issueNumber)),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		// Audit emission is non-fatal after weekly pick deletion succeeds.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.Responder.NoContent(w, r)
	case errors.Is(err, api.ErrWeeklyPickNotFound):
		event.Outcome = audit.Denied
		// Audit emission is non-fatal for missing weekly pick delete attempts.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "discovery.weekly_pick_not_found")
	default:
		event.Outcome = audit.WriteFailure(err)
		// Audit emission is non-fatal on weekly pick delete storage errors.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "discovery.service_unavailable")
	}
}

func validateWeeklyPickItems(in []WeeklyPickItemInput) ([]api.WeeklyPickItem, bool) {
	if len(in) > maxWeeklyItems {
		return nil, false
	}
	out := make([]api.WeeklyPickItem, 0, len(in))
	for i, it := range in {
		kind := strings.ToLower(strings.TrimSpace(it.Kind))
		targetID := strings.TrimSpace(it.TargetID)
		blurb := strings.TrimSpace(it.EditorialBlurb)
		if !isValidKind(kind) || targetID == "" || utf8.RuneCountInString(blurb) > maxBlurbRunes {
			return nil, false
		}
		order := it.SortOrder
		if order == 0 {
			order = i + 1
		}
		out = append(out, api.WeeklyPickItem{
			Kind:           kind,
			TargetID:       targetID,
			EditorialBlurb: blurb,
			Badge:          strings.TrimSpace(it.Badge),
			SortOrder:      order,
		})
	}
	return out, true
}
