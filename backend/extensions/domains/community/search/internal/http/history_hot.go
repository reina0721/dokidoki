package httpapi

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/hotboard"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/textnorm"
)

func (h Handlers) listSearchHistory(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	limit, ok := parseLimitParam(r.URL.Query().Get("limit"), 50, 200)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_pagination")
		return
	}
	ctx := r.Context()
	if h.isRecentSearchOptedOut(ctx, p.AccountID) {
		h.Responder.OK(w, r, SearchHistoryListResponseDTO{
			Items:    []SearchHistoryItemDTO{},
			OptedOut: true,
		})
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "search.service_unavailable")
		return
	}
	entries, err := h.Store.ListHistory(ctx, p.AccountID, limit)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "search.service_unavailable")
		return
	}
	items := make([]SearchHistoryItemDTO, 0, len(entries))
	for _, e := range entries {
		items = append(items, toHistoryItemDTO(e))
	}
	h.Responder.OK(w, r, SearchHistoryListResponseDTO{
		Items:    items,
		OptedOut: false,
	})
}

func (h Handlers) recordSearchHistory(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, allowed := h.admitInteraction(w, r, p.AccountID)
	if !allowed {
		return
	}
	defer release()

	var in RecordSearchHistoryRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	query := strings.TrimSpace(in.Query)
	norm := textnorm.Normalize(query)
	if query == "" || norm == "" || utf8.RuneCountInString(query) > maxHistoryRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_input")
		return
	}

	ctx := r.Context()
	if h.isRecentSearchOptedOut(ctx, p.AccountID) {
		h.Responder.OK(w, r, RecordSearchHistoryResponseDTO{
			Recorded: false,
			OptedOut: true,
		})
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "search.service_unavailable")
		return
	}

	cfg := h.settings(ctx)
	entry, err := h.Store.UpsertHistory(ctx, p.AccountID, query, norm, cfg.MaxHistoryPerUser, h.nowMillis())
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "search.service_unavailable")
		return
	}
	dto := toHistoryItemDTO(entry)
	h.Responder.Created(w, r, RecordSearchHistoryResponseDTO{
		Recorded: true,
		OptedOut: false,
		Item:     &dto,
	})
}

func (h Handlers) clearSearchHistory(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "search.service_unavailable")
		return
	}
	if err := h.Store.ClearHistory(r.Context(), p.AccountID); err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "search.service_unavailable")
		return
	}
	h.Responder.NoContent(w, r)
}

func (h Handlers) deleteSearchHistoryItem(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	termID := strings.TrimSpace(r.PathValue("termId"))
	if termID == "" {
		h.writeErr(w, r, http.StatusNotFound, "search.history_not_found")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "search.service_unavailable")
		return
	}
	deleted, err := h.Store.DeleteHistoryByTermID(r.Context(), p.AccountID, termID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "search.service_unavailable")
		return
	}
	if !deleted {
		h.writeErr(w, r, http.StatusNotFound, "search.history_not_found")
		return
	}
	h.Responder.NoContent(w, r)
}

func (h Handlers) getHotBoard(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	limit, ok := parseLimitParam(r.URL.Query().Get("limit"), defaultHotLimit, maxHotLimit)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_pagination")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "search.service_unavailable")
		return
	}

	ctx := r.Context()
	cfg := h.settings(ctx)
	cacheTTL := time.Duration(cfg.HotBoardCacheSeconds) * time.Second
	cacheKey := "hot:" + strconv.Itoa(limit)

	payload, err := hotcache.GetOrLoadWithTTL(ctx, h.hotBoardCache, cacheKey, func(loadCtx context.Context) (HotBoardResponseDTO, time.Duration, error) {
		terms, listErr := h.Store.ListHotBoard(loadCtx, false, maxHotLimit*2)
		if listErr != nil {
			return HotBoardResponseDTO{}, 0, listErr
		}
		if len(terms) == 0 {
			// Compute on-the-fly from recent deduplicated events before first scheduled refresh.
			now := h.nowMillis()
			windowStart := hotboard.TruncateHourUTC(now - int64(cfg.HotWindowHours)*int64(time.Hour/time.Millisecond))
			events, evErr := h.Store.ListHotEventsSince(loadCtx, windowStart, 10000)
			if evErr == nil && len(events) > 0 {
				allCurated, _ := h.Store.ListHotBoard(loadCtx, true, maxHotLimit*2)
				terms = hotboard.ComputeBoard(events, allCurated, now, cfg.HotDecayHalfLifeHours, maxHotLimit*2)
			}
		}
		ranked := hotboard.RankVisible(terms, limit)
		items := make([]HotTermDTO, 0, len(ranked))
		var latestUpdated int64
		for i, t := range ranked {
			if t.UpdatedAt > latestUpdated {
				latestUpdated = t.UpdatedAt
			}
			items = append(items, toHotTermDTO(i+1, t, false))
		}
		return HotBoardResponseDTO{
			Items:     items,
			UpdatedAt: formatTime(latestUpdated),
		}, cacheTTL, nil
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "search.service_unavailable")
		return
	}

	w.Header().Set("Cache-Control", "public, max-age="+strconv.Itoa(cfg.HotBoardCacheSeconds))
	h.Responder.OK(w, r, payload)
}
