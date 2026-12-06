package guard

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/platform/sessionguard/internal/cookie"
	"github.com/reina0721/dokidoki/backend/extensions/platform/sessionguard/internal/locales"
	"github.com/reina0721/dokidoki/backend/kernel/operation"
)

var (
	sessionDecision    = audit.Define("guard.session")
	permissionDecision = audit.Define("guard.permission")
)

type Options struct {
	Resolver            access.SessionResolver
	DirectResolver      access.DirectSessionResolver
	PermCheck           access.PermissionCheck
	DirectPerm          access.DirectPermissionCheck
	ComplianceEvaluator access.ComplianceEvaluator
	Recorder            audit.Recorder
	Policy              admission.Policy
	Responder           transport.Responder
	Clock               clock.Source
}

type Auth struct {
	resolver            access.SessionResolver
	directResolver      access.DirectSessionResolver
	permCheck           access.PermissionCheck
	directPerm          access.DirectPermissionCheck
	complianceEvaluator access.ComplianceEvaluator
	recorder            audit.Recorder
	policy              admission.Policy
	responder           transport.Responder
	clock               clock.Source
}

// NewModernAuth builds an Auth guard using SessionResolver + PermissionCheck + Responder.
func NewModernAuth(resolver access.SessionResolver, permCheck access.PermissionCheck, recorder audit.Recorder, policy admission.Policy, responder transport.Responder) *Auth {
	return NewModernAuthWithOptions(Options{
		Resolver:  resolver,
		PermCheck: permCheck,
		Recorder:  recorder,
		Policy:    policy,
		Responder: responder,
	})
}

// NewModernAuthWithOptions builds an Auth guard with optional bypass-cache direct primary
// resolvers (for RequireBearerOnly) and a controllable clock source.
func NewModernAuthWithOptions(opts Options) *Auth {
	return &Auth{
		resolver:            opts.Resolver,
		directResolver:      opts.DirectResolver,
		permCheck:           opts.PermCheck,
		directPerm:          opts.DirectPerm,
		complianceEvaluator: opts.ComplianceEvaluator,
		recorder:            opts.Recorder,
		policy:              opts.Policy,
		responder:           opts.Responder,
		clock:               opts.Clock,
	}
}

func (a *Auth) nowMillis() int64 {
	return clock.Now(a.clock).UnixMilli()
}

// Denied credentials establish no actor. Only the router may identify the object.
func (a *Auth) recordRejection(ctx context.Context, action audit.Action, outcome audit.Outcome) {
	if a.recorder == nil {
		return
	}
	var target audit.Reference
	if route, ok := transport.DispatchedOperation(ctx); ok && route.Owner != "" && route.Name != "" {
		target = audit.Ref("operation", route.Owner+"\x00"+route.Name)
	}
	audit.Emit(ctx, a.recorder, audit.Event{Action: action, Object: target, Outcome: outcome})
}

// Optional resolves the caller if Bearer or session cookie is present, passing nil when anonymous.
// Banned credentials degrade to guest read-only access on Optional public endpoints.
func (a *Auth) Optional(next func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		raw, method, ok := extractAnyCredential(r)
		if !ok || a.resolver == nil {
			next(w, r, nil)
			return
		}
		principal, valid, err := a.resolver(r.Context(), raw)
		if err != nil {
			a.writeModernError(w, r, http.StatusServiceUnavailable, "auth.unavailable", nil)
			return
		}
		if !valid || principal.IsBanned(a.nowMillis()) || principal.IsFrozen() {
			next(w, r, nil)
			return
		}
		principal.AuthMethod = method
		next(w, r, &principal)
	}
}

// RequireSession enforces Stages 1 (Authenticate + not banned) and 2 (Cookie-mutation CSRF/Origin check).
// Muted accounts are permitted here so they can browse, log out, manage sessions, change passwords,
// or delete their own history/content.
func (a *Auth) RequireSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		principal, ok := a.authenticateAny(w, r)
		if !ok {
			return
		}
		if !a.checkCookieOrigin(w, r, principal) {
			return
		}
		next(w, r, principal)
	}
}

// RequireActiveSession enforces Stages 1 (Authenticate + not banned + not muted) and 2 (Cookie-mutation Origin).
// Use on community UGC write endpoints (videos, comments, danmaku, votes, follows, tags, profiles, uploads, etc.).
func (a *Auth) RequireActiveSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		principal, ok := a.authenticateAny(w, r)
		if !ok {
			return
		}
		if !a.checkCookieOrigin(w, r, principal) {
			return
		}
		if principal.IsMuted(a.nowMillis()) {
			a.recordRejection(r.Context(), sessionDecision, audit.Denied)
			a.writeRestrictionError(w, r, "auth.account_muted", "auth.account_muted_until", principal.MutedUntil)
			return
		}
		next(w, r, principal)
	}
}

// RequirePermission enforces Stages 1 (Authenticate + not banned), 2 (Cookie-mutation Origin), and 3 (RBAC permission code).
func (a *Auth) RequirePermission(permission string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		principal, ok := a.authenticateAny(w, r)
		if !ok {
			return
		}
		if !a.checkCookieOrigin(w, r, principal) {
			return
		}
		if !a.authorizePermission(w, r, principal, permission, false) {
			return
		}
		next(w, r, principal)
	}
}

// RequireBearerOnly enforces non-cookie Authorization: Bearer authentication + RBAC permission.
// Explicitly routes through bypass-cache primary resolvers when wired.
// Cookie-only requests are explicitly rejected with 401 auth.bearer_required.
func (a *Auth) RequireBearerOnly(permission string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, hasBearer := cookie.ReadBearer(r)
		if !hasBearer {
			a.recordRejection(r.Context(), sessionDecision, audit.Denied)
			if cookie.ReadSession(r) != "" {
				a.writeModernError(w, r, http.StatusUnauthorized, "auth.bearer_required", nil)
				return
			}
			a.writeModernError(w, r, http.StatusUnauthorized, "auth.unauthenticated", nil)
			return
		}
		var (
			principal access.Principal
			valid     bool
			err       error
		)
		switch {
		case a.directResolver != nil:
			principal, valid, err = a.directResolver(r.Context(), token)
		case a.resolver != nil:
			principal, valid, err = a.resolver(r.Context(), token)
		default:
			a.recordRejection(r.Context(), sessionDecision, audit.Failed)
			a.writeModernError(w, r, http.StatusServiceUnavailable, "auth.unavailable", nil)
			return
		}
		if err != nil {
			a.recordRejection(r.Context(), sessionDecision, audit.Failed)
			a.writeModernError(w, r, http.StatusServiceUnavailable, "auth.unavailable", nil)
			return
		}
		if !valid {
			a.recordRejection(r.Context(), sessionDecision, audit.Denied)
			a.writeModernError(w, r, http.StatusUnauthorized, "auth.unauthenticated", nil)
			return
		}
		if principal.IsBanned(a.nowMillis()) {
			a.recordRejection(r.Context(), sessionDecision, audit.Denied)
			a.writeRestrictionError(w, r, "auth.account_banned", "auth.account_banned_until", principal.BannedUntil)
			return
		}
		if !a.checkLifecycleState(w, r, principal) {
			return
		}
		principal.AuthMethod = access.AuthBearer
		if permission != "" && !a.authorizePermission(w, r, principal, permission, true) {
			return
		}
		next(w, r, principal)
	}
}

func (a *Auth) authenticateAny(w http.ResponseWriter, r *http.Request) (access.Principal, bool) {
	raw, method, ok := extractAnyCredential(r)
	if !ok {
		a.recordRejection(r.Context(), sessionDecision, audit.Denied)
		a.writeModernError(w, r, http.StatusUnauthorized, "auth.unauthenticated", nil)
		return access.Principal{}, false
	}
	if a.resolver == nil {
		a.recordRejection(r.Context(), sessionDecision, audit.Failed)
		a.writeModernError(w, r, http.StatusServiceUnavailable, "auth.unavailable", nil)
		return access.Principal{}, false
	}
	principal, valid, err := a.resolver(r.Context(), raw)
	if err != nil {
		a.recordRejection(r.Context(), sessionDecision, audit.Failed)
		a.writeModernError(w, r, http.StatusServiceUnavailable, "auth.unavailable", nil)
		return access.Principal{}, false
	}
	if !valid {
		a.recordRejection(r.Context(), sessionDecision, audit.Denied)
		a.writeModernError(w, r, http.StatusUnauthorized, "auth.unauthenticated", nil)
		return access.Principal{}, false
	}
	if principal.IsBanned(a.nowMillis()) {
		a.recordRejection(r.Context(), sessionDecision, audit.Denied)
		a.writeRestrictionError(w, r, "auth.account_banned", "auth.account_banned_until", principal.BannedUntil)
		return access.Principal{}, false
	}
	if !a.checkLifecycleState(w, r, principal) {
		return access.Principal{}, false
	}
	principal.AuthMethod = method
	return principal, true
}

func (a *Auth) checkLifecycleState(w http.ResponseWriter, r *http.Request, principal access.Principal) bool {
	switch principal.LifecycleState {
	case access.LifecycleMemorialized:
		a.recordRejection(r.Context(), sessionDecision, audit.Denied)
		a.writeModernError(w, r, http.StatusForbidden, "auth.account_memorialized", nil)
		return false
	case access.LifecycleDeactivating:
		a.recordRejection(r.Context(), sessionDecision, audit.Denied)
		a.writeModernError(w, r, http.StatusForbidden, "auth.account_deactivating", nil)
		return false
	case access.LifecycleAnonymized:
		a.recordRejection(r.Context(), sessionDecision, audit.Denied)
		a.writeModernError(w, r, http.StatusUnauthorized, "auth.unauthenticated", nil)
		return false
	default:
		return true
	}
}

// EvaluateCompliance checks age-rating and youth-mode access rules without writing an HTTP response.
func (a *Auth) EvaluateCompliance(ctx context.Context, principal *access.Principal, contentRating string, youthApproved bool) (access.ComplianceDecision, error) {
	if a.complianceEvaluator != nil {
		return a.complianceEvaluator(ctx, principal, contentRating, youthApproved)
	}
	if contentRating == access.RatingAdult && (principal == nil || !principal.AgeVerified || principal.IsMinor) {
		return access.ComplianceDecision{Allowed: false, Code: "age_restricted"}, nil
	}
	if principal != nil && principal.YouthMode && !youthApproved {
		return access.ComplianceDecision{Allowed: false, Code: "youth_pool_only", YouthOnly: true}, nil
	}
	return access.ComplianceDecision{Allowed: true, YouthOnly: principal != nil && principal.YouthMode}, nil
}

// CheckCompliance evaluates compliance policy and writes a localized 403/503 error response on denial.
func (a *Auth) CheckCompliance(w http.ResponseWriter, r *http.Request, principal *access.Principal, contentRating string, youthApproved bool) (access.ComplianceDecision, bool) {
	decision, err := a.EvaluateCompliance(r.Context(), principal, contentRating, youthApproved)
	if err != nil {
		a.writeModernError(w, r, http.StatusServiceUnavailable, "auth.unavailable", nil)
		return access.ComplianceDecision{}, false
	}
	if decision.Allowed {
		return decision, true
	}
	switch decision.Code {
	case "youth_curfew":
		a.writeModernError(w, r, http.StatusForbidden, "auth.youth_curfew", nil)
	case "youth_quota_exceeded":
		a.writeModernError(w, r, http.StatusForbidden, "auth.youth_quota_exceeded", nil)
	case "youth_pool_only":
		a.writeModernError(w, r, http.StatusForbidden, "auth.youth_pool_only", nil)
	default:
		a.writeModernError(w, r, http.StatusForbidden, "auth.age_restricted", nil)
	}
	return decision, false
}

func (a *Auth) writeRestrictionError(w http.ResponseWriter, r *http.Request, permanentCode, timedCode string, until *int64) {
	if until != nil && *until > 0 {
		ts := time.UnixMilli(*until).UTC().Format(time.RFC3339)
		a.writeModernError(w, r, http.StatusForbidden, timedCode, map[string]any{"until": ts})
		return
	}
	a.writeModernError(w, r, http.StatusForbidden, permanentCode, nil)
}

func (a *Auth) checkCookieOrigin(w http.ResponseWriter, r *http.Request, principal access.Principal) bool {
	if principal.AuthMethod != access.AuthCookie {
		return true
	}
	mutating := transport.IsCookieMutation(r.Context())
	switch r.Method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		mutating = true
	}
	if !mutating {
		return true
	}
	if !admission.AllowOrigin(r.Context(), a.policy, admission.Guarded) {
		a.recordRejection(r.Context(), sessionDecision, audit.Denied)
		a.writeModernError(w, r, http.StatusForbidden, "auth.origin_forbidden", nil)
		return false
	}
	return true
}

func (a *Auth) authorizePermission(w http.ResponseWriter, r *http.Request, principal access.Principal, permission string, direct bool) bool {
	if permission == "" {
		return true
	}
	var (
		allowed bool
		err     error
	)
	switch {
	case direct && a.directPerm != nil:
		allowed, err = a.directPerm(r.Context(), principal, permission)
	case a.permCheck != nil:
		allowed, err = a.permCheck(r.Context(), principal, permission)
	default:
		a.recordRejection(r.Context(), permissionDecision, audit.Failed)
		a.writeModernError(w, r, http.StatusServiceUnavailable, "auth.unavailable", nil)
		return false
	}
	if err != nil {
		a.recordRejection(r.Context(), permissionDecision, audit.Failed)
		a.writeModernError(w, r, http.StatusServiceUnavailable, "auth.unavailable", nil)
		return false
	}
	if !allowed {
		a.recordRejection(r.Context(), permissionDecision, audit.Denied)
		a.writeModernError(w, r, http.StatusForbidden, "auth.forbidden", nil)
		return false
	}
	return true
}

func extractAnyCredential(r *http.Request) (string, access.AuthMethod, bool) {
	if token, ok := cookie.ReadBearer(r); ok {
		return token, access.AuthBearer, true
	}
	if token := cookie.ReadSession(r); token != "" {
		return token, access.AuthCookie, true
	}
	return "", "", false
}

// writeModernError emits a localized JSON ErrorEnvelope and NEVER strips CORS headers.
func (a *Auth) writeModernError(w http.ResponseWriter, r *http.Request, status int, code string, params map[string]any) {
	if a.responder != nil {
		transport.WriteError(a.responder, w, r, locales.Catalog(), status, code, params)
		return
	}
	loc, msg := locales.Catalog().Render(transport.AcceptedLocales(r.Context()), code, params)
	h := w.Header()
	h.Set("Content-Type", "application/json; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Language", loc)
	transport.MergeVary(h, "Accept-Language")
	var reqID string
	if info, ok := operation.From(r.Context()); ok {
		reqID = info.CorrelationID
	}
	if status >= 500 {
		transport.ReportResult(r.Context(), transport.DependencyFailure)
	} else {
		transport.ReportResult(r.Context(), transport.BusinessFailure)
	}
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(transport.ErrorEnvelope{
		Error: transport.ErrorBody{
			Code:      code,
			Message:   msg,
			Params:    params,
			RequestID: reqID,
		},
	})
}
