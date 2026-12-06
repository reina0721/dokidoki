package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/internal/domain"
)

func (h Handlers) listPublicPlacements(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	kind := strings.TrimSpace(r.URL.Query().Get("kind"))
	if kind != "" && !api.ValidPlacementKind(kind) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "operations.invalid_input")
		return
	}
	partitionID := strings.TrimSpace(r.URL.Query().Get("partitionId"))
	locale := strings.TrimSpace(r.URL.Query().Get("locale"))

	cfg := h.settings(r.Context())
	ttlSeconds := cfg.PlacementsCacheTTLSeconds
	now := h.nowMillis()

	enabled, err := hotcache.GetOrLoadWithTTL(r.Context(), h.placementsCache, placementsCacheKey, func(loadCtx context.Context) ([]api.Placement, time.Duration, error) {
		rows, loadErr := h.Store.ListEnabledPlacements(loadCtx)
		if loadErr != nil {
			return nil, -1, loadErr
		}
		return rows, time.Duration(ttlSeconds) * time.Second, nil
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}

	// Re-evaluate scheduled startAt/endAt window on every read so items activate/expire promptly on cache hits.
	active := domain.FilterActivePlacements(enabled, now, kind, partitionID, locale, cfg.MaxActivePopups)
	items := make([]PlacementData, 0, len(active))
	for _, p := range active {
		items = append(items, toPlacementData(p, false))
	}
	h.serveCachedETag(w, r, ttlSeconds, items, nil)
}

func (h Handlers) adminListPlacements(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, []string{"priority", "updatedAt"}, "priority", "desc")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "operations.invalid_pagination", errs...)
		return
	}
	kind := strings.TrimSpace(r.URL.Query().Get("kind"))
	if kind != "" && !api.ValidPlacementKind(kind) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "operations.invalid_input")
		return
	}
	var enabledPtr *bool
	if raw := strings.TrimSpace(r.URL.Query().Get("enabled")); raw != "" {
		v, err := strconv.ParseBool(raw)
		if err != nil {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "operations.invalid_input")
			return
		}
		enabledPtr = &v
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	rows, total, err := h.Store.ListPlacementsAdmin(r.Context(), api.ListPlacementsQuery{
		Kind:        kind,
		PartitionID: strings.TrimSpace(r.URL.Query().Get("partitionId")),
		Locale:      strings.TrimSpace(r.URL.Query().Get("locale")),
		Enabled:     enabledPtr,
		Page:        pg.Page,
		PageSize:    pg.PageSize,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	items := make([]PlacementData, 0, len(rows))
	for _, row := range rows {
		items = append(items, toPlacementData(row, true))
	}
	h.Responder.OK(w, r, items, pageMeta(pg.Page, pg.PageSize, total))
}

func (h Handlers) adminCreatePlacement(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in CreatePlacementRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	dismissible := true
	if in.Dismissible != nil {
		dismissible = *in.Dismissible
	}
	created, err := h.Store.CreatePlacement(r.Context(), api.Placement{
		Kind:              in.Kind,
		PartitionID:       in.PartitionID,
		Title:             in.Title,
		Subtitle:          in.Subtitle,
		ImageURL:          in.ImageURL,
		LinkURL:           in.LinkURL,
		Priority:          in.Priority,
		Locale:            in.Locale,
		Enabled:           enabled,
		StartAt:           in.StartAt,
		EndAt:             in.EndAt,
		Dismissible:       dismissible,
		FrequencyCapHours: in.FrequencyCapHours,
		UpdatedAt:         h.nowMillis(),
		UpdatedBy:         p.AccountID,
	})
	event := audit.Event{
		Action:  audit.Define("operations.placement.create"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("placement", created.ID),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		if errors.Is(err, api.ErrInvalidInput) {
			event.Outcome = audit.Denied
		} else {
			event.Outcome = audit.WriteFailure(err)
		}
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; HTTP error still proceeds.
		h.writeStoreErr(w, r, err)
		return
	}
	h.purgePlacementsCache()
	_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; placement creation already committed.
	h.Responder.Created(w, r, toPlacementData(created, true))
}

func (h Handlers) adminUpdatePlacement(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	id := strings.TrimSpace(r.PathValue("placementId"))
	if id == "" {
		h.writeErr(w, r, http.StatusNotFound, "operations.placement_not_found")
		return
	}
	var in UpdatePlacementRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	updated, err := h.Store.UpdatePlacement(r.Context(), id, api.PlacementPatch{
		Kind:              in.Kind,
		PartitionID:       in.PartitionID,
		Title:             in.Title,
		Subtitle:          in.Subtitle,
		ImageURL:          in.ImageURL,
		LinkURL:           in.LinkURL,
		Priority:          in.Priority,
		Locale:            in.Locale,
		Enabled:           in.Enabled,
		StartAt:           in.StartAt,
		EndAt:             in.EndAt,
		Dismissible:       in.Dismissible,
		FrequencyCapHours: in.FrequencyCapHours,
		UpdatedAt:         h.nowMillis(),
		UpdatedBy:         p.AccountID,
	})
	event := audit.Event{
		Action:  audit.Define("operations.placement.update"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("placement", id),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		if errors.Is(err, api.ErrInvalidInput) || errors.Is(err, api.ErrPlacementNotFound) {
			event.Outcome = audit.Denied
		} else {
			event.Outcome = audit.WriteFailure(err)
		}
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; HTTP error still proceeds.
		h.writeStoreErr(w, r, err)
		return
	}
	h.purgePlacementsCache()
	_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; placement update already committed.
	h.Responder.OK(w, r, toPlacementData(updated, true))
}

func (h Handlers) adminDeletePlacement(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	id := strings.TrimSpace(r.PathValue("placementId"))
	if id == "" {
		h.writeErr(w, r, http.StatusNotFound, "operations.placement_not_found")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	err := h.Store.DeletePlacement(r.Context(), id)
	event := audit.Event{
		Action:  audit.Define("operations.placement.delete"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("placement", id),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		if errors.Is(err, api.ErrPlacementNotFound) {
			event.Outcome = audit.Denied
		} else {
			event.Outcome = audit.WriteFailure(err)
		}
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; HTTP error still proceeds.
		h.writeStoreErr(w, r, err)
		return
	}
	h.purgePlacementsCache()
	_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; placement deletion already committed.
	h.Responder.NoContent(w, r)
}
