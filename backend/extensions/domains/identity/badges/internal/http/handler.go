package httpapi

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/badges/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/badges/internal/locales"
)

var (
	auditApproveApplication = audit.Define("badges.application.approve")
	auditRejectApplication  = audit.Define("badges.application.reject")
	auditGrantBadge         = audit.Define("badges.grant")
	auditRevokeBadge        = audit.Define("badges.revoke")
)

const (
	permVerificationsRead  = "admin.verifications.read"
	permVerificationsWrite = "admin.verifications.write"

	maxTitleRunes        = 100
	maxCategoryRunes     = 64
	maxEvidenceNoteRunes = 2000
	maxEvidenceAssets    = 10
	maxAssetKeyLength    = 512
	maxReviewNoteRunes   = 1000
)

// AccountSummary structurally matches accounts.directory@1.
type AccountSummary = domain.AccountSummary

// AccountDirectory structurally matches accounts.directory@1.
type AccountDirectory interface {
	ByAccountID(ctx context.Context, accountID string) (AccountSummary, bool, error)
	ByUID(ctx context.Context, uid int64) (AccountSummary, bool, error)
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]AccountSummary, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]AccountSummary, error)
}

// Guard structurally matches sessionguard.decisions@1.
type Guard interface {
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

// Handlers binds the HTTP transport routes owned by domains.badges.
type Handlers struct {
	Store     api.Store
	Accounts  AccountDirectory
	Guard     Guard
	Responder transport.Responder
	Audit     audit.Recorder
	Admission admission.Policy
	Clock     clock.Source
}

type verificationLister interface {
	ListVerifications(ctx context.Context, q api.ListVerificationsQuery) ([]api.Verification, int64, error)
}

// Register contributes all official verification routes to the HTTP router.
func (h Handlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		{Method: http.MethodPost, Path: "/api/v1/me/official-verification", Handle: h.Guard.RequireActiveSession(h.submitApplication)},
		{Method: http.MethodGet, Path: "/api/v1/me/official-verification", Handle: h.Guard.RequireSession(h.getMyVerification)},
		{Method: http.MethodGet, Path: "/api/v1/admin/official-verifications", Permission: permVerificationsRead, Handle: h.Guard.RequirePermission(permVerificationsRead, h.adminListVerifications)},
		{Method: http.MethodGet, Path: "/api/v1/admin/official-verifications/applications", Permission: permVerificationsRead, Handle: h.Guard.RequirePermission(permVerificationsRead, h.adminListApplications)},
		{Method: http.MethodPost, Path: "/api/v1/admin/official-verifications/applications/{applicationId}/approve", Permission: permVerificationsWrite, Handle: h.Guard.RequirePermission(permVerificationsWrite, h.adminApproveApplication)},
		{Method: http.MethodPost, Path: "/api/v1/admin/official-verifications/applications/{applicationId}/reject", Permission: permVerificationsWrite, Handle: h.Guard.RequirePermission(permVerificationsWrite, h.adminRejectApplication)},
		{Method: http.MethodPut, Path: "/api/v1/admin/users/{uid}/official-verification", Permission: permVerificationsWrite, Handle: h.Guard.RequirePermission(permVerificationsWrite, h.adminGrant)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/users/{uid}/official-verification", Permission: permVerificationsWrite, Handle: h.Guard.RequirePermission(permVerificationsWrite, h.adminRevoke)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "badges"
		rt.OperationName = rt.ID
		if err := routes.AddRoute(rt); err != nil {
			return err
		}
	}
	return nil
}

func (h Handlers) writeErr(w http.ResponseWriter, r *http.Request, status int, code string, details ...transport.FieldError) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteError(h.Responder, w, r, locales.Catalog(), status, code, nil, details...)
}

func (h Handlers) writeRateLimited(w http.ResponseWriter, r *http.Request, retryAfter int) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "badges.rate_limited", nil)
}

func (h Handlers) submitApplication(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	var req SubmitApplicationRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	tier := strings.TrimSpace(req.Tier)
	if !api.ValidTier(tier) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "badges.invalid_tier")
		return
	}
	title := strings.TrimSpace(req.Title)
	if title == "" || utf8.RuneCountInString(title) > maxTitleRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "badges.invalid_title")
		return
	}
	category := strings.TrimSpace(req.Category)
	if utf8.RuneCountInString(category) > maxCategoryRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "badges.invalid_category")
		return
	}
	evidence := strings.TrimSpace(req.EvidenceNote)
	if evidence == "" || utf8.RuneCountInString(evidence) > maxEvidenceNoteRunes || len(req.EvidenceAssetKeys) > maxEvidenceAssets {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "badges.invalid_evidence")
		return
	}
	keys := make([]string, 0, len(req.EvidenceAssetKeys))
	for _, k := range req.EvidenceAssetKeys {
		trimmed := strings.TrimSpace(k)
		if trimmed == "" || len(trimmed) > maxAssetKeyLength {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "badges.invalid_evidence")
			return
		}
		keys = append(keys, trimmed)
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "badges.service_unavailable")
		return
	}
	app, err := h.Store.SubmitApplication(r.Context(), api.SubmitApplicationInput{
		AccountID:         p.AccountID,
		UID:               p.UID,
		Tier:              tier,
		Title:             title,
		Category:          category,
		EvidenceNote:      evidence,
		EvidenceAssetKeys: keys,
	})
	if errors.Is(err, api.ErrPendingApplicationExists) {
		h.writeErr(w, r, http.StatusConflict, "badges.pending_application_exists")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "badges.service_unavailable")
		return
	}
	h.Responder.Created(w, r, toApplicationData(app))
}

func (h Handlers) getMyVerification(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "badges.service_unavailable")
		return
	}
	active, apps, err := h.Store.GetMe(r.Context(), p.AccountID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "badges.service_unavailable")
		return
	}
	out := MyVerificationData{
		Applications: make([]ApplicationData, 0, len(apps)),
	}
	if active != nil {
		v := toVerificationData(*active)
		out.Active = &v
	}
	for _, a := range apps {
		out.Applications = append(out.Applications, toApplicationData(a))
	}
	h.Responder.OK(w, r, out)
}

func (h Handlers) adminListVerifications(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	q := r.URL.Query()
	tier := strings.TrimSpace(q.Get("tier"))
	if tier != "" && !api.ValidTier(tier) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "badges.invalid_tier")
		return
	}
	var uid int64
	if rawUID := strings.TrimSpace(q.Get("uid")); rawUID != "" {
		v, err := strconv.ParseInt(rawUID, 10, 64)
		if err != nil || v <= 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "badges.invalid_uid")
			return
		}
		uid = v
	}
	pg, errs := transport.ParseOffsetPage(q, 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "badges.invalid_pagination", errs...)
		return
	}
	lister, ok := h.Store.(verificationLister)
	if !ok {
		h.writeErr(w, r, http.StatusServiceUnavailable, "badges.service_unavailable")
		return
	}
	rows, total, err := lister.ListVerifications(r.Context(), api.ListVerificationsQuery{
		Tier:     tier,
		UID:      uid,
		Query:    strings.TrimSpace(q.Get("q")),
		Page:     pg.Page,
		PageSize: pg.PageSize,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "badges.service_unavailable")
		return
	}
	items := make([]VerificationData, 0, len(rows))
	for _, row := range rows {
		items = append(items, toVerificationData(row))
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

func (h Handlers) adminListApplications(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	q := r.URL.Query()
	status := strings.TrimSpace(q.Get("status"))
	if status != "" && !api.ValidStatus(status) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "badges.invalid_status")
		return
	}
	tier := strings.TrimSpace(q.Get("tier"))
	if tier != "" && !api.ValidTier(tier) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "badges.invalid_tier")
		return
	}
	var uid int64
	if rawUID := strings.TrimSpace(q.Get("uid")); rawUID != "" {
		v, err := strconv.ParseInt(rawUID, 10, 64)
		if err != nil || v <= 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "badges.invalid_uid")
			return
		}
		uid = v
	}
	pg, errs := transport.ParseOffsetPage(q, 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "badges.invalid_pagination", errs...)
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "badges.service_unavailable")
		return
	}
	rows, total, err := h.Store.ListApplications(r.Context(), api.ListApplicationsQuery{
		Status:   status,
		Tier:     tier,
		UID:      uid,
		Query:    strings.TrimSpace(q.Get("q")),
		Page:     pg.Page,
		PageSize: pg.PageSize,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "badges.service_unavailable")
		return
	}
	items := make([]ApplicationData, 0, len(rows))
	for _, row := range rows {
		items = append(items, toApplicationData(row))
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

func (h Handlers) adminApproveApplication(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	appID := strings.TrimSpace(r.PathValue("applicationId"))
	if appID == "" || len(appID) > 128 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "badges.invalid_application_id")
		return
	}
	var req ApproveApplicationRequest
	if r.Body != nil && r.ContentLength != 0 {
		if !h.Responder.Decode(w, r, &req) {
			return
		}
	}
	reviewNote := strings.TrimSpace(req.ReviewNote)
	if utf8.RuneCountInString(reviewNote) > maxReviewNoteRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "badges.invalid_review_note")
		return
	}
	nowMillis := clock.Now(h.Clock).UnixMilli()
	if req.ExpiresAt.Value > 0 && req.ExpiresAt.Value <= nowMillis {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "badges.invalid_expires_at")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "badges.service_unavailable")
		return
	}
	app, verif, err := h.Store.ApproveApplication(r.Context(), appID, api.ReviewDecisionInput{
		ReviewerAccountID: p.AccountID,
		ReviewNote:        reviewNote,
		ExpiresAt:         req.ExpiresAt.Value,
	})
	event := audit.Event{
		Action:  auditApproveApplication,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("verification_application", appID),
		Outcome: audit.Succeeded,
	}
	switch {
	case errors.Is(err, api.ErrNotFound):
		event.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit emitter isolates recording failures from HTTP responses.
		h.writeErr(w, r, http.StatusNotFound, "badges.application_not_found")
		return
	case errors.Is(err, api.ErrApplicationNotPending):
		event.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit emitter isolates recording failures from HTTP responses.
		h.writeErr(w, r, http.StatusConflict, "badges.application_not_pending")
		return
	case err != nil:
		event.Outcome = audit.WriteFailure(err)
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit emitter isolates recording failures from HTTP responses.
		h.writeErr(w, r, http.StatusServiceUnavailable, "badges.service_unavailable")
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, event) // Audit emitter isolates recording failures from HTTP responses.
	h.Responder.OK(w, r, ApprovalResultData{
		Application:  toApplicationData(app),
		Verification: toVerificationData(verif),
	})
}

func (h Handlers) adminRejectApplication(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	appID := strings.TrimSpace(r.PathValue("applicationId"))
	if appID == "" || len(appID) > 128 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "badges.invalid_application_id")
		return
	}
	var req RejectApplicationRequest
	if r.Body != nil && r.ContentLength != 0 {
		if !h.Responder.Decode(w, r, &req) {
			return
		}
	}
	reviewNote := strings.TrimSpace(req.ReviewNote)
	if utf8.RuneCountInString(reviewNote) > maxReviewNoteRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "badges.invalid_review_note")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "badges.service_unavailable")
		return
	}
	app, err := h.Store.RejectApplication(r.Context(), appID, api.ReviewDecisionInput{
		ReviewerAccountID: p.AccountID,
		ReviewNote:        reviewNote,
	})
	event := audit.Event{
		Action:  auditRejectApplication,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("verification_application", appID),
		Outcome: audit.Succeeded,
	}
	switch {
	case errors.Is(err, api.ErrNotFound):
		event.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit emitter isolates recording failures from HTTP responses.
		h.writeErr(w, r, http.StatusNotFound, "badges.application_not_found")
		return
	case errors.Is(err, api.ErrApplicationNotPending):
		event.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit emitter isolates recording failures from HTTP responses.
		h.writeErr(w, r, http.StatusConflict, "badges.application_not_pending")
		return
	case err != nil:
		event.Outcome = audit.WriteFailure(err)
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit emitter isolates recording failures from HTTP responses.
		h.writeErr(w, r, http.StatusServiceUnavailable, "badges.service_unavailable")
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, event) // Audit emitter isolates recording failures from HTTP responses.
	h.Responder.OK(w, r, toApplicationData(app))
}

func (h Handlers) adminGrant(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	uid, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("uid")), 10, 64)
	if err != nil || uid <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "badges.invalid_uid")
		return
	}
	var req GrantVerificationRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	tier := strings.TrimSpace(req.Tier)
	if !api.ValidTier(tier) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "badges.invalid_tier")
		return
	}
	title := strings.TrimSpace(req.Title)
	if title == "" || utf8.RuneCountInString(title) > maxTitleRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "badges.invalid_title")
		return
	}
	category := strings.TrimSpace(req.Category)
	if utf8.RuneCountInString(category) > maxCategoryRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "badges.invalid_category")
		return
	}
	nowMillis := clock.Now(h.Clock).UnixMilli()
	if req.ExpiresAt.Value > 0 && req.ExpiresAt.Value <= nowMillis {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "badges.invalid_expires_at")
		return
	}
	if h.Accounts == nil || h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "badges.service_unavailable")
		return
	}
	acc, found, err := h.Accounts.ByUID(r.Context(), uid)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "badges.service_unavailable")
		return
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "badges.user_not_found")
		return
	}
	verif, err := h.Store.Grant(r.Context(), api.GrantInput{
		AccountID: acc.AccountID,
		UID:       acc.UID,
		Tier:      tier,
		Title:     title,
		Category:  category,
		GrantedBy: p.AccountID,
		ExpiresAt: req.ExpiresAt.Value,
	})
	event := audit.Event{
		Action:  auditGrantBadge,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("account", acc.AccountID),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		event.Outcome = audit.WriteFailure(err)
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit emitter isolates recording failures from HTTP responses.
		h.writeErr(w, r, http.StatusServiceUnavailable, "badges.service_unavailable")
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, event) // Audit emitter isolates recording failures from HTTP responses.
	h.Responder.OK(w, r, toVerificationData(verif))
}

func (h Handlers) adminRevoke(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	uid, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("uid")), 10, 64)
	if err != nil || uid <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "badges.invalid_uid")
		return
	}
	if h.Accounts == nil || h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "badges.service_unavailable")
		return
	}
	acc, found, err := h.Accounts.ByUID(r.Context(), uid)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "badges.service_unavailable")
		return
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "badges.user_not_found")
		return
	}
	deleted, err := h.Store.Revoke(r.Context(), acc.AccountID)
	event := audit.Event{
		Action:  auditRevokeBadge,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("account", acc.AccountID),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		event.Outcome = audit.WriteFailure(err)
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit emitter isolates recording failures from HTTP responses.
		h.writeErr(w, r, http.StatusServiceUnavailable, "badges.service_unavailable")
		return
	}
	if !deleted {
		event.Outcome = audit.Unchanged
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit emitter isolates recording failures from HTTP responses.
		h.writeErr(w, r, http.StatusNotFound, "badges.verification_not_found")
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, event) // Audit emitter isolates recording failures from HTTP responses.
	h.Responder.NoContent(w, r)
}
