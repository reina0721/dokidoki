package guard

import (
	"context"
	"fmt"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/platform/sessionguard/internal/cookie"
	"github.com/reina0721/dokidoki/backend/extensions/platform/sessionguard/internal/subject"
	"io"
	"net/http"
	"strconv"
)

// IdentityStore separates the path permission from proof of ownership of the session.
type IdentityStore interface {
	AllowedPath(ctx context.Context, subject subject.AccountSubject, path string) (bool, error)
	ValidSession(ctx context.Context, subject subject.AccountSubject, token string) (bool, error)
}

type Auth struct {
	identity IdentityStore
	recorder audit.Recorder
	policy   admission.Policy
}

func NewAuth(identity IdentityStore) *Auth {
	return NewAuditedAuth(identity, nil)
}

func NewAuditedAuth(identity IdentityStore, recorder audit.Recorder) *Auth {
	return NewPolicyAuth(identity, recorder, nil)
}

func NewPolicyAuth(identity IdentityStore, recorder audit.Recorder, policy admission.Policy) *Auth {
	return &Auth{identity: identity, recorder: recorder, policy: policy}
}

var pathDecision = audit.Define("guard.path")
var sessionDecision = audit.Define("guard.session")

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

type SubjectSource uint8

const (
	ByUUID SubjectSource = iota
	ByUID
)

func (a *Auth) permit(w http.ResponseWriter, r *http.Request, by SubjectSource) (subject.AccountSubject, bool) {
	var actor subject.AccountSubject
	switch by {
	case ByUID:
		uid, ok := subject.DecimalPrefix(cookie.CookieValue(r, "uid"))
		if !ok {
			a.denyPath(r.Context(), w, "UID: NaN", r.URL.Path)
			return actor, false
		}
		if uid < 0 || uid > subject.MaxUID {
			a.denyPath(r.Context(), w, "UID: "+strconv.FormatInt(uid, 10), r.URL.Path)
			return actor, false
		}
		actor.UID = &uid
	case ByUUID:
		actor.UUID = cookie.CookieValue(r, "uuid")
	default:
		a.recordRejection(r.Context(), pathDecision, audit.Failed)
		writeRBACError(w, http.StatusInternalServerError, "在 Controller 层执行 RBAC 鉴权时出现错误，未知错误")
		return actor, false
	}
	return actor, a.AllowTarget(w, r, actor)
}

// AllowTarget checks the request path for a subject without granting it a session.
func (a *Auth) AllowTarget(w http.ResponseWriter, r *http.Request, subject subject.AccountSubject) bool {
	if subject.UUID == "" && subject.UID == nil {
		a.recordRejection(r.Context(), pathDecision, audit.Denied)
		transport.ReportResult(r.Context(), transport.BusinessFailure)
		writeRBACError(w, http.StatusInternalServerError, "用户执行 RBAC 鉴权时失败，未提供 UUID 或 UID")
		return false
	}
	allowed, err := a.identity.AllowedPath(r.Context(), subject, r.URL.Path)
	if err != nil {
		a.recordRejection(r.Context(), pathDecision, audit.Failed)
		transport.ReportResult(r.Context(), transport.Failure(err))
		writeRBACError(w, http.StatusInternalServerError, "用户执行 RBAC 鉴权时出现错误，未知错误")
		return false
	}
	if !allowed {
		name := "UUID: " + subject.UUID
		if subject.UID != nil {
			name = "UID: " + strconv.FormatInt(*subject.UID, 10)
		}
		a.denyPath(r.Context(), w, name, r.URL.Path)
	}
	return allowed
}

func (a *Auth) denyPath(ctx context.Context, w http.ResponseWriter, name, path string) {
	a.recordRejection(ctx, pathDecision, audit.Denied)
	transport.ReportResult(ctx, transport.BusinessFailure)
	message := fmt.Sprintf("用户 %s 在访问 %s 的权限不足，或者用户不存在", name, path)
	writeRBACError(w, http.StatusForbidden, message)
}
func writeRBACError(w http.ResponseWriter, status int, message string) {
	// A rejected path ends the request before credentialed CORS is applied.
	w.Header().Del("Access-Control-Allow-Origin")
	w.Header().Del("Access-Control-Allow-Credentials")
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, message)
}

func (a *Auth) Permit(w http.ResponseWriter, r *http.Request, byUID bool) (subject.AccountSubject, bool) {
	if byUID {
		return a.permit(w, r, ByUID)
	}
	return a.permit(w, r, ByUUID)
}
func (a *Auth) ValidSession(ctx context.Context, s subject.AccountSubject, token string) (bool, error) {
	return a.identity.ValidSession(ctx, s, token)
}
func (a *Auth) AllowedPath(ctx context.Context, s subject.AccountSubject, path string) (bool, error) {
	return a.identity.AllowedPath(ctx, s, path)
}
