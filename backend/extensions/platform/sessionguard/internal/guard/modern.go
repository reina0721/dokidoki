package guard

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/platform/sessionguard/internal/cookie"
	"github.com/reina0721/dokidoki/backend/extensions/platform/sessionguard/internal/locales"
	"github.com/reina0721/dokidoki/backend/kernel/operation"
)

var (
	sessionDecision    = audit.Define("guard.session")
	permissionDecision = audit.Define("guard.permission")
)

type Auth struct {
	resolver  access.SessionResolver
	permCheck access.PermissionCheck
	recorder  audit.Recorder
	policy    admission.Policy
	responder transport.Responder
}

// NewModernAuth builds an Auth guard using SessionResolver + PermissionCheck + Responder.
func NewModernAuth(resolver access.SessionResolver, permCheck access.PermissionCheck, recorder audit.Recorder, policy admission.Policy, responder transport.Responder) *Auth {
	return &Auth{
		resolver:  resolver,
		permCheck: permCheck,
		recorder:  recorder,
		policy:    policy,
		responder: responder,
	}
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
func (a *Auth) Optional(next func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		raw, method, ok := extractAnyCredential(r)
		if !ok || a.resolver == nil {
			next(w, r, nil)
			return
		}
		principal, valid, err := a.resolver(r.Context(), raw)
		if err != nil {
			a.writeModernError(w, r, http.StatusServiceUnavailable, "auth.unavailable")
			return
		}
		if !valid {
			next(w, r, nil)
			return
		}
		principal.AuthMethod = method
		next(w, r, &principal)
	}
}

// RequireSession enforces Stages 1 (Authenticate) and 2 (Cookie-mutation CSRF/Origin check).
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

// RequirePermission enforces Stages 1 (Authenticate), 2 (Cookie-mutation Origin), and 3 (RBAC permission code).
func (a *Auth) RequirePermission(permission string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		principal, ok := a.authenticateAny(w, r)
		if !ok {
			return
		}
		if !a.checkCookieOrigin(w, r, principal) {
			return
		}
		if !a.authorizePermission(w, r, principal, permission) {
			return
		}
		next(w, r, principal)
	}
}

// RequireBearerOnly enforces non-cookie Authorization: Bearer authentication + RBAC permission (Decision D1).
// Cookie-only requests are explicitly rejected with 401 auth.bearer_required.
func (a *Auth) RequireBearerOnly(permission string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, hasBearer := cookie.ReadBearer(r)
		if !hasBearer {
			a.recordRejection(r.Context(), sessionDecision, audit.Denied)
			if cookie.ReadSession(r) != "" {
				a.writeModernError(w, r, http.StatusUnauthorized, "auth.bearer_required")
				return
			}
			a.writeModernError(w, r, http.StatusUnauthorized, "auth.unauthenticated")
			return
		}
		if a.resolver == nil {
			a.recordRejection(r.Context(), sessionDecision, audit.Failed)
			a.writeModernError(w, r, http.StatusServiceUnavailable, "auth.unavailable")
			return
		}
		principal, valid, err := a.resolver(r.Context(), token)
		if err != nil {
			a.recordRejection(r.Context(), sessionDecision, audit.Failed)
			a.writeModernError(w, r, http.StatusServiceUnavailable, "auth.unavailable")
			return
		}
		if !valid {
			a.recordRejection(r.Context(), sessionDecision, audit.Denied)
			a.writeModernError(w, r, http.StatusUnauthorized, "auth.unauthenticated")
			return
		}
		principal.AuthMethod = access.AuthBearer
		if permission != "" && !a.authorizePermission(w, r, principal, permission) {
			return
		}
		next(w, r, principal)
	}
}

func (a *Auth) authenticateAny(w http.ResponseWriter, r *http.Request) (access.Principal, bool) {
	raw, method, ok := extractAnyCredential(r)
	if !ok {
		a.recordRejection(r.Context(), sessionDecision, audit.Denied)
		a.writeModernError(w, r, http.StatusUnauthorized, "auth.unauthenticated")
		return access.Principal{}, false
	}
	if a.resolver == nil {
		a.recordRejection(r.Context(), sessionDecision, audit.Failed)
		a.writeModernError(w, r, http.StatusServiceUnavailable, "auth.unavailable")
		return access.Principal{}, false
	}
	principal, valid, err := a.resolver(r.Context(), raw)
	if err != nil {
		a.recordRejection(r.Context(), sessionDecision, audit.Failed)
		a.writeModernError(w, r, http.StatusServiceUnavailable, "auth.unavailable")
		return access.Principal{}, false
	}
	if !valid {
		a.recordRejection(r.Context(), sessionDecision, audit.Denied)
		a.writeModernError(w, r, http.StatusUnauthorized, "auth.unauthenticated")
		return access.Principal{}, false
	}
	principal.AuthMethod = method
	return principal, true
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
		a.writeModernError(w, r, http.StatusForbidden, "auth.origin_forbidden")
		return false
	}
	return true
}

func (a *Auth) authorizePermission(w http.ResponseWriter, r *http.Request, principal access.Principal, permission string) bool {
	if permission == "" {
		return true
	}
	if a.permCheck == nil {
		a.recordRejection(r.Context(), permissionDecision, audit.Failed)
		a.writeModernError(w, r, http.StatusServiceUnavailable, "auth.unavailable")
		return false
	}
	allowed, err := a.permCheck(r.Context(), principal, permission)
	if err != nil {
		a.recordRejection(r.Context(), permissionDecision, audit.Failed)
		a.writeModernError(w, r, http.StatusServiceUnavailable, "auth.unavailable")
		return false
	}
	if !allowed {
		a.recordRejection(r.Context(), permissionDecision, audit.Denied)
		a.writeModernError(w, r, http.StatusForbidden, "auth.forbidden")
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
func (a *Auth) writeModernError(w http.ResponseWriter, r *http.Request, status int, code string) {
	if a.responder != nil {
		transport.WriteError(a.responder, w, r, locales.Catalog(), status, code, nil)
		return
	}
	loc, msg := locales.Catalog().Render(transport.AcceptedLocales(r.Context()), code, nil)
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
			RequestID: reqID,
		},
	})
}
