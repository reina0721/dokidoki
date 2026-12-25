package httpapi

import (
	"context"
	"errors"
	"net/http"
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

type cachedUserRecall struct {
	Interactions   []api.Interaction
	CoInteractions []api.Interaction
}

func (h Handlers) forYouFeed(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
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

	limit := 20
	if rawLimit := strings.TrimSpace(q.Get("limit")); rawLimit != "" {
		n, err := strconv.Atoi(rawLimit)
		if err != nil || n < 1 || n > 100 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_pagination")
			return
		}
		limit = n
	}

	offset := 0
	if rawCursor := strings.TrimSpace(q.Get("cursor")); rawCursor != "" {
		var cur forYouCursor
		if err := transport.DecodeCursor(rawCursor, &cur); err != nil || cur.Offset < 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_cursor")
			return
		}
		offset = cur.Offset
	}

	ctx := r.Context()
	cfg := h.settings(ctx)
	now := h.nowMillis()

	filter, err := h.buildContentFilter(ctx, viewer, youthOnly)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "discovery.service_unavailable")
		return
	}

	var viewerID string
	var userRecall cachedUserRecall
	var exposedSet map[string]bool
	var profileTags []string

	if viewer != nil && viewer.AccountID != "" {
		viewerID = viewer.AccountID
		profileTags = h.profileInterestTags(ctx, viewer)

		recall, recallErr := hotcache.GetOrLoad(ctx, h.recallCache, viewerID, func(loadCtx context.Context) (cachedUserRecall, error) {
			inters, iErr := h.Store.ListUserInteractions(loadCtx, viewerID, 100)
			if iErr != nil {
				return cachedUserRecall{}, iErr
			}
			seedKeys := make([]string, 0, len(inters))
			seenSeed := make(map[string]bool, len(inters))
			for _, it := range inters {
				k := it.ItemKey
				if k == "" && it.Kind != "" && it.TargetID != "" {
					k = api.MakeItemKey(it.Kind, it.TargetID)
				}
				if k != "" && !seenSeed[k] {
					seenSeed[k] = true
					seedKeys = append(seedKeys, k)
					if len(seedKeys) >= 30 {
						break
					}
				}
			}
			coInters, coErr := h.Store.ListItemCoInteractions(loadCtx, seedKeys, viewerID, 400)
			if coErr != nil {
				return cachedUserRecall{}, coErr
			}
			return cachedUserRecall{Interactions: inters, CoInteractions: coInters}, nil
		})
		if recallErr != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "discovery.service_unavailable")
			return
		}
		userRecall = recall

		since := now - int64(cfg.ExposureDedupeHours)*int64(time.Hour/time.Millisecond)
		exposed, expErr := h.Store.ListRecentExposures(ctx, viewerID, since)
		if expErr != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "discovery.service_unavailable")
			return
		}
		exposedSet = make(map[string]bool, len(exposed))
		for _, k := range exposed {
			exposedSet[k] = true
		}
	}

	// Way 3: Hot/trending backfill from precomputed discovery-rankings.
	board := api.Board3Day
	boardPart := ""
	if partition != "" {
		board = api.BoardPartition
		boardPart = partition
	}
	hotRows, _, _ := h.Store.ListRankings(ctx, api.RankingQuery{
		Board:     board,
		Partition: boardPart,
		YouthOnly: youthOnly,
		Page:      1,
		PageSize:  100,
	})
	hotCandidates := make([]api.DiscoveryItem, 0, len(hotRows))
	for _, row := range hotRows {
		if kind != "" && !strings.EqualFold(row.Item.Kind, kind) {
			continue
		}
		hotCandidates = append(hotCandidates, row.Item)
	}

	// General candidate pool (for CF + tag affinity + fresh backfill).
	allCandidates, err := h.Store.ListCandidateItems(ctx, api.ItemQuery{
		Kind:      kind,
		Partition: partition,
		YouthOnly: youthOnly,
		Limit:     250,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "discovery.service_unavailable")
		return
	}

	// Way 4: Low-follower newbie cold-start pool.
	maxFollowers := cfg.ColdStartMaxFollowers
	newbieCandidates, err := h.Store.ListCandidateItems(ctx, api.ItemQuery{
		Kind:         kind,
		Partition:    partition,
		MaxFollowers: &maxFollowers,
		YouthOnly:    youthOnly,
		Limit:        60,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "discovery.service_unavailable")
		return
	}

	ranked := ranking.RankForYou(ranking.ForYouInput{
		ViewerAccountID:     viewerID,
		UserInteractions:    userRecall.Interactions,
		CoInteractions:      userRecall.CoInteractions,
		ProfileInterestTags: profileTags,
		HotCandidates:       hotCandidates,
		AllCandidates:       allCandidates,
		NewbieCandidates:    newbieCandidates,
		ExposedKeys:         exposedSet,
		Filter:              filter,
		Config:              cfg,
		NowMillis:           now,
		Limit:               limit,
		Offset:              offset,
	})

	// Record exposures for authenticated viewer so subsequent pages/refreshes deduplicate cleanly.
	if viewerID != "" && len(ranked.Items) > 0 {
		expiresAt := now + int64(cfg.ExposureDedupeHours)*int64(time.Hour/time.Millisecond)
		exps := make([]api.Exposure, 0, len(ranked.Items))
		for _, it := range ranked.Items {
			exps = append(exps, api.Exposure{
				AccountID: viewerID,
				ItemKey:   it.Item.ItemKey,
				ServedAt:  now,
				ExpiresAt: expiresAt,
			})
		}
		// Exposure recording is non-fatal once ranked results are ready to serve.
		_ = h.Store.RecordExposures(ctx, exps)
	}

	authorIDs := make([]string, 0, len(ranked.Items))
	for _, it := range ranked.Items {
		authorIDs = append(authorIDs, it.Item.AuthorAccountID)
	}
	cards := h.fetchProfileMap(ctx, authorIDs)

	items := make([]ForYouEntryDTO, 0, len(ranked.Items))
	organicKeys := make([]string, 0, len(ranked.Items))
	for _, it := range ranked.Items {
		card, hasCard := cards[it.Item.AuthorAccountID]
		dto := toDiscoveryItemDTO(it.Item, toAuthorCard(card, hasCard))
		items = append(items, ForYouEntryDTO{
			DiscoveryItemDTO: dto,
			Score:            it.Score,
			RecallSources:    it.RecallSources,
			ColdStart:        it.ColdStart,
		})
		organicKeys = append(organicKeys, dto.ItemKey)
	}

	// CRITICAL: nextCursor offset counts ONLY organic items so injected promos never shift pagination.
	var nextCursor string
	if ranked.HasMore {
		if encoded, err := transport.EncodeCursor(forYouCursor{Offset: offset + len(items)}); err == nil {
			nextCursor = encoded
		}
	}

	if h.Promotions != nil && len(items) > 0 {
		slots, slotErr := h.Promotions.SelectSlots(ctx, PromotionRequest{
			Surface:         "for_you",
			ViewerAccountID: viewerID,
			Partition:       partition,
			Kind:            kind,
			YouthOnly:       youthOnly,
			ViewerIsVIP:     h.isViewerVIP(ctx, viewerID),
			PageLimit:       limit,
			PageOffset:      offset,
			OrganicKeys:     organicKeys,
			BlockedAuthors:  filter.BlockedAuthorList(),
			BlockedTags:     filter.BlockedTagList(),
			BlockedTopics:   filter.BlockedTopicList(),
			ExcludedKeys:    filter.ExcludedItemList(),
		})
		if slotErr == nil && len(slots) > 0 {
			items = splicePromotedForYou(items, slots)
		}
	}

	h.Responder.OK(w, r, items, &transport.Meta{
		Page: &transport.PageMeta{
			PageSize:   limit,
			HasMore:    ranked.HasMore,
			NextCursor: nextCursor,
		},
	})
}

func (h Handlers) recordSignal(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitInteraction(w, r, p.AccountID)
	if !ok {
		return
	}
	defer release()

	var in RecordSignalRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	kind := strings.ToLower(strings.TrimSpace(in.Kind))
	targetID := strings.TrimSpace(in.TargetID)
	signal := strings.ToLower(strings.TrimSpace(in.Signal))
	weight := ranking.SignalWeight(signal)
	if !isValidKind(kind) || targetID == "" || weight <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_signal")
		return
	}
	itemKey := api.MakeItemKey(kind, targetID)
	err := h.Store.RecordSignal(r.Context(), api.Interaction{
		AccountID:    p.AccountID,
		ItemKey:      itemKey,
		Kind:         kind,
		TargetID:     targetID,
		Signal:       signal,
		Weight:       weight,
		Partition:    strings.ToLower(strings.TrimSpace(in.Partition)),
		SubPartition: strings.ToLower(strings.TrimSpace(in.SubPartition)),
		Tags:         normalizeStringList(in.Tags, maxTagsCount, maxTagRunes),
		CreatedAt:    h.nowMillis(),
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "discovery.service_unavailable")
		return
	}
	h.evictUserRecall(p.AccountID)
	h.Responder.OK(w, r, RecordSignalResponseDTO{
		Recorded: true,
		ItemKey:  itemKey,
		Signal:   signal,
		Weight:   weight,
	})
}

func (h Handlers) adminUpsertItem(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in UpsertDiscoveryItemRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	kind := strings.ToLower(strings.TrimSpace(in.Kind))
	targetID := strings.TrimSpace(in.TargetID)
	title := strings.TrimSpace(in.Title)
	if !isValidKind(kind) || targetID == "" || title == "" || utf8.RuneCountInString(title) > maxTitleRunes ||
		!isValidAgeRating(in.AgeRating) || in.DemotionFactor < 0 || in.DemotionFactor > 1 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_input")
		return
	}
	status := strings.ToLower(strings.TrimSpace(in.Status))
	if status == "" {
		status = api.ItemStatusActive
	}
	if status != api.ItemStatusActive && status != api.ItemStatusHidden && status != api.ItemStatusArchived {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_input")
		return
	}
	ageRating := strings.ToLower(strings.TrimSpace(in.AgeRating))
	if ageRating == "" {
		ageRating = access.RatingAll
	}
	youthApproved := true
	if in.YouthApproved != nil {
		youthApproved = *in.YouthApproved
	}
	now := h.nowMillis()
	pubAt := in.PublishedAt
	if pubAt <= 0 {
		pubAt = now
	}
	itemKey := api.MakeItemKey(kind, targetID)
	item := api.DiscoveryItem{
		ItemKey:         itemKey,
		Kind:            kind,
		TargetID:        targetID,
		ShortCode:       strings.TrimSpace(in.ShortCode),
		Title:           title,
		Summary:         strings.TrimSpace(in.Summary),
		CoverURL:        strings.TrimSpace(in.CoverURL),
		AuthorAccountID: strings.TrimSpace(in.AuthorAccountID),
		AuthorUID:       in.AuthorUID,
		AuthorFollowers: max(in.AuthorFollowers, 0),
		Partition:       strings.ToLower(strings.TrimSpace(in.Partition)),
		SubPartition:    strings.ToLower(strings.TrimSpace(in.SubPartition)),
		Tags:            normalizeStringList(in.Tags, maxTagsCount, maxTagRunes),
		Topics:          normalizeStringList(in.Topics, maxTagsCount, maxTagRunes),
		AgeRating:       ageRating,
		YouthApproved:   youthApproved,
		Status:          status,
		Views:           max(in.Views, 0),
		Likes:           max(in.Likes, 0),
		Coins:           max(in.Coins, 0),
		Favorites:       max(in.Favorites, 0),
		Comments:        max(in.Comments, 0),
		Reposts:         max(in.Reposts, 0),
		DemotionFactor:  in.DemotionFactor,
		PublishedAt:     pubAt,
		UpdatedAt:       now,
	}
	item.HotScore = ranking.HotScore(item, h.settings(r.Context()), now)
	saved, err := h.Store.UpsertItem(r.Context(), item)
	event := audit.Event{
		Action:  audit.Define("discovery.item.upsert"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("discovery_item", itemKey),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		event.Outcome = audit.WriteFailure(err)
		// Audit emission is non-fatal on catalog item upsert storage errors.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "discovery.service_unavailable")
		return
	}
	// Audit emission is non-fatal after catalog item upsert succeeds.
	_ = audit.Emit(r.Context(), h.Audit, event)
	h.purgeRankingsCache()
	h.Responder.OK(w, r, toDiscoveryItemDTO(saved, nil))
}

func (h Handlers) adminListItems(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	q := r.URL.Query()
	pg, errs := transport.ParseOffsetPage(q, 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_pagination", errs...)
		return
	}
	kind := strings.ToLower(strings.TrimSpace(q.Get("kind")))
	if kind != "" && !isValidKind(kind) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_input")
		return
	}
	status := strings.ToLower(strings.TrimSpace(q.Get("status")))
	if status != "" && status != "all" && status != api.ItemStatusActive && status != api.ItemStatusHidden && status != api.ItemStatusArchived {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_input")
		return
	}
	rows, total, err := h.Store.ListAdminItems(r.Context(), api.AdminItemQuery{
		Kind:      kind,
		Partition: strings.ToLower(strings.TrimSpace(q.Get("partition"))),
		Status:    status,
		Query:     strings.TrimSpace(q.Get("q")),
		Page:      pg.Page,
		PageSize:  pg.PageSize,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "discovery.service_unavailable")
		return
	}
	authorIDs := make([]string, 0, len(rows))
	for _, it := range rows {
		authorIDs = append(authorIDs, it.AuthorAccountID)
	}
	cards := h.fetchProfileMap(r.Context(), authorIDs)
	items := make([]DiscoveryItemDTO, 0, len(rows))
	for _, it := range rows {
		card, hasCard := cards[it.AuthorAccountID]
		items = append(items, toDiscoveryItemDTO(it, toAuthorCard(card, hasCard)))
	}
	h.Responder.OK(w, r, items, &transport.Meta{
		Page: &transport.PageMeta{
			Page:     pg.Page,
			PageSize: pg.PageSize,
			Total:    total,
			HasMore:  int64(pg.Page*pg.PageSize) < total,
		},
	})
}

func (h Handlers) adminDeleteItem(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	kind := strings.ToLower(strings.TrimSpace(r.PathValue("kind")))
	targetID := strings.TrimSpace(r.PathValue("targetId"))
	if !isValidKind(kind) || targetID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_input")
		return
	}
	itemKey := api.MakeItemKey(kind, targetID)
	err := h.Store.DeleteItem(r.Context(), kind, targetID)
	event := audit.Event{
		Action:  audit.Define("discovery.item.delete"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("discovery_item", itemKey),
		Outcome: audit.Succeeded,
	}
	if errIsNotFound(err, api.ErrItemNotFound) {
		event.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "discovery.item_not_found")
		return
	}
	if err != nil {
		event.Outcome = audit.WriteFailure(err)
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "discovery.service_unavailable")
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, event)
	h.purgeRankingsCache()
	h.Responder.NoContent(w, r)
}

func (h Handlers) relatedItems(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	youthOnly, ok := h.checkListCompliance(w, r, viewer)
	if !ok {
		return
	}
	kind := strings.ToLower(strings.TrimSpace(r.PathValue("kind")))
	ref := strings.TrimSpace(r.PathValue("ref"))
	if !isValidKind(kind) || ref == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_input")
		return
	}
	limit := 12
	if rawLimit := strings.TrimSpace(r.URL.Query().Get("limit")); rawLimit != "" {
		n, err := strconv.Atoi(rawLimit)
		if err != nil || n < 1 || n > 50 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_pagination")
			return
		}
		limit = n
	}

	ctx := r.Context()
	// Respect viewer's noRelatedVideos preference immediately.
	if h.isRelatedOptedOut(ctx, viewer) {
		h.Responder.OK(w, r, RelatedResponseDTO{
			Items:    []RelatedEntryDTO{},
			OptedOut: true,
		})
		return
	}

	seed, err := h.Store.GetItemByRef(ctx, kind, ref)
	if errors.Is(err, api.ErrItemNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "discovery.item_not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "discovery.service_unavailable")
		return
	}

	filter, err := h.buildContentFilter(ctx, viewer, youthOnly)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "discovery.service_unavailable")
		return
	}

	candidates, err := h.Store.ListCandidateItems(ctx, api.ItemQuery{
		YouthOnly:   youthOnly,
		ExcludeKeys: []string{seed.ItemKey},
		Limit:       250,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "discovery.service_unavailable")
		return
	}
	var viewerID string
	if viewer != nil {
		viewerID = viewer.AccountID
	}
	coInters, err := h.Store.ListItemCoInteractions(ctx, []string{seed.ItemKey}, viewerID, 400)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "discovery.service_unavailable")
		return
	}

	related := ranking.RankRelated(ranking.RelatedInput{
		Seed:           seed,
		Candidates:     candidates,
		CoInteractions: coInters,
		Filter:         filter,
		Config:         h.settings(ctx),
		NowMillis:      h.nowMillis(),
		Limit:          limit,
	})

	authorIDs := make([]string, 0, len(related))
	for _, it := range related {
		authorIDs = append(authorIDs, it.Item.AuthorAccountID)
	}
	cards := h.fetchProfileMap(ctx, authorIDs)

	items := make([]RelatedEntryDTO, 0, len(related))
	for _, it := range related {
		card, hasCard := cards[it.Item.AuthorAccountID]
		items = append(items, RelatedEntryDTO{
			DiscoveryItemDTO:   toDiscoveryItemDTO(it.Item, toAuthorCard(card, hasCard)),
			Score:              it.Score,
			JaccardSimilarity:  it.JaccardSimilarity,
			SamePartition:      it.SamePartition,
			CoConsumptionCount: it.CoConsumptionCount,
		})
	}
	h.Responder.OK(w, r, RelatedResponseDTO{
		Items:    items,
		OptedOut: false,
	})
}

func (h Handlers) submitNegativeFeedback(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitInteraction(w, r, p.AccountID)
	if !ok {
		return
	}
	defer release()

	var in NegativeFeedbackRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	action := strings.ToLower(strings.TrimSpace(in.Action))
	sig := api.NegativeSignal{
		AccountID:       p.AccountID,
		Action:          action,
		TargetKind:      strings.ToLower(strings.TrimSpace(in.TargetKind)),
		TargetID:        strings.TrimSpace(in.TargetID),
		AuthorAccountID: strings.TrimSpace(in.AuthorAccountID),
		AuthorUID:       in.AuthorUID,
		Tag:             strings.TrimSpace(in.Tag),
		Topic:           strings.TrimSpace(in.Topic),
		CreatedAt:       h.nowMillis(),
	}
	switch action {
	case api.FeedbackNotInterested:
		if !isValidKind(sig.TargetKind) || sig.TargetID == "" {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_feedback")
			return
		}
	case api.FeedbackLessFromAuthor:
		if sig.AuthorAccountID == "" && sig.AuthorUID <= 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_feedback")
			return
		}
		if sig.AuthorAccountID == "" && sig.AuthorUID > 0 && h.Accounts != nil {
			if acc, found, err := h.Accounts.ByUID(r.Context(), sig.AuthorUID); err == nil && found {
				sig.AuthorAccountID = acc.AccountID
			}
		}
	case api.FeedbackBlockTag:
		if sig.Tag == "" || utf8.RuneCountInString(sig.Tag) > maxTagRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_feedback")
			return
		}
	case api.FeedbackBlockTopic:
		if sig.Topic == "" || utf8.RuneCountInString(sig.Topic) > maxTagRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_feedback")
			return
		}
	default:
		h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_feedback")
		return
	}

	saved, err := h.Store.CreateNegativeSignal(r.Context(), sig)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "discovery.service_unavailable")
		return
	}
	// Evict cached recall set immediately so subsequent For-You, Related, and Nearby queries exclude/downrank right away.
	h.evictUserRecall(p.AccountID)
	h.Responder.Created(w, r, toNegativeFeedbackDTO(saved))
}

func (h Handlers) listMyNegativeFeedback(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_pagination", errs...)
		return
	}
	rows, total, err := h.Store.ListNegativeSignals(r.Context(), p.AccountID, pg.Page, pg.PageSize)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "discovery.service_unavailable")
		return
	}
	items := make([]NegativeFeedbackDTO, 0, len(rows))
	for _, row := range rows {
		items = append(items, toNegativeFeedbackDTO(row))
	}
	h.Responder.OK(w, r, items, &transport.Meta{
		Page: &transport.PageMeta{
			Page:     pg.Page,
			PageSize: pg.PageSize,
			Total:    total,
			HasMore:  int64(pg.Page*pg.PageSize) < total,
		},
	})
}

func (h Handlers) deleteMyNegativeFeedback(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	feedbackID := strings.TrimSpace(r.PathValue("feedbackId"))
	if feedbackID == "" {
		h.writeErr(w, r, http.StatusNotFound, "discovery.feedback_not_found")
		return
	}
	err := h.Store.DeleteNegativeSignal(r.Context(), p.AccountID, feedbackID)
	if errIsNotFound(err, api.ErrFeedbackNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "discovery.feedback_not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "discovery.service_unavailable")
		return
	}
	h.evictUserRecall(p.AccountID)
	h.Responder.NoContent(w, r)
}
