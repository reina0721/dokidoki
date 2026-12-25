// Package httpapi implements the HTTP transport handlers for domains.riskcontrol.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/internal/locales"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/internal/signal"
)

const (
	maxEventsBatchSize = 50
	maxActionLen       = 64
	maxReasonLen       = 512
	maxOptionalBodyLen = 1 << 16
)

// Guard structurally matches sessionguard.decisions@1.
type Guard interface {
	Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

// Handlers binds all HTTP endpoints owned by domains.riskcontrol.
type Handlers struct {
	Store         api.Store
	CaptchaEngine api.CaptchaEngine
	AntiFraud     api.AntiFraudService
	RuntimeCfg    runtimecfg.Reader
	Guard         Guard
	Responder     transport.Responder
	Audit         audit.Recorder
	Admission     admission.Policy
	Clock         clock.Source
}

// Register contributes all HTTP routes owned by domains.riskcontrol.
func (h Handlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		{Method: http.MethodPost, Path: "/api/v1/risk/captcha/challenge", Handle: h.Guard.Optional(h.issueCaptchaChallenge)},
		{Method: http.MethodPost, Path: "/api/v1/risk/captcha/verify", Handle: h.Guard.Optional(h.verifyCaptchaToken)},
		{Method: http.MethodPost, Path: "/api/v1/risk/events", Handle: h.Guard.Optional(h.ingestRiskEvents)},
		{Method: http.MethodGet, Path: "/api/v1/admin/risk/incidents", Permission: "admin.risk.read", Handle: h.Guard.RequirePermission("admin.risk.read", h.adminListIncidents)},
		{Method: http.MethodGet, Path: "/api/v1/admin/risk/summary", Permission: "admin.risk.read", Handle: h.Guard.RequirePermission("admin.risk.read", h.adminGetRiskSummary)},
		{Method: http.MethodPost, Path: "/api/v1/admin/risk/incidents/{incidentId}/rollback", Permission: "admin.risk.manage", Handle: h.Guard.RequirePermission("admin.risk.manage", h.adminRollbackIncident)},
		{Method: http.MethodPost, Path: "/api/v1/admin/risk/incidents/{incidentId}/dismiss", Permission: "admin.risk.manage", Handle: h.Guard.RequirePermission("admin.risk.manage", h.adminDismissIncident)},
		{Method: http.MethodGet, Path: "/api/v1/admin/risk/quarantined", Permission: "admin.risk.manage", Handle: h.Guard.RequirePermission("admin.risk.manage", h.adminListQuarantined)},
		{Method: http.MethodPost, Path: "/api/v1/admin/risk/quarantined", Permission: "admin.risk.manage", Handle: h.Guard.RequirePermission("admin.risk.manage", h.adminCreateQuarantined)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/risk/quarantined/{actorKey}", Permission: "admin.risk.manage", Handle: h.Guard.RequirePermission("admin.risk.manage", h.adminReleaseQuarantined)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "riskcontrol"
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
	return clock.Now(h.Clock).UTC().UnixMilli()
}

func (h Handlers) writeErr(w http.ResponseWriter, r *http.Request, status int, code string, details ...transport.FieldError) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteError(h.Responder, w, r, locales.Catalog(), status, code, nil, details...)
}

func (h Handlers) writeRateLimited(w http.ResponseWriter, r *http.Request, retryAfter int) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "riskcontrol.rate_limited", nil)
}

func (h Handlers) admitWrite(w http.ResponseWriter, r *http.Request, principal *access.Principal) (func(), bool) {
	var subject admission.Subject
	if principal != nil && strings.TrimSpace(principal.AccountID) != "" {
		subject = admission.VerifiedUUID(principal.AccountID)
	}
	release, allowed, retrySec := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, subject)
	if !allowed {
		h.writeRateLimited(w, r, retrySec)
		return nil, false
	}
	return release, true
}

func (h Handlers) writeDomainErr(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "riskcontrol.not_found")
	case errors.Is(err, api.ErrInvalidInput):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "riskcontrol.invalid_input")
	case errors.Is(err, api.ErrInvalidState):
		h.writeErr(w, r, http.StatusConflict, "riskcontrol.invalid_state")
	case errors.Is(err, api.ErrConflict):
		h.writeErr(w, r, http.StatusConflict, "riskcontrol.conflict")
	case errors.Is(err, api.ErrRollbackHookMissing):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "riskcontrol.rollback_hook_missing")
	case errors.Is(err, api.ErrCaptchaUnavailable):
		h.writeErr(w, r, http.StatusServiceUnavailable, "riskcontrol.captcha_unavailable")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "riskcontrol.service_unavailable")
	}
}

func (h Handlers) issueCaptchaChallenge(w http.ResponseWriter, r *http.Request, p *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	peer := extractRemotePeer(r)
	release, ok := h.admitWrite(w, r, p)
	if !ok {
		return
	}
	defer release()

	if h.CaptchaEngine == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "riskcontrol.captcha_unavailable")
		return
	}
	var in CaptchaChallengeRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	action := strings.TrimSpace(in.Action)
	if action == "" || len(action) > maxActionLen {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "riskcontrol.invalid_input")
		return
	}
	accountID := principalAccountID(p)
	grant, err := h.CaptchaEngine.IssueChallenge(r.Context(), action, peer, accountID)
	if err != nil {
		h.writeDomainErr(w, r, err)
		return
	}
	reasons := grant.Reasons
	if reasons == nil {
		reasons = []string{}
	}
	h.Responder.OK(w, r, CaptchaChallengeDTO{
		Action:      grant.Action,
		Required:    grant.Required,
		RiskScore:   grant.RiskScore,
		Reasons:     reasons,
		Nonce:       grant.Nonce,
		ExpiresAt:   formatMillis(grant.ExpiresAt),
		ExpiresUnix: grant.ExpiresUnix,
		TTLSeconds:  grant.TTLSeconds,
	})
}

func (h Handlers) verifyCaptchaToken(w http.ResponseWriter, r *http.Request, p *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	peer := extractRemotePeer(r)
	release, ok := h.admitWrite(w, r, p)
	if !ok {
		return
	}
	defer release()

	if h.CaptchaEngine == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "riskcontrol.captcha_unavailable")
		return
	}
	var in CaptchaVerifyRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	token := strings.TrimSpace(in.Token)
	action := strings.TrimSpace(in.Action)
	if token == "" || len(action) > maxActionLen {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "riskcontrol.invalid_input")
		return
	}
	outcome, err := h.CaptchaEngine.VerifyToken(r.Context(), action, peer, principalAccountID(p), token, strings.TrimSpace(in.Nonce))
	if err != nil {
		h.writeDomainErr(w, r, err)
		return
	}
	if !outcome.Verified {
		h.writeErr(w, r, http.StatusForbidden, "riskcontrol.captcha_verification_failed")
		return
	}
	h.Responder.OK(w, r, CaptchaVerifyDTO{
		Verified:   true,
		Action:     outcome.Action,
		Provider:   outcome.Provider,
		Score:      outcome.Score,
		PassTicket: outcome.PassTicket,
		ExpiresAt:  formatMillis(outcome.ExpiresAt),
		TTLSeconds: outcome.TTLSeconds,
	})
}

func (h Handlers) ingestRiskEvents(w http.ResponseWriter, r *http.Request, p *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	peer := extractRemotePeer(r)
	release, ok := h.admitWrite(w, r, p)
	if !ok {
		return
	}
	defer release()

	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "riskcontrol.service_unavailable")
		return
	}
	var in IngestEventsRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	rawEvents := in.Events
	if len(rawEvents) == 0 && strings.TrimSpace(in.Kind) != "" {
		rawEvents = []TelemetryEventInput{{
			Kind:       in.Kind,
			TargetKind: in.TargetKind,
			TargetID:   in.TargetID,
			SessionID:  in.SessionID,
			UserAgent:  in.UserAgent,
			OccurredAt: in.OccurredAt,
		}}
	}
	if len(rawEvents) == 0 || len(rawEvents) > maxEventsBatchSize {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "riskcontrol.invalid_input")
		return
	}

	cfg := h.settings(r.Context())
	nowMillis := h.nowMillis()
	retentionMillis := int64(cfg.TelemetryRetentionDays) * 24 * int64(time.Hour/time.Millisecond)
	accountID := principalAccountID(p)
	prefix := signal.PeerPrefix(peer)
	reqUA := signal.CleanUserAgent(r.UserAgent())

	events := make([]api.TelemetryEvent, 0, len(rawEvents))
	for _, item := range rawEvents {
		kind, valid := api.NormalizeEventKind(item.Kind)
		if !valid {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "riskcontrol.invalid_input")
			return
		}
		ua := reqUA
		if ua == "" {
			ua = signal.CleanUserAgent(item.UserAgent)
		}
		occurredAt := nowMillis
		if strings.TrimSpace(item.OccurredAt) != "" {
			parsed, parsedOK := parseTimestampMillis(item.OccurredAt)
			if !parsedOK {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "riskcontrol.invalid_input")
				return
			}
			occurredAt = parsed
		}
		events = append(events, api.TelemetryEvent{
			Kind:           kind,
			TargetKind:     strings.ToLower(strings.TrimSpace(item.TargetKind)),
			TargetID:       strings.TrimSpace(item.TargetID),
			ActorAccountID: accountID,
			RemotePeer:     peer,
			PeerPrefix:     prefix,
			UserAgent:      ua,
			UAFingerprint:  signal.UAFingerprint(ua),
			SessionID:      strings.TrimSpace(item.SessionID),
			OccurredAt:     occurredAt,
			ExpiresAt:      occurredAt + retentionMillis,
		})
	}

	ids, err := h.Store.InsertTelemetryEvents(r.Context(), events)
	if err != nil {
		h.writeDomainErr(w, r, err)
		return
	}
	if h.CaptchaEngine != nil {
		for _, ev := range events {
			h.CaptchaEngine.RecordVelocity(ev.Kind, ev.RemotePeer, ev.ActorAccountID, ev.OccurredAt)
		}
	}
	if ids == nil {
		ids = []string{}
	}
	h.Responder.Created(w, r, IngestEventsDTO{
		Accepted: len(ids),
		EventIDs: ids,
	})
}

func (h Handlers) adminListIncidents(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "riskcontrol.service_unavailable")
		return
	}
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "riskcontrol.invalid_pagination", errs...)
		return
	}
	var statusFilter string
	if rawStatus := strings.TrimSpace(r.URL.Query().Get("status")); rawStatus != "" {
		norm, ok := api.NormalizeIncidentStatus(rawStatus)
		if !ok {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "riskcontrol.invalid_input")
			return
		}
		statusFilter = norm
	}
	var kindFilter string
	if rawKind := strings.TrimSpace(r.URL.Query().Get("kind")); rawKind != "" {
		norm, ok := api.NormalizeIncidentKind(rawKind)
		if !ok {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "riskcontrol.invalid_input")
			return
		}
		kindFilter = norm
	}

	rows, total, err := h.Store.ListIncidents(r.Context(), api.IncidentFilter{
		Status:   statusFilter,
		Kind:     kindFilter,
		Page:     pg.Page,
		PageSize: pg.PageSize,
	})
	if err != nil {
		h.writeDomainErr(w, r, err)
		return
	}
	items := make([]IncidentDTO, len(rows))
	for i, row := range rows {
		items[i] = toIncidentDTO(row)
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

func (h Handlers) adminRollbackIncident(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.AntiFraud == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "riskcontrol.service_unavailable")
		return
	}
	incidentID := strings.TrimSpace(r.PathValue("incidentId"))
	if incidentID == "" {
		h.writeErr(w, r, http.StatusNotFound, "riskcontrol.not_found")
		return
	}
	var in IncidentActionRequest
	if !decodeOptionalBody(h, w, r, &in) {
		return
	}
	reason := strings.TrimSpace(in.Reason)
	if len(reason) > maxReasonLen {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "riskcontrol.invalid_input")
		return
	}

	outcome, err := h.AntiFraud.RollbackIncident(r.Context(), incidentID, p.AccountID, reason)
	event := audit.Event{
		Action:  audit.Define("riskcontrol.incident.rollback"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("risk_incident", incidentID),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		if outcome.AlreadyRolledBack {
			event.Outcome = audit.Unchanged
		}
		// Audit emission is non-fatal after incident counter rollback commits.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.Responder.OK(w, r, RollbackIncidentDTO{
			Incident:          toIncidentDTO(outcome.Incident),
			Applied:           outcome.Applied,
			AlreadyRolledBack: outcome.AlreadyRolledBack,
		})
	case errors.Is(err, api.ErrNotFound), errors.Is(err, api.ErrInvalidState), errors.Is(err, api.ErrConflict), errors.Is(err, api.ErrRollbackHookMissing):
		event.Outcome = audit.Denied
		// Audit emission is non-fatal for denied rollback attempts.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeDomainErr(w, r, err)
	default:
		event.Outcome = audit.WriteFailure(err)
		// Audit emission is non-fatal on rollback persistence or hook errors.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeDomainErr(w, r, err)
	}
}

func (h Handlers) adminDismissIncident(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.AntiFraud == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "riskcontrol.service_unavailable")
		return
	}
	incidentID := strings.TrimSpace(r.PathValue("incidentId"))
	if incidentID == "" {
		h.writeErr(w, r, http.StatusNotFound, "riskcontrol.not_found")
		return
	}
	var in IncidentActionRequest
	if !decodeOptionalBody(h, w, r, &in) {
		return
	}
	reason := strings.TrimSpace(in.Reason)
	if len(reason) > maxReasonLen {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "riskcontrol.invalid_input")
		return
	}

	dismissed, err := h.AntiFraud.DismissIncident(r.Context(), incidentID, p.AccountID, reason)
	event := audit.Event{
		Action:  audit.Define("riskcontrol.incident.dismiss"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("risk_incident", incidentID),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		// Audit emission is non-fatal after incident dismissal commits.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.Responder.OK(w, r, toIncidentDTO(dismissed))
	case errors.Is(err, api.ErrNotFound), errors.Is(err, api.ErrInvalidState), errors.Is(err, api.ErrConflict):
		event.Outcome = audit.Denied
		// Audit emission is non-fatal for denied incident dismissal attempts.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeDomainErr(w, r, err)
	default:
		event.Outcome = audit.WriteFailure(err)
		// Audit emission is non-fatal on dismissal persistence errors.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeDomainErr(w, r, err)
	}
}

func (h Handlers) adminListQuarantined(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "riskcontrol.service_unavailable")
		return
	}
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "riskcontrol.invalid_pagination", errs...)
		return
	}
	var actorKindFilter string
	if rawKind := strings.TrimSpace(r.URL.Query().Get("actorKind")); rawKind != "" {
		norm, ok := api.NormalizeActorKind(rawKind)
		if !ok {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "riskcontrol.invalid_input")
			return
		}
		actorKindFilter = norm
	}

	rows, total, err := h.Store.ListQuarantinedActors(r.Context(), api.QuarantinedFilter{
		ActorKind: actorKindFilter,
		Page:      pg.Page,
		PageSize:  pg.PageSize,
	})
	if err != nil {
		h.writeDomainErr(w, r, err)
		return
	}
	items := make([]QuarantinedActorDTO, len(rows))
	for i, row := range rows {
		items[i] = toQuarantinedActorDTO(row)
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

type riskSummaryStore interface {
	SummarizeIncidents(ctx context.Context, nowMillis int64) (api.IncidentSummary, error)
}

func (h Handlers) adminGetRiskSummary(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "riskcontrol.service_unavailable")
		return
	}
	now := h.nowMillis()
	if ss, ok := h.Store.(riskSummaryStore); ok {
		sum, err := ss.SummarizeIncidents(r.Context(), now)
		if err != nil {
			h.writeDomainErr(w, r, err)
			return
		}
		h.Responder.OK(w, r, IncidentSummaryDTO{
			TotalIncidents:             sum.TotalIncidents,
			DetectedCount:              sum.DetectedCount,
			RolledBackCount:            sum.RolledBackCount,
			DismissedCount:             sum.DismissedCount,
			TotalEstimatedFakeDelta:    sum.TotalEstimatedFakeDelta,
			DetectedEstimatedFakeDelta: sum.DetectedEstimatedFakeDelta,
			TotalRolledBackDelta:       sum.TotalRolledBackDelta,
			ActiveQuarantinedCount:     sum.ActiveQuarantinedCount,
		})
		return
	}
	rows, total, err := h.Store.ListIncidents(r.Context(), api.IncidentFilter{Page: 1, PageSize: 100})
	if err != nil {
		h.writeDomainErr(w, r, err)
		return
	}
	var dto IncidentSummaryDTO
	dto.TotalIncidents = total
	for _, row := range rows {
		dto.TotalEstimatedFakeDelta += row.EstimatedFakeDelta
		dto.TotalRolledBackDelta += row.RollbackDelta
		switch row.Status {
		case api.IncidentStatusDetected:
			dto.DetectedCount++
			dto.DetectedEstimatedFakeDelta += row.EstimatedFakeDelta
		case api.IncidentStatusRolledBack:
			dto.RolledBackCount++
		case api.IncidentStatusDismissed:
			dto.DismissedCount++
		}
	}
	_, qTotal, _ := h.Store.ListQuarantinedActors(r.Context(), api.QuarantinedFilter{Page: 1, PageSize: 1})
	dto.ActiveQuarantinedCount = qTotal
	h.Responder.OK(w, r, dto)
}

func (h Handlers) adminCreateQuarantined(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "riskcontrol.service_unavailable")
		return
	}
	var in CreateQuarantinedActorRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	kind, ok := api.NormalizeActorKind(in.ActorKind)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "riskcontrol.invalid_input")
		return
	}
	reason := strings.TrimSpace(in.Reason)
	if reason == "" || len(reason) > maxReasonLen || in.DurationSeconds < 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "riskcontrol.invalid_input")
		return
	}
	accountID := strings.TrimSpace(in.AccountID)
	remotePeer := strings.TrimSpace(in.RemotePeer)
	actorKey := strings.TrimSpace(in.ActorKey)
	switch kind {
	case api.ActorKindAccount:
		if accountID == "" && strings.HasPrefix(actorKey, "account:") {
			accountID = strings.TrimSpace(strings.TrimPrefix(actorKey, "account:"))
		}
		if accountID == "" {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "riskcontrol.invalid_input")
			return
		}
		if actorKey == "" {
			actorKey = "account:" + accountID
		}
	case api.ActorKindPeer:
		if remotePeer == "" && strings.HasPrefix(actorKey, "peer:") {
			remotePeer = strings.TrimSpace(strings.TrimPrefix(actorKey, "peer:"))
		}
		remotePeer = signal.NormalizeRemotePeer(remotePeer)
		if remotePeer == "" {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "riskcontrol.invalid_input")
			return
		}
		if actorKey == "" {
			actorKey = "peer:" + remotePeer
		}
	case api.ActorKindPrefix:
		if remotePeer == "" && strings.HasPrefix(actorKey, "prefix:") {
			remotePeer = strings.TrimSpace(strings.TrimPrefix(actorKey, "prefix:"))
		}
		if remotePeer == "" {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "riskcontrol.invalid_input")
			return
		}
		if !strings.Contains(remotePeer, "/") {
			remotePeer = signal.PeerPrefix(remotePeer)
		}
		if remotePeer == "" {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "riskcontrol.invalid_input")
			return
		}
		if actorKey == "" {
			actorKey = "prefix:" + remotePeer
		}
	}

	now := h.nowMillis()
	var expiresAt *int64
	if in.DurationSeconds > 0 {
		ts := now + in.DurationSeconds*1000
		expiresAt = &ts
	}
	riskScore := in.RiskScore
	if riskScore <= 0 || riskScore > 1.0 {
		riskScore = 1.0
	}
	saved, err := h.Store.UpsertQuarantinedActor(r.Context(), api.QuarantinedActor{
		ActorKey:      actorKey,
		ActorKind:     kind,
		AccountID:     accountID,
		RemotePeer:    remotePeer,
		Reason:        reason,
		RiskScore:     riskScore,
		QuarantinedAt: now,
		ExpiresAt:     expiresAt,
		UpdatedAt:     now,
	})
	event := audit.Event{
		Action:  audit.Define("riskcontrol.quarantine.create"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("quarantined_actor", actorKey),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		event.Outcome = audit.WriteFailure(err)
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeDomainErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, event)
	h.Responder.Created(w, r, toQuarantinedActorDTO(saved))
}

func (h Handlers) adminReleaseQuarantined(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "riskcontrol.service_unavailable")
		return
	}
	actorKey := strings.TrimSpace(r.PathValue("actorKey"))
	if actorKey == "" {
		h.writeErr(w, r, http.StatusNotFound, "riskcontrol.not_found")
		return
	}

	deleted, err := h.Store.DeleteQuarantinedActor(r.Context(), actorKey)
	event := audit.Event{
		Action:  audit.Define("riskcontrol.quarantine.release"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("quarantined_actor", actorKey),
		Outcome: audit.Succeeded,
	}
	switch {
	case err != nil:
		event.Outcome = audit.WriteFailure(err)
		// Audit emission is non-fatal on quarantine release persistence errors.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeDomainErr(w, r, err)
	case !deleted:
		event.Outcome = audit.Denied
		// Audit emission is non-fatal when releasing an absent quarantine entry.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "riskcontrol.not_found")
	default:
		// Audit emission is non-fatal after quarantine entry deletion commits.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.Responder.NoContent(w, r)
	}
}

func decodeOptionalBody(h Handlers, w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Body == nil || r.ContentLength == 0 {
		return true
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxOptionalBodyLen))
	if err != nil {
		h.writeErr(w, r, http.StatusBadRequest, "riskcontrol.invalid_input")
		return false
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return true
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		h.writeErr(w, r, http.StatusBadRequest, "riskcontrol.invalid_input")
		return false
	}
	return true
}

func extractRemotePeer(r *http.Request) string {
	if fwd := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); fwd != "" {
		return signal.NormalizeRemotePeer(fwd)
	}
	return signal.NormalizeRemotePeer(r.RemoteAddr)
}

func principalAccountID(p *access.Principal) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(p.AccountID)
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
