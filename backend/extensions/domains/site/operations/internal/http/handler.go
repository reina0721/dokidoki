// Package httpapi implements the HTTP transport adapters, DTO mappers,
// hotcache + strong ETag/304 caching, and audit emission for domains.operations.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/eventbus"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/realtime"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/infra/search"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/internal/domain"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/internal/locales"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/internal/worker"
)

const (
	permOperationsManage = "admin.operations.manage"
	permSupportManage    = "admin.support.manage"

	placementsCacheName    = "operations-placements"
	placementsCacheKey     = "enabled-placements"
	placementsCacheEntries = 16

	editorialCacheName    = "operations-editorial"
	editorialCacheEntries = 512
	editorialCacheTTL     = 60 * time.Second

	statusCacheName    = "operations-status"
	statusCacheEntries = 64
	statusCacheTTL     = 30 * time.Second

	statusWindow24hMs = int64(24 * time.Hour / time.Millisecond)
)

// Guard structurally matches sessionguard.decisions@1.0.0.
type Guard interface {
	Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireBearerOnly(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

// WorkLookup structurally matches space.work-lookup@1.0.0.
type WorkLookup interface {
	ResolveWork(ctx context.Context, viewerAccountID, kind, id string) (content.WorkSummary, bool, error)
}

// Handlers binds all 38 HTTP routes owned by domains.operations.
type Handlers struct {
	Store           api.Store
	RuntimeCfg      runtimecfg.Reader
	HotCache        hotcache.Factory
	Works           WorkLookup
	WriteReadiness  func(context.Context) error
	Objects         objectstore.Store
	SearchIndex     search.IndexClient
	Jobs            jobs.Enqueuer
	EventBusAdmin   eventbus.OutboxAdmin
	Maintenance     maintenance.Service
	Realtime        realtime.Broker
	Guard           Guard
	Responder       transport.Responder
	Audit           audit.Recorder
	Admission       admission.Policy
	Clock           clock.Source
	placementsCache hotcache.Namespace
	editorialCache  hotcache.Namespace
	statusCache     hotcache.Namespace
}

// Register initializes optional hotcache namespaces and contributes all domains.operations routes.
func (h Handlers) Register(routes transport.Routes) error {
	if h.HotCache != nil {
		if h.placementsCache == nil {
			ns, err := h.HotCache.Namespace(hotcache.Spec{
				Name:       placementsCacheName,
				MaxEntries: placementsCacheEntries,
				DefaultTTL: time.Duration(config.DefaultPlacementsCacheTTLSeconds) * time.Second,
			})
			if err != nil {
				return err
			}
			h.placementsCache = ns
		}
		if h.editorialCache == nil {
			ns, err := h.HotCache.Namespace(hotcache.Spec{
				Name:       editorialCacheName,
				MaxEntries: editorialCacheEntries,
				DefaultTTL: editorialCacheTTL,
			})
			if err != nil {
				return err
			}
			h.editorialCache = ns
		}
		if h.statusCache == nil {
			ns, err := h.HotCache.Namespace(hotcache.Spec{
				Name:       statusCacheName,
				MaxEntries: statusCacheEntries,
				DefaultTTL: statusCacheTTL,
			})
			if err != nil {
				return err
			}
			h.statusCache = ns
		}
	}

	for _, rt := range []transport.Route{
		// 1. Homepage Banners, Partition Featured Placements & Site-Wide Popup Notices
		{Method: http.MethodGet, Path: "/api/v1/site/placements", Handle: h.Guard.Optional(h.listPublicPlacements)},
		{Method: http.MethodGet, Path: "/api/v1/admin/site/placements", Permission: permOperationsManage, Handle: h.Guard.RequirePermission(permOperationsManage, h.adminListPlacements)},
		{Method: http.MethodPost, Path: "/api/v1/admin/site/placements", Permission: permOperationsManage, Handle: h.Guard.RequirePermission(permOperationsManage, h.adminCreatePlacement)},
		{Method: http.MethodPatch, Path: "/api/v1/admin/site/placements/{placementId}", Permission: permOperationsManage, Handle: h.Guard.RequirePermission(permOperationsManage, h.adminUpdatePlacement)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/site/placements/{placementId}", Permission: permOperationsManage, Handle: h.Guard.RequirePermission(permOperationsManage, h.adminDeletePlacement)},

		// 2. Themed Submission Contests & Incentive Campaigns
		{Method: http.MethodGet, Path: "/api/v1/contests", Handle: h.Guard.Optional(h.listContests)},
		{Method: http.MethodGet, Path: "/api/v1/contests/{contestId}", Handle: h.Guard.Optional(h.getContest)},
		{Method: http.MethodGet, Path: "/api/v1/contests/{contestId}/entries", Handle: h.Guard.Optional(h.listContestEntries)},
		{Method: http.MethodPost, Path: "/api/v1/contests/{contestId}/entries", Handle: h.Guard.RequireActiveSession(h.submitContestEntry)},
		{Method: http.MethodPost, Path: "/api/v1/admin/contests", Permission: permOperationsManage, Handle: h.Guard.RequirePermission(permOperationsManage, h.adminCreateContest)},
		{Method: http.MethodPatch, Path: "/api/v1/admin/contests/{contestId}", Permission: permOperationsManage, Handle: h.Guard.RequirePermission(permOperationsManage, h.adminUpdateContest)},
		{Method: http.MethodPost, Path: "/api/v1/admin/contests/{contestId}/sync-entries", Permission: permOperationsManage, Handle: h.Guard.RequirePermission(permOperationsManage, h.adminSyncContestEntries)},
		{Method: http.MethodPost, Path: "/api/v1/admin/contests/{contestId}/entries/{entryId}/score", Permission: permOperationsManage, Handle: h.Guard.RequirePermission(permOperationsManage, h.adminScoreContestEntry)},
		{Method: http.MethodPost, Path: "/api/v1/admin/contests/{contestId}/settle", Permission: permOperationsManage, Handle: h.Guard.RequireBearerOnly(permOperationsManage, h.adminSettleContest)},
		{Method: http.MethodGet, Path: "/api/v1/admin/contests/{contestId}/rewards", Permission: permOperationsManage, Handle: h.Guard.RequirePermission(permOperationsManage, h.adminListContestRewards)},

		// 3A. Official Announcements, User Changelogs & Help Center Docs
		{Method: http.MethodGet, Path: "/api/v1/site/announcements", Handle: h.Guard.Optional(h.listAnnouncements)},
		{Method: http.MethodGet, Path: "/api/v1/site/announcements/{docId}", Handle: h.Guard.Optional(h.getAnnouncement)},
		{Method: http.MethodGet, Path: "/api/v1/site/changelogs", Handle: h.Guard.Optional(h.listChangelogs)},
		{Method: http.MethodGet, Path: "/api/v1/site/help-docs", Handle: h.Guard.Optional(h.listHelpDocs)},
		{Method: http.MethodGet, Path: "/api/v1/site/help-docs/{slug}", Handle: h.Guard.Optional(h.getHelpDocBySlug)},
		{Method: http.MethodGet, Path: "/api/v1/admin/site/docs", Permission: permOperationsManage, Handle: h.Guard.RequirePermission(permOperationsManage, h.adminListDocs)},
		{Method: http.MethodPost, Path: "/api/v1/admin/site/docs", Permission: permOperationsManage, Handle: h.Guard.RequirePermission(permOperationsManage, h.adminCreateDoc)},
		{Method: http.MethodPatch, Path: "/api/v1/admin/site/docs/{docId}", Permission: permOperationsManage, Handle: h.Guard.RequirePermission(permOperationsManage, h.adminUpdateDoc)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/site/docs/{docId}", Permission: permOperationsManage, Handle: h.Guard.RequirePermission(permOperationsManage, h.adminDeleteDoc)},

		// 3B. User Feedback & Support Tickets
		{Method: http.MethodPost, Path: "/api/v1/me/support-tickets", Handle: h.Guard.RequireSession(h.createSupportTicket)},
		{Method: http.MethodGet, Path: "/api/v1/me/support-tickets", Handle: h.Guard.RequireSession(h.listMySupportTickets)},
		{Method: http.MethodGet, Path: "/api/v1/me/support-tickets/{ticketId}", Handle: h.Guard.RequireSession(h.getMySupportTicket)},
		{Method: http.MethodPost, Path: "/api/v1/me/support-tickets/{ticketId}/messages", Handle: h.Guard.RequireSession(h.replyMySupportTicket)},
		{Method: http.MethodGet, Path: "/api/v1/admin/support-tickets", Permission: permSupportManage, Handle: h.Guard.RequirePermission(permSupportManage, h.adminListSupportTickets)},
		{Method: http.MethodGet, Path: "/api/v1/admin/support-tickets/{ticketId}", Permission: permSupportManage, Handle: h.Guard.RequirePermission(permSupportManage, h.adminGetSupportTicket)},
		{Method: http.MethodPatch, Path: "/api/v1/admin/support-tickets/{ticketId}", Permission: permSupportManage, Handle: h.Guard.RequirePermission(permSupportManage, h.adminUpdateSupportTicket)},
		{Method: http.MethodPost, Path: "/api/v1/admin/support-tickets/{ticketId}/messages", Permission: permSupportManage, Handle: h.Guard.RequirePermission(permSupportManage, h.adminReplySupportTicket)},

		// 4. External Status Page — Health History & Incident Notices
		{Method: http.MethodGet, Path: "/api/v1/status", Handle: h.Guard.Optional(h.getStatusSummary)},
		{Method: http.MethodGet, Path: "/api/v1/status/incidents", Handle: h.Guard.Optional(h.listStatusIncidents)},
		{Method: http.MethodPost, Path: "/api/v1/admin/status/incidents", Permission: permOperationsManage, Handle: h.Guard.RequirePermission(permOperationsManage, h.adminCreateIncident)},
		{Method: http.MethodPost, Path: "/api/v1/admin/status/incidents/{incidentId}/updates", Permission: permOperationsManage, Handle: h.Guard.RequirePermission(permOperationsManage, h.adminAddIncidentUpdate)},
		{Method: http.MethodPatch, Path: "/api/v1/admin/status/incidents/{incidentId}", Permission: permOperationsManage, Handle: h.Guard.RequirePermission(permOperationsManage, h.adminUpdateIncident)},
		{Method: http.MethodPost, Path: "/api/v1/admin/status/sample", Permission: permOperationsManage, Handle: h.Guard.RequirePermission(permOperationsManage, h.adminTriggerHealthSample)},

		// 5. System SRE Workbench (Jobs, Schedules, Outbox, Maintenance, HotCache)
		{Method: http.MethodGet, Path: "/api/v1/admin/system/jobs", Permission: permOperationsManage, Handle: h.Guard.RequirePermission(permOperationsManage, h.adminListSystemJobs)},
		{Method: http.MethodPost, Path: "/api/v1/admin/system/jobs/{jobId}/retry", Permission: permOperationsManage, Handle: h.Guard.RequireBearerOnly(permOperationsManage, h.adminRetrySystemJob)},
		{Method: http.MethodPost, Path: "/api/v1/admin/system/jobs/{jobId}/cancel", Permission: permOperationsManage, Handle: h.Guard.RequireBearerOnly(permOperationsManage, h.adminCancelSystemJob)},
		{Method: http.MethodGet, Path: "/api/v1/admin/system/job-schedules", Permission: permOperationsManage, Handle: h.Guard.RequirePermission(permOperationsManage, h.adminListSystemJobSchedules)},
		{Method: http.MethodPost, Path: "/api/v1/admin/system/job-schedules/{scheduleId}/trigger", Permission: permOperationsManage, Handle: h.Guard.RequireBearerOnly(permOperationsManage, h.adminTriggerSystemJobSchedule)},
		{Method: http.MethodGet, Path: "/api/v1/admin/system/outbox", Permission: permOperationsManage, Handle: h.Guard.RequirePermission(permOperationsManage, h.adminListSystemOutbox)},
		{Method: http.MethodPost, Path: "/api/v1/admin/system/outbox/replay", Permission: permOperationsManage, Handle: h.Guard.RequireBearerOnly(permOperationsManage, h.adminReplaySystemOutbox)},
		{Method: http.MethodGet, Path: "/api/v1/admin/system/maintenance", Permission: permOperationsManage, Handle: h.Guard.RequirePermission(permOperationsManage, h.adminGetSystemMaintenance)},
		{Method: http.MethodPost, Path: "/api/v1/admin/system/maintenance", Permission: permOperationsManage, Handle: h.Guard.RequireBearerOnly(permOperationsManage, h.adminRunSystemMaintenance)},
		{Method: http.MethodGet, Path: "/api/v1/admin/system/hotcache", Permission: permOperationsManage, Handle: h.Guard.RequirePermission(permOperationsManage, h.adminGetSystemHotCache)},
		{Method: http.MethodPost, Path: "/api/v1/admin/system/hotcache", Permission: permOperationsManage, Handle: h.Guard.RequireBearerOnly(permOperationsManage, h.adminFlushSystemHotCache)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "operations"
		rt.OperationName = rt.ID
		if err := routes.AddRoute(rt); err != nil {
			return err
		}
	}
	return nil
}

func (h Handlers) nowMillis() int64 {
	return clock.Now(h.Clock).UnixMilli()
}

func (h Handlers) settings(ctx context.Context) config.Settings {
	return config.Load(ctx, h.RuntimeCfg)
}

func (h Handlers) newSampler() *worker.HealthSampler {
	return &worker.HealthSampler{
		Store:          h.Store,
		RuntimeCfg:     h.RuntimeCfg,
		WriteReadiness: h.WriteReadiness,
		Objects:        h.Objects,
		SearchIndex:    h.SearchIndex,
		Jobs:           h.Jobs,
		Realtime:       h.Realtime,
		Clock:          h.Clock,
	}
}

func (h Handlers) writeErr(w http.ResponseWriter, r *http.Request, status int, code string, details ...transport.FieldError) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteError(h.Responder, w, r, locales.Catalog(), status, code, nil, details...)
}

func (h Handlers) writeRateLimited(w http.ResponseWriter, r *http.Request, retryAfter int) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "operations.rate_limited", nil)
}

func (h Handlers) writeStoreErr(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, api.ErrInvalidInput):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "operations.invalid_input")
	case errors.Is(err, api.ErrPlacementNotFound):
		h.writeErr(w, r, http.StatusNotFound, "operations.placement_not_found")
	case errors.Is(err, api.ErrContestNotFound):
		h.writeErr(w, r, http.StatusNotFound, "operations.contest_not_found")
	case errors.Is(err, api.ErrContestSlugTaken):
		h.writeErr(w, r, http.StatusConflict, "operations.contest_slug_taken")
	case errors.Is(err, api.ErrContestNotOpen):
		h.writeErr(w, r, http.StatusConflict, "operations.contest_not_open")
	case errors.Is(err, api.ErrContestInvalidStatus):
		h.writeErr(w, r, http.StatusConflict, "operations.contest_invalid_status")
	case errors.Is(err, api.ErrContestEntryLimit):
		h.writeErr(w, r, http.StatusConflict, "operations.contest_entry_limit_exceeded")
	case errors.Is(err, api.ErrContestEntryExists):
		h.writeErr(w, r, http.StatusConflict, "operations.contest_entry_exists")
	case errors.Is(err, api.ErrContestEntryNotFound):
		h.writeErr(w, r, http.StatusNotFound, "operations.contest_entry_not_found")
	case errors.Is(err, api.ErrDocNotFound):
		h.writeErr(w, r, http.StatusNotFound, "operations.doc_not_found")
	case errors.Is(err, api.ErrDocSlugTaken):
		h.writeErr(w, r, http.StatusConflict, "operations.doc_slug_taken")
	case errors.Is(err, api.ErrTicketNotFound):
		h.writeErr(w, r, http.StatusNotFound, "operations.ticket_not_found")
	case errors.Is(err, api.ErrTicketForbidden):
		h.writeErr(w, r, http.StatusForbidden, "operations.ticket_forbidden")
	case errors.Is(err, api.ErrTicketClosed):
		h.writeErr(w, r, http.StatusConflict, "operations.ticket_closed")
	case errors.Is(err, api.ErrSupportDailyLimit):
		h.writeErr(w, r, http.StatusTooManyRequests, "operations.support_daily_limit_exceeded")
	case errors.Is(err, api.ErrIncidentNotFound):
		h.writeErr(w, r, http.StatusNotFound, "operations.incident_not_found")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
	}
}

func (h Handlers) serveCachedETag(w http.ResponseWriter, r *http.Request, ttlSeconds int, payload any, meta *transport.Meta) {
	etagTarget := struct {
		Data any             `json:"data"`
		Meta *transport.Meta `json:"meta,omitempty"`
	}{Data: payload, Meta: meta}
	canonical, err := json.Marshal(etagTarget)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	etag := domain.StrongETag(canonical)
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", fmt.Sprintf("public, max-age=%d", ttlSeconds))
	if domain.IfNoneMatchMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	if meta != nil {
		h.Responder.OK(w, r, payload, meta)
		return
	}
	h.Responder.OK(w, r, payload)
}

func (h Handlers) purgePlacementsCache() {
	if h.placementsCache != nil {
		h.placementsCache.Purge()
	}
}

func (h Handlers) purgeEditorialCache() {
	if h.editorialCache != nil {
		h.editorialCache.Purge()
	}
}

func (h Handlers) purgeStatusCache() {
	if h.statusCache != nil {
		h.statusCache.Purge()
	}
}

func pageMeta(page, pageSize int, total int64) *transport.Meta {
	return &transport.Meta{
		Page: &transport.PageMeta{
			Page:     page,
			PageSize: pageSize,
			Total:    total,
			HasMore:  int64(page*pageSize) < total,
		},
	}
}
