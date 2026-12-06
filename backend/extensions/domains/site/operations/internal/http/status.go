package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/internal/domain"
)

type cachedIncidentsPage struct {
	Items []StatusIncidentData
	Total int64
}

func (h Handlers) getStatusSummary(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	summary, err := hotcache.GetOrLoad(r.Context(), h.statusCache, "summary", func(loadCtx context.Context) (StatusSummaryData, error) {
		now := h.nowMillis()
		since := now - statusWindow24hMs
		samples, loadErr := h.Store.ListHealthSamplesSince(loadCtx, since)
		if loadErr != nil {
			return StatusSummaryData{}, loadErr
		}
		activeIncidents, _, loadErr := h.Store.ListIncidents(loadCtx, api.ListIncidentsQuery{
			ActiveOnly: true,
			Page:       1,
			PageSize:   50,
		})
		if loadErr != nil {
			return StatusSummaryData{}, loadErr
		}
		compSummaries, baseOverall, latestAt := domain.BuildComponentSummaries(samples, api.StatusRecentSampleCap)
		overall := domain.ApplyActiveIncidentsToOverall(baseOverall, activeIncidents)
		if latestAt <= 0 {
			for _, inc := range activeIncidents {
				if inc.UpdatedAt > latestAt {
					latestAt = inc.UpdatedAt
				}
			}
		}

		compDTOs := make([]ComponentStatusData, 0, len(compSummaries))
		for _, c := range compSummaries {
			compDTOs = append(compDTOs, toComponentStatusData(c))
		}
		incDTOs := make([]StatusIncidentData, 0, len(activeIncidents))
		for _, inc := range activeIncidents {
			incDTOs = append(incDTOs, toStatusIncidentData(inc))
		}
		return StatusSummaryData{
			OverallStatus:   overall,
			UpdatedAt:       latestAt,
			Components:      compDTOs,
			ActiveIncidents: incDTOs,
		}, nil
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.serveCachedETag(w, r, int(statusCacheTTL.Seconds()), summary, nil)
}

func (h Handlers) listStatusIncidents(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, []string{"startedAt", "updatedAt"}, "startedAt", "desc")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "operations.invalid_pagination", errs...)
		return
	}
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	if status != "" && !api.ValidIncidentStatus(status) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "operations.invalid_input")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	cacheKey := fmt.Sprintf("incidents:%s:%d:%d", status, pg.Page, pg.PageSize)
	cached, err := hotcache.GetOrLoad(r.Context(), h.statusCache, cacheKey, func(loadCtx context.Context) (cachedIncidentsPage, error) {
		rows, total, loadErr := h.Store.ListIncidents(loadCtx, api.ListIncidentsQuery{
			Status:   status,
			Page:     pg.Page,
			PageSize: pg.PageSize,
		})
		if loadErr != nil {
			return cachedIncidentsPage{}, loadErr
		}
		items := make([]StatusIncidentData, 0, len(rows))
		for _, row := range rows {
			items = append(items, toStatusIncidentData(row))
		}
		return cachedIncidentsPage{Items: items, Total: total}, nil
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.serveCachedETag(w, r, int(statusCacheTTL.Seconds()), cached.Items, pageMeta(pg.Page, pg.PageSize, cached.Total))
}

func (h Handlers) adminCreateIncident(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in CreateIncidentRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	created, err := h.Store.CreateIncident(r.Context(), api.CreateIncidentInput{
		Title:              in.Title,
		Severity:           in.Severity,
		Status:             in.Status,
		AffectedComponents: in.AffectedComponents,
		Message:            in.Message,
		Author:             p.AccountID,
		StartedAt:          in.StartedAt,
		Now:                h.nowMillis(),
	})
	event := audit.Event{
		Action:  audit.Define("operations.status_incident.create"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("status_incident", created.ID),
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
	h.purgeStatusCache()
	_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; status incident creation already committed.
	h.Responder.Created(w, r, toStatusIncidentData(created))
}

func (h Handlers) adminAddIncidentUpdate(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	incidentID := strings.TrimSpace(r.PathValue("incidentId"))
	if incidentID == "" {
		h.writeErr(w, r, http.StatusNotFound, "operations.incident_not_found")
		return
	}
	var in AddIncidentUpdateRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	updated, err := h.Store.AddIncidentUpdate(r.Context(), api.AddIncidentUpdateInput{
		IncidentID: incidentID,
		Status:     in.Status,
		Message:    in.Message,
		Author:     p.AccountID,
		Now:        h.nowMillis(),
	})
	event := audit.Event{
		Action:  audit.Define("operations.status_incident.add_update"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("status_incident", incidentID),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		if errors.Is(err, api.ErrInvalidInput) || errors.Is(err, api.ErrIncidentNotFound) {
			event.Outcome = audit.Denied
		} else {
			event.Outcome = audit.WriteFailure(err)
		}
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; HTTP error still proceeds.
		h.writeStoreErr(w, r, err)
		return
	}
	h.purgeStatusCache()
	_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; incident update already committed.
	h.Responder.Created(w, r, toStatusIncidentData(updated))
}

func (h Handlers) adminUpdateIncident(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	incidentID := strings.TrimSpace(r.PathValue("incidentId"))
	if incidentID == "" {
		h.writeErr(w, r, http.StatusNotFound, "operations.incident_not_found")
		return
	}
	var in UpdateIncidentRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	updated, err := h.Store.UpdateIncident(r.Context(), incidentID, api.UpdateIncidentPatch{
		Title:              in.Title,
		Severity:           in.Severity,
		Status:             in.Status,
		AffectedComponents: in.AffectedComponents,
		ComponentsSet:      in.AffectedComponents != nil,
		UpdatedAt:          h.nowMillis(),
	})
	event := audit.Event{
		Action:  audit.Define("operations.status_incident.update"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("status_incident", incidentID),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		if errors.Is(err, api.ErrInvalidInput) || errors.Is(err, api.ErrIncidentNotFound) {
			event.Outcome = audit.Denied
		} else {
			event.Outcome = audit.WriteFailure(err)
		}
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; HTTP error still proceeds.
		h.writeStoreErr(w, r, err)
		return
	}
	h.purgeStatusCache()
	_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; incident patch already committed.
	h.Responder.OK(w, r, toStatusIncidentData(updated))
}

func (h Handlers) adminTriggerHealthSample(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	samples, err := h.newSampler().RunSample(r.Context(), true)
	event := audit.Event{
		Action:  audit.Define("operations.status.trigger_sample"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("status_sample", "manual"),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		event.Outcome = audit.WriteFailure(err)
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; HTTP error still proceeds.
		h.writeStoreErr(w, r, err)
		return
	}
	h.purgeStatusCache()
	_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; health sample already persisted.
	items := make([]HealthSampleData, 0, len(samples))
	for _, s := range samples {
		items = append(items, toHealthSampleData(s))
	}
	h.Responder.Created(w, r, items)
}
