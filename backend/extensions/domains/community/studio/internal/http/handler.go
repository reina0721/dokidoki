// Package httpapi implements the HTTP transport handlers for domains.studio.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/internal/locales"
)

const (
	defaultWatermarkMaxBytes = 5 * 1024 * 1024
	hardWatermarkMaxBytes    = 10 * 1024 * 1024
)

// Guard structurally matches sessionguard.decisions@1.
type Guard interface {
	Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

// ResolvedVideo structurally matches videos.resolver@1 without importing videos/api.
type ResolvedVideo = domain.ResolvedVideo

// VideoResolver structurally matches videos.resolver@1.
type VideoResolver interface {
	Resolve(ctx context.Context, ref string) (ResolvedVideo, bool, error)
}

// VideoStudioPort structurally matches videos.studio@1 without importing videos/api.
type VideoStudioPort interface {
	ReplaceStreamSource(ctx context.Context, videoUUID string, parts []api.PartSource, now int64) (videoID int64, err error)
	BatchUpdate(ctx context.Context, authorAccountID string, videoUUIDs []string, patch api.BatchVideoPatch, now int64) (updatedCount int, err error)
}

// DirectUploadGrant structurally matches assets.purpose-upload@1.
type DirectUploadGrant = domain.DirectUploadGrant

// PurposeUploadSigner structurally matches assets.purpose-upload@1.
type PurposeUploadSigner interface {
	SignDirectUpload(ctx context.Context, owner, purpose, contentType string, maxBytes int64) (DirectUploadGrant, error)
}

// Handlers binds all HTTP endpoints owned by domains.studio.
type Handlers struct {
	Store         api.Store
	VideoResolver VideoResolver
	VideoStudio   VideoStudioPort
	PurposeUpload PurposeUploadSigner
	Objects       objectstore.Store
	Jobs          jobs.Enqueuer
	RuntimeCfg    runtimecfg.Reader
	Guard         Guard
	Responder     transport.Responder
	Audit         audit.Recorder
	Admission     admission.Policy
	Clock         clock.Source
}

// Register contributes all HTTP endpoints owned by domains.studio.
func (h Handlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		// 1. Cross-Genre Drafts & Versions
		{Method: http.MethodGet, Path: "/api/v1/studio/drafts", Handle: h.Guard.RequireSession(h.listDrafts)},
		{Method: http.MethodPost, Path: "/api/v1/studio/drafts", Handle: h.Guard.RequireActiveSession(h.createDraft)},
		{Method: http.MethodGet, Path: "/api/v1/studio/drafts/{draftId}", Handle: h.Guard.RequireSession(h.getDraft)},
		{Method: http.MethodPut, Path: "/api/v1/studio/drafts/{draftId}", Handle: h.Guard.RequireActiveSession(h.updateDraft)},
		{Method: http.MethodDelete, Path: "/api/v1/studio/drafts/{draftId}", Handle: h.Guard.RequireSession(h.deleteDraft)},
		{Method: http.MethodGet, Path: "/api/v1/studio/drafts/{draftId}/versions", Handle: h.Guard.RequireSession(h.listDraftVersions)},
		{Method: http.MethodPost, Path: "/api/v1/studio/drafts/{draftId}/rollback", Handle: h.Guard.RequireActiveSession(h.rollbackDraft)},

		// 2. Scheduled Publishing
		{Method: http.MethodGet, Path: "/api/v1/studio/schedules", Handle: h.Guard.RequireSession(h.listSchedules)},
		{Method: http.MethodPost, Path: "/api/v1/studio/schedules", Handle: h.Guard.RequireActiveSession(h.createSchedule)},
		{Method: http.MethodPatch, Path: "/api/v1/studio/schedules/{scheduleId}", Handle: h.Guard.RequireActiveSession(h.updateSchedule)},
		{Method: http.MethodDelete, Path: "/api/v1/studio/schedules/{scheduleId}", Handle: h.Guard.RequireSession(h.deleteSchedule)},

		// 3. Lossless Video Source Replacement
		{Method: http.MethodPost, Path: "/api/v1/studio/videos/{videoRef}/source-replacements", Handle: h.Guard.RequireActiveSession(h.createSourceReplacement)},
		{Method: http.MethodGet, Path: "/api/v1/studio/videos/{videoRef}/source-replacements", Handle: h.Guard.RequireSession(h.listVideoSourceReplacements)},
		{Method: http.MethodGet, Path: "/api/v1/admin/studio/source-replacements", Permission: "admin.videos.moderate", Handle: h.Guard.RequirePermission("admin.videos.moderate", h.adminListSourceReplacements)},
		{Method: http.MethodPost, Path: "/api/v1/admin/studio/source-replacements/{replacementId}/approve", Permission: "admin.videos.moderate", Handle: h.Guard.RequirePermission("admin.videos.moderate", h.adminApproveSourceReplacement)},
		{Method: http.MethodPost, Path: "/api/v1/admin/studio/source-replacements/{replacementId}/reject", Permission: "admin.videos.moderate", Handle: h.Guard.RequirePermission("admin.videos.moderate", h.adminRejectSourceReplacement)},

		// 4. A/B Cover Experiments & Watermark Template
		{Method: http.MethodPost, Path: "/api/v1/studio/works/{kind}/{ref}/cover-experiments", Handle: h.Guard.RequireActiveSession(h.createCoverExperiment)},
		{Method: http.MethodGet, Path: "/api/v1/studio/works/{kind}/{ref}/cover-experiments", Handle: h.Guard.RequireSession(h.listCoverExperiments)},
		{Method: http.MethodDelete, Path: "/api/v1/studio/works/{kind}/{ref}/cover-experiments", Handle: h.Guard.RequireSession(h.deleteCoverExperiments)},
		{Method: http.MethodPost, Path: "/api/v1/studio/cover-experiments/{experimentId}/assign", Handle: h.Guard.Optional(h.assignCoverExperiment)},
		{Method: http.MethodPost, Path: "/api/v1/studio/cover-experiments/{experimentId}/click", Handle: h.Guard.Optional(h.clickCoverExperiment)},
		{Method: http.MethodPost, Path: "/api/v1/studio/cover-experiments/{experimentId}/conclude", Handle: h.Guard.RequireActiveSession(h.concludeCoverExperiment)},
		{Method: http.MethodGet, Path: "/api/v1/studio/watermark-template", Handle: h.Guard.RequireSession(h.getWatermarkTemplate)},
		{Method: http.MethodPut, Path: "/api/v1/studio/watermark-template", Handle: h.Guard.RequireActiveSession(h.putWatermarkTemplate)},
		{Method: http.MethodPost, Path: "/api/v1/studio/watermark-upload-sessions", Handle: h.Guard.RequireActiveSession(h.createWatermarkUploadSession)},

		// 5. Batch Manuscript Operations
		{Method: http.MethodPost, Path: "/api/v1/studio/works/batch", Handle: h.Guard.RequireActiveSession(h.batchUpdateWorks)},

		// 6. Cross-Work Interaction Inbox & Creator Blocked Words
		{Method: http.MethodGet, Path: "/api/v1/studio/interactions", Handle: h.Guard.RequireSession(h.listInteractions)},
		{Method: http.MethodPost, Path: "/api/v1/studio/interactions/batch-moderate", Handle: h.Guard.RequireActiveSession(h.batchModerateInteractions)},
		{Method: http.MethodGet, Path: "/api/v1/studio/blocked-words", Handle: h.Guard.RequireSession(h.getBlockedWords)},
		{Method: http.MethodPut, Path: "/api/v1/studio/blocked-words", Handle: h.Guard.RequireActiveSession(h.putBlockedWords)},

		// 7, 8, 9, 10. Analytics, Funnel, Audience & Report Exports
		{Method: http.MethodGet, Path: "/api/v1/studio/analytics/overview", Handle: h.Guard.RequireSession(h.getAnalyticsOverview)},
		{Method: http.MethodPost, Path: "/api/v1/studio/analytics/events", Handle: h.Guard.RequireActiveSession(h.ingestAnalyticsEvents)},
		{Method: http.MethodGet, Path: "/api/v1/studio/analytics/works/{kind}/{ref}/funnel", Handle: h.Guard.RequireSession(h.getWorkFunnel)},
		{Method: http.MethodPost, Path: "/api/v1/studio/analytics/works/{kind}/{ref}/telemetry", Handle: h.Guard.Optional(h.recordWorkTelemetry)},
		{Method: http.MethodGet, Path: "/api/v1/studio/analytics/audience", Handle: h.Guard.RequireSession(h.getAudienceDemographics)},
		{Method: http.MethodPost, Path: "/api/v1/studio/analytics/exports", Handle: h.Guard.RequireActiveSession(h.createReportExport)},
		{Method: http.MethodGet, Path: "/api/v1/studio/analytics/exports", Handle: h.Guard.RequireSession(h.listReportExports)},
		{Method: http.MethodGet, Path: "/api/v1/studio/analytics/exports/{exportId}", Handle: h.Guard.RequireSession(h.getReportExport)},

		// 11. Copyright, Perceptual Fingerprints & DMCA Claims
		{Method: http.MethodGet, Path: "/api/v1/studio/works/{kind}/{ref}/copyright", Handle: h.Guard.Optional(h.getCopyrightDeclaration)},
		{Method: http.MethodPut, Path: "/api/v1/studio/works/{kind}/{ref}/copyright", Handle: h.Guard.RequireActiveSession(h.putCopyrightDeclaration)},
		{Method: http.MethodPost, Path: "/api/v1/studio/fingerprints/check", Handle: h.Guard.RequireActiveSession(h.checkFingerprint)},
		{Method: http.MethodGet, Path: "/api/v1/studio/copyright/alerts", Handle: h.Guard.RequireSession(h.listCollisionAlerts)},
		{Method: http.MethodPost, Path: "/api/v1/copyright/claims", Handle: h.Guard.RequireActiveSession(h.createDMCAClaim)},
		{Method: http.MethodGet, Path: "/api/v1/me/copyright/claims", Handle: h.Guard.RequireSession(h.listMyDMCAClaims)},
		{Method: http.MethodGet, Path: "/api/v1/admin/copyright/claims", Permission: "admin.copyright.moderate", Handle: h.Guard.RequirePermission("admin.copyright.moderate", h.adminListDMCAClaims)},
		{Method: http.MethodPost, Path: "/api/v1/admin/copyright/claims/{claimId}/resolve", Permission: "admin.copyright.moderate", Handle: h.Guard.RequirePermission("admin.copyright.moderate", h.adminResolveDMCAClaim)},
		{Method: http.MethodGet, Path: "/api/v1/admin/copyright/alerts", Permission: "admin.copyright.moderate", Handle: h.Guard.RequirePermission("admin.copyright.moderate", h.adminListCollisionAlerts)},
		{Method: http.MethodPatch, Path: "/api/v1/admin/copyright/alerts/{alertId}", Permission: "admin.copyright.moderate", Handle: h.Guard.RequirePermission("admin.copyright.moderate", h.adminUpdateCollisionAlert)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "studio"
		rt.OperationName = rt.ID
		if err := routes.AddRoute(rt); err != nil {
			return err
		}
	}
	return nil
}

func (h Handlers) settings(ctx context.Context) config.Settings {
	return config.Load(ctx, h.RuntimeCfg)
}

func (h Handlers) nowMillis() int64 {
	return clock.Now(h.Clock).UnixMilli()
}

func (h Handlers) writeErr(w http.ResponseWriter, r *http.Request, status int, code string, details ...transport.FieldError) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteError(h.Responder, w, r, locales.Catalog(), status, code, nil, details...)
}

func (h Handlers) writeRateLimited(w http.ResponseWriter, r *http.Request, retryAfter int) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "studio.rate_limited", nil)
}

func (h Handlers) admitWrite(w http.ResponseWriter, r *http.Request, subject string) (func(), bool) {
	release, allowed, retrySec := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(subject))
	if !allowed {
		h.writeRateLimited(w, r, retrySec)
		return nil, false
	}
	return release, true
}

func (h Handlers) writeStoreErr(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "studio.not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "studio.forbidden")
	case errors.Is(err, api.ErrInvalidInput):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_input")
	case errors.Is(err, api.ErrInvalidState):
		h.writeErr(w, r, http.StatusConflict, "studio.invalid_state")
	case errors.Is(err, api.ErrLimitExceeded):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.limit_exceeded")
	case errors.Is(err, api.ErrConflict):
		h.writeErr(w, r, http.StatusConflict, "studio.conflict")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "studio.service_unavailable")
	}
}

func decodeOptionalBody(h Handlers, w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Body == nil || r.ContentLength == 0 {
		return true
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		h.writeErr(w, r, http.StatusBadRequest, "studio.invalid_input")
		return false
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return true
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		h.writeErr(w, r, http.StatusBadRequest, "studio.invalid_input")
		return false
	}
	return true
}

func parseTimestampMillis(raw string) (int64, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, false
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.UTC().UnixMilli(), true
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t.UTC().UnixMilli(), true
	}
	if ms, err := strconv.ParseInt(s, 10, 64); err == nil && ms > 0 {
		return ms, true
	}
	return 0, false
}

func truncateToMinuteMillis(ms int64) int64 {
	return (ms / 60000) * 60000
}
