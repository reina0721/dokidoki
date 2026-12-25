// Package httpapi implements ActivityPub, WebFinger, ATProto identity resolution,
// user federation opt-in, and admin defederation HTTP handlers for domains.federation.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/federation/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/federation/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/federation/internal/engine"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/federation/internal/locales"
)

const (
	permFederationManage       = "admin.federation.manage"
	maxJSONBodyBytes           = 256 << 10
	maxConcurrentRemoteFetches = 16
	maxContentRunes      = 5000
	maxSummaryRunes      = 500
	maxReasonRunes       = 500

	contentTypeActivityJSON = "application/activity+json; charset=utf-8"
	contentTypeJRDJSON      = "application/jrd+json; charset=utf-8"
)

var (
	validHandleRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{1,39}$`)
	validDomainRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$`)

	auditDomainUpdate = audit.Define("federation.domain.update")
	auditDomainDelete = audit.Define("federation.domain.delete")
	auditActorDisable = audit.Define("federation.actor.disable")
)

// Guard structurally matches sessionguard.decisions@1.
type Guard interface {
	Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

// Handlers binds all HTTP endpoints owned by domains.federation.
type Handlers struct {
	Store          api.Store
	Engine         api.Engine
	RuntimeCfg     runtimecfg.Reader
	Guard          Guard
	Responder      transport.Responder
	Audit          audit.Recorder
	Admission      admission.Policy
	Clock          clock.Source
	remoteKeyLimit chan struct{}
}

// Register contributes all HTTP endpoints owned by domains.federation.
func (h Handlers) Register(routes transport.Routes) error {
	if h.remoteKeyLimit == nil {
		h.remoteKeyLimit = make(chan struct{}, maxConcurrentRemoteFetches)
	}
	for _, rt := range []transport.Route{
		// Well-known & Protocol Discovery
		{Method: http.MethodGet, Path: "/.well-known/webfinger", Handle: h.Guard.Optional(h.getWebFinger)},
		{Method: http.MethodGet, Path: "/.well-known/atproto-did", Handle: h.Guard.Optional(h.getAtprotoDID)},
		{Method: http.MethodGet, Path: "/xrpc/com.atproto.identity.resolveHandle", Handle: h.Guard.Optional(h.resolveAtprotoHandle)},

		// ActivityPub Actor & Collections
		{Method: http.MethodGet, Path: "/api/v1/federation/actors/{handle}", Handle: h.Guard.Optional(h.getActor)},
		{Method: http.MethodGet, Path: "/api/v1/federation/actors/{handle}/outbox", Handle: h.Guard.Optional(h.getActorOutbox)},
		{Method: http.MethodGet, Path: "/api/v1/federation/actors/{handle}/followers", Handle: h.Guard.Optional(h.getActorFollowers)},
		{Method: http.MethodGet, Path: "/api/v1/federation/actors/{handle}/following", Handle: h.Guard.Optional(h.getActorFollowing)},
		{Method: http.MethodPost, Path: "/api/v1/federation/actors/{handle}/inbox", Handle: http.HandlerFunc(h.postActorInbox)},

		// User Opt-In & Outbound Publish
		{Method: http.MethodGet, Path: "/api/v1/me/federation", Handle: h.Guard.RequireActiveSession(h.getMyFederation)},
		{Method: http.MethodPut, Path: "/api/v1/me/federation", Handle: h.Guard.RequireActiveSession(h.putMyFederation)},
		{Method: http.MethodPost, Path: "/api/v1/me/federation/activities", Handle: h.Guard.RequireActiveSession(h.publishActivity)},

		// Admin Instance Defederation Policy & Local Actor Governance
		{Method: http.MethodGet, Path: "/api/v1/admin/federation/domains", Permission: permFederationManage, Handle: h.Guard.RequirePermission(permFederationManage, h.adminListDomains)},
		{Method: http.MethodPut, Path: "/api/v1/admin/federation/domains/{domain}", Permission: permFederationManage, Handle: h.Guard.RequirePermission(permFederationManage, h.adminUpsertDomain)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/federation/domains/{domain}", Permission: permFederationManage, Handle: h.Guard.RequirePermission(permFederationManage, h.adminDeleteDomain)},
		{Method: http.MethodGet, Path: "/api/v1/admin/federation/actors", Permission: permFederationManage, Handle: h.Guard.RequirePermission(permFederationManage, h.adminListActors)},
		{Method: http.MethodPost, Path: "/api/v1/admin/federation/actors/{handle}/disable", Permission: permFederationManage, Handle: h.Guard.RequirePermission(permFederationManage, h.adminDisableActor)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "federation"
		rt.OperationName = rt.ID
		if err := routes.AddRoute(rt); err != nil {
			return err
		}
	}
	return nil
}

func (h Handlers) nowMillis() int64 {
	return clock.Now(h.Clock).UTC().UnixMilli()
}

func (h Handlers) settings(ctx context.Context) config.Settings {
	return config.Load(ctx, h.RuntimeCfg)
}

func (h Handlers) writeErr(w http.ResponseWriter, r *http.Request, status int, code string, details ...transport.FieldError) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteError(h.Responder, w, r, locales.Catalog(), status, code, nil, details...)
}

func (h Handlers) writeRawJSON(w http.ResponseWriter, status int, contentType string, payload any) {
	raw, err := json.Marshal(payload)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(status)
	// Client disconnect mid-write is a normal network condition after response status is written.
	_, _ = w.Write(raw)
}

func (h Handlers) admitWrite(w http.ResponseWriter, r *http.Request, subject string) (func(), bool) {
	release, allowed, retrySec := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(subject))
	if !allowed {
		release()
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retrySec, "federation.rate_limited", nil)
		return nil, false
	}
	return release, true
}

func (h Handlers) decodeRequiredJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Body == nil {
		h.writeErr(w, r, http.StatusBadRequest, "federation.invalid_input")
		return false
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxJSONBodyBytes))
	if err != nil || len(strings.TrimSpace(string(raw))) == 0 {
		h.writeErr(w, r, http.StatusBadRequest, "federation.invalid_input")
		return false
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		h.writeErr(w, r, http.StatusBadRequest, "federation.invalid_input")
		return false
	}
	return true
}

// --- Well-known & Protocol Discovery ---

func (h Handlers) getWebFinger(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	cfg := h.settings(r.Context())
	if !cfg.Enabled {
		h.writeErr(w, r, http.StatusServiceUnavailable, "federation.disabled")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "federation.unavailable")
		return
	}
	resource := strings.TrimSpace(r.URL.Query().Get("resource"))
	if !strings.HasPrefix(strings.ToLower(resource), "acct:") {
		h.writeErr(w, r, http.StatusBadRequest, "federation.invalid_input")
		return
	}
	acct := resource[5:]
	handle, domain, ok := strings.Cut(acct, "@")
	if !ok || handle == "" || !strings.EqualFold(domain, cfg.InstanceDomain) {
		h.writeErr(w, r, http.StatusNotFound, "federation.not_found")
		return
	}
	actor, found, err := h.Store.GetActorByHandle(r.Context(), handle)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "federation.unavailable")
		return
	}
	if !found || !actor.Enabled {
		h.writeErr(w, r, http.StatusNotFound, "federation.not_found")
		return
	}

	actorURI := engine.ActorURI(cfg.InstanceDomain, actor.Handle)
	profileURL := fmt.Sprintf("https://%s/@%s", cfg.InstanceDomain, actor.Handle)
	h.writeRawJSON(w, http.StatusOK, contentTypeJRDJSON, webfingerJRD{
		Subject: fmt.Sprintf("acct:%s@%s", actor.Handle, cfg.InstanceDomain),
		Aliases: []string{actorURI, profileURL},
		Links: []webfingerLinkDTO{
			{Rel: "self", Type: "application/activity+json", Href: actorURI},
			{Rel: "http://webfinger.net/rel/profile-page", Type: "text/html", Href: profileURL},
		},
	})
}

func (h Handlers) getAtprotoDID(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	cfg := h.settings(r.Context())
	if !cfg.Enabled {
		h.writeErr(w, r, http.StatusServiceUnavailable, "federation.disabled")
		return
	}
	if !cfg.AtprotoEnabled {
		h.writeErr(w, r, http.StatusNotFound, "federation.atproto_disabled")
		return
	}
	did := "did:web:" + cfg.InstanceDomain
	if handle := strings.TrimSpace(r.URL.Query().Get("handle")); handle != "" && h.Store != nil {
		short := trimHandleDomain(handle, cfg.InstanceDomain)
		actor, found, err := h.Store.GetActorByHandle(r.Context(), short)
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "federation.unavailable")
			return
		}
		if !found || !actor.Enabled {
			h.writeErr(w, r, http.StatusNotFound, "federation.not_found")
			return
		}
		did = actor.DID
		if did == "" {
			did = engine.ActorDID(cfg.InstanceDomain, actor.Handle)
		}
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	// Client disconnect mid-write is a normal network condition after response status is written.
	_, _ = w.Write([]byte(did))
}

func (h Handlers) resolveAtprotoHandle(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	cfg := h.settings(r.Context())
	if !cfg.Enabled {
		h.writeErr(w, r, http.StatusServiceUnavailable, "federation.disabled")
		return
	}
	if !cfg.AtprotoEnabled {
		h.writeErr(w, r, http.StatusNotFound, "federation.atproto_disabled")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "federation.unavailable")
		return
	}
	rawHandle := strings.TrimSpace(r.URL.Query().Get("handle"))
	if rawHandle == "" {
		h.writeErr(w, r, http.StatusBadRequest, "federation.invalid_input")
		return
	}
	short := trimHandleDomain(rawHandle, cfg.InstanceDomain)
	actor, found, err := h.Store.GetActorByHandle(r.Context(), short)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "federation.unavailable")
		return
	}
	if !found || !actor.Enabled {
		h.writeErr(w, r, http.StatusNotFound, "federation.not_found")
		return
	}
	did := actor.DID
	if did == "" {
		did = engine.ActorDID(cfg.InstanceDomain, actor.Handle)
	}
	h.writeRawJSON(w, http.StatusOK, "application/json; charset=utf-8", atprotoResolveHandleDTO{DID: did})
}

func trimHandleDomain(rawHandle, instanceDomain string) string {
	lower := strings.ToLower(strings.TrimSpace(rawHandle))
	suffix := "." + strings.ToLower(strings.TrimSpace(instanceDomain))
	if strings.HasSuffix(lower, suffix) {
		return strings.TrimSuffix(lower, suffix)
	}
	return lower
}

// --- ActivityPub Actor & Collections ---

func (h Handlers) getActor(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	cfg := h.settings(r.Context())
	if !cfg.Enabled {
		h.writeErr(w, r, http.StatusServiceUnavailable, "federation.disabled")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "federation.unavailable")
		return
	}
	handle := strings.TrimSpace(r.PathValue("handle"))
	actor, found, err := h.Store.GetActorByHandle(r.Context(), handle)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "federation.unavailable")
		return
	}
	if !found || !actor.Enabled {
		h.writeErr(w, r, http.StatusNotFound, "federation.not_found")
		return
	}
	actorURI := engine.ActorURI(cfg.InstanceDomain, actor.Handle)
	h.writeRawJSON(w, http.StatusOK, contentTypeActivityJSON, activityPubPersonDTO{
		Context: []string{
			"https://www.w3.org/ns/activitystreams",
			"https://w3id.org/security/v1",
		},
		ID:                actorURI,
		Type:              "Person",
		PreferredUsername: actor.Handle,
		Name:              actor.DisplayName,
		Summary:           actor.Summary,
		Inbox:             actorURI + "/inbox",
		Outbox:            actorURI + "/outbox",
		Followers:         actorURI + "/followers",
		Following:         actorURI + "/following",
		PublicKey: activityPubPublicKeyDTO{
			ID:           actorURI + "#main-key",
			Owner:        actorURI,
			PublicKeyPEM: actor.PublicKeyPEM,
		},
	})
}

func (h Handlers) getActorOutbox(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	cfg := h.settings(r.Context())
	if !cfg.Enabled {
		h.writeErr(w, r, http.StatusServiceUnavailable, "federation.disabled")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "federation.unavailable")
		return
	}
	handle := strings.TrimSpace(r.PathValue("handle"))
	actor, found, err := h.Store.GetActorByHandle(r.Context(), handle)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "federation.unavailable")
		return
	}
	if !found || !actor.Enabled {
		h.writeErr(w, r, http.StatusNotFound, "federation.not_found")
		return
	}
	total, err := h.Store.CountOutboxActivities(r.Context(), actor.Handle)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "federation.unavailable")
		return
	}
	activities, err := h.Store.ListOutboxActivities(r.Context(), actor.Handle, 50)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "federation.unavailable")
		return
	}
	items := make([]any, 0, len(activities))
	for _, a := range activities {
		if len(a.RawPayload) > 0 {
			var decoded any
			if json.Unmarshal(a.RawPayload, &decoded) == nil {
				items = append(items, decoded)
				continue
			}
		}
		items = append(items, map[string]any{
			"id":     a.ActivityID,
			"type":   a.ActivityType,
			"actor":  a.ActorURI,
			"object": a.ObjectID,
		})
	}
	actorURI := engine.ActorURI(cfg.InstanceDomain, actor.Handle)
	h.writeRawJSON(w, http.StatusOK, contentTypeActivityJSON, orderedCollectionDTO{
		Context:      "https://www.w3.org/ns/activitystreams",
		ID:           actorURI + "/outbox",
		Type:         "OrderedCollection",
		TotalItems:   total,
		OrderedItems: items,
	})
}

func (h Handlers) getActorFollowers(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	cfg := h.settings(r.Context())
	if !cfg.Enabled {
		h.writeErr(w, r, http.StatusServiceUnavailable, "federation.disabled")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "federation.unavailable")
		return
	}
	handle := strings.TrimSpace(r.PathValue("handle"))
	actor, found, err := h.Store.GetActorByHandle(r.Context(), handle)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "federation.unavailable")
		return
	}
	if !found || !actor.Enabled {
		h.writeErr(w, r, http.StatusNotFound, "federation.not_found")
		return
	}
	total, err := h.Store.CountFollowers(r.Context(), actor.Handle)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "federation.unavailable")
		return
	}
	followers, err := h.Store.ListFollowers(r.Context(), actor.Handle, 100)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "federation.unavailable")
		return
	}
	items := make([]any, 0, len(followers))
	for _, f := range followers {
		items = append(items, f.RemoteActorID)
	}
	actorURI := engine.ActorURI(cfg.InstanceDomain, actor.Handle)
	h.writeRawJSON(w, http.StatusOK, contentTypeActivityJSON, orderedCollectionDTO{
		Context:      "https://www.w3.org/ns/activitystreams",
		ID:           actorURI + "/followers",
		Type:         "OrderedCollection",
		TotalItems:   total,
		OrderedItems: items,
	})
}

func (h Handlers) getActorFollowing(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	cfg := h.settings(r.Context())
	if !cfg.Enabled {
		h.writeErr(w, r, http.StatusServiceUnavailable, "federation.disabled")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "federation.unavailable")
		return
	}
	handle := strings.TrimSpace(r.PathValue("handle"))
	actor, found, err := h.Store.GetActorByHandle(r.Context(), handle)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "federation.unavailable")
		return
	}
	if !found || !actor.Enabled {
		h.writeErr(w, r, http.StatusNotFound, "federation.not_found")
		return
	}
	actorURI := engine.ActorURI(cfg.InstanceDomain, actor.Handle)
	h.writeRawJSON(w, http.StatusOK, contentTypeActivityJSON, orderedCollectionDTO{
		Context:      "https://www.w3.org/ns/activitystreams",
		ID:           actorURI + "/following",
		Type:         "OrderedCollection",
		TotalItems:   0,
		OrderedItems: []any{},
	})
}

func (h Handlers) postActorInbox(w http.ResponseWriter, r *http.Request) {
	cfg := h.settings(r.Context())
	if !cfg.Enabled {
		h.writeErr(w, r, http.StatusServiceUnavailable, "federation.disabled")
		return
	}
	if h.Engine == nil || h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "federation.unavailable")
		return
	}
	handle := strings.TrimSpace(r.PathValue("handle"))
	if handle == "" || r.Body == nil {
		h.writeErr(w, r, http.StatusBadRequest, "federation.invalid_input")
		return
	}

	// Rate-gate inbound inbox traffic before touching remote servers, releasing the shared
	// admission.Interaction concurrency slot immediately so slow 10s remote key fetches
	// never starve normal community interactions.
	release, allowed := h.admitWrite(w, r, "")
	if !allowed {
		return
	}
	release()

	local, found, err := h.Store.GetActorByHandle(r.Context(), handle)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "federation.unavailable")
		return
	}
	if !found || !local.Enabled {
		h.writeErr(w, r, http.StatusNotFound, "federation.not_found")
		return
	}
	limit := int64(cfg.MaxInboxBodyBytes)
	bodyBytes, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if err != nil {
		h.writeErr(w, r, http.StatusBadRequest, "federation.invalid_input")
		return
	}
	if int64(len(bodyBytes)) > limit {
		h.writeErr(w, r, http.StatusRequestEntityTooLarge, "federation.payload_too_large")
		return
	}

	var payload inboxActivityPayload
	if err := json.Unmarshal(bodyBytes, &payload); err != nil {
		h.writeErr(w, r, http.StatusBadRequest, "federation.invalid_input")
		return
	}
	actorURI := payload.Actor
	parsedActor, err := url.Parse(actorURI)
	if err != nil || !strings.EqualFold(parsedActor.Scheme, "https") || parsedActor.Hostname() == "" || parsedActor.User != nil ||
		strings.Contains(actorURI, "#") || len(actorURI) > 1024 || strings.TrimSpace(payload.ID) == "" || strings.ContainsRune(payload.ID, '\x00') || len(payload.ID) > 1024 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "federation.invalid_input")
		return
	}
	actorDomain := strings.ToLower(parsedActor.Hostname())
	kind := strings.TrimSpace(payload.Type)
	var remote api.RemoteKey
	if cfg.RequireHTTPSignature || kind == "Follow" || kind == "Undo" || r.Header.Get("Signature") != "" || r.Header.Get("Authorization") != "" {
		if !strings.EqualFold(r.Host, cfg.InstanceDomain) {
			h.writeErr(w, r, http.StatusUnauthorized, "federation.invalid_signature")
			return
		}
		if h.remoteKeyLimit != nil {
			select {
			case h.remoteKeyLimit <- struct{}{}:
				defer func() { <-h.remoteKeyLimit }()
			default:
				w.Header().Set("Cache-Control", "no-store")
				transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, 1, "federation.rate_limited", nil)
				return
			}
		}
		remote, err = VerifyInboundSignature(r.Context(), r, bodyBytes, actorURI, clock.Now(h.Clock), h.Engine.FetchRemotePublicKey)
		if err != nil {
			if errors.Is(err, api.ErrDomainBlocked) {
				h.writeErr(w, r, http.StatusForbidden, "federation.domain_blocked")
				return
			}
			h.writeErr(w, r, http.StatusUnauthorized, "federation.invalid_signature")
			return
		}
	}
	obj, _ := payload.Object.(map[string]any)
	objectType, _ := obj["type"].(string)
	objectActor, _ := obj["actor"].(string)
	objectTarget, _, _, _ := extractObjectFields(obj["object"])
	objectID, noteContent, noteSummary, inReplyTo := extractObjectFields(payload.Object)
	if noteContent == "" {
		noteContent = payload.Content
	}
	if noteSummary == "" {
		noteSummary = payload.Summary
	}

	_, err = h.Engine.ProcessInboxActivity(r.Context(), api.InboxActivityInput{
		LocalHandle:    handle,
		ActivityID:     strings.TrimSpace(payload.ID),
		ActivityType:   kind,
		RemoteInboxURL: remote.InboxURL,
		ObjectType:     objectType,
		ObjectActor:    objectActor,
		ObjectTarget:   objectTarget,
		RemoteActorID:  actorURI,
		RemoteDomain:   actorDomain,
		ObjectID:       objectID,
		Content:        noteContent,
		Summary:        noteSummary,
		InReplyTo:      inReplyTo,
		RawPayload:     bodyBytes,
	})
	if err != nil {
		switch {
		case errors.Is(err, api.ErrDisabled):
			h.writeErr(w, r, http.StatusServiceUnavailable, "federation.disabled")
		case errors.Is(err, api.ErrNotFound):
			h.writeErr(w, r, http.StatusNotFound, "federation.not_found")
		case errors.Is(err, api.ErrDomainBlocked):
			h.writeErr(w, r, http.StatusForbidden, "federation.domain_blocked")
		case errors.Is(err, api.ErrInvalidActivity):
			h.writeErr(w, r, http.StatusUnprocessableEntity, "federation.invalid_input")
		case errors.Is(err, api.ErrUnsupportedType):
			h.writeErr(w, r, http.StatusUnprocessableEntity, "federation.unsupported_activity")
		default:
			h.writeErr(w, r, http.StatusServiceUnavailable, "federation.unavailable")
		}
		return
	}

	w.WriteHeader(http.StatusAccepted)
}

func extractObjectFields(obj any) (id, content, summary, inReplyTo string) {
	switch v := obj.(type) {
	case string:
		return strings.TrimSpace(v), "", "", ""
	case map[string]any:
		id, _ = v["id"].(string)
		content, _ = v["content"].(string)
		summary, _ = v["summary"].(string)
		inReplyTo, _ = v["inReplyTo"].(string)
		return strings.TrimSpace(id), content, summary, strings.TrimSpace(inReplyTo)
	default:
		return "", "", "", ""
	}
}

// --- User Opt-In & Outbound Publish ---

func (h Handlers) getMyFederation(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "federation.unavailable")
		return
	}
	cfg := h.settings(r.Context())
	actor, found, err := h.Store.GetActorByAccount(r.Context(), p.AccountID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "federation.unavailable")
		return
	}
	if !found {
		h.Responder.OK(w, r, myFederationDTO{
			Enabled:        false,
			InstanceDomain: cfg.InstanceDomain,
		})
		return
	}
	h.Responder.OK(w, r, myFederationDTO{
		Enabled:        actor.Enabled,
		InstanceDomain: cfg.InstanceDomain,
		Handle:         actor.Handle,
		DisplayName:    actor.DisplayName,
		Summary:        actor.Summary,
		ActorURI:       engine.ActorURI(cfg.InstanceDomain, actor.Handle),
		DID:            actor.DID,
		PublicKeyPEM:   actor.PublicKeyPEM,
		UpdatedAt:      actor.UpdatedAt,
	})
}

func (h Handlers) putMyFederation(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitWrite(w, r, p.AccountID)
	if !ok {
		return
	}
	defer release()

	if h.Engine == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "federation.unavailable")
		return
	}
	var req updateMyFederationRequest
	if !h.decodeRequiredJSON(w, r, &req) {
		return
	}
	handle := strings.ToLower(strings.TrimSpace(req.Handle))
	if req.Enabled && !validHandleRe.MatchString(handle) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "federation.invalid_input")
		return
	}
	if handle != "" && !validHandleRe.MatchString(handle) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "federation.invalid_input")
		return
	}
	if utf8.RuneCountInString(req.Summary) > maxSummaryRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "federation.invalid_input")
		return
	}

	actor, err := h.Engine.OptInOrUpdate(r.Context(), p.AccountID, p.UID, req.Enabled, handle, strings.TrimSpace(req.DisplayName), strings.TrimSpace(req.Summary))
	if err != nil {
		switch {
		case errors.Is(err, api.ErrDisabled):
			h.writeErr(w, r, http.StatusServiceUnavailable, "federation.disabled")
		case errors.Is(err, api.ErrHandleTaken):
			h.writeErr(w, r, http.StatusConflict, "federation.handle_taken")
		default:
			h.writeErr(w, r, http.StatusServiceUnavailable, "federation.unavailable")
		}
		return
	}
	cfg := h.settings(r.Context())
	h.Responder.OK(w, r, myFederationDTO{
		Enabled:        actor.Enabled,
		InstanceDomain: cfg.InstanceDomain,
		Handle:         actor.Handle,
		DisplayName:    actor.DisplayName,
		Summary:        actor.Summary,
		ActorURI:       engine.ActorURI(cfg.InstanceDomain, actor.Handle),
		DID:            actor.DID,
		PublicKeyPEM:   actor.PublicKeyPEM,
		UpdatedAt:      actor.UpdatedAt,
	})
}

func (h Handlers) publishActivity(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitWrite(w, r, p.AccountID)
	if !ok {
		return
	}
	defer release()

	if h.Engine == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "federation.unavailable")
		return
	}
	var req publishActivityRequest
	if !h.decodeRequiredJSON(w, r, &req) {
		return
	}
	content := strings.TrimSpace(req.Content)
	if content == "" || utf8.RuneCountInString(content) > maxContentRunes || utf8.RuneCountInString(req.Summary) > maxSummaryRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "federation.invalid_input")
		return
	}
	rec, queued, err := h.Engine.PublishNote(r.Context(), api.PublishNoteInput{
		AccountID: p.AccountID,
		Content:   content,
		Summary:   strings.TrimSpace(req.Summary),
		InReplyTo: strings.TrimSpace(req.InReplyTo),
	})
	if err != nil {
		switch {
		case errors.Is(err, api.ErrDisabled):
			h.writeErr(w, r, http.StatusServiceUnavailable, "federation.disabled")
		case errors.Is(err, api.ErrActorNotOptedIn):
			h.writeErr(w, r, http.StatusForbidden, "federation.actor_not_opted_in")
		default:
			h.writeErr(w, r, http.StatusServiceUnavailable, "federation.unavailable")
		}
		return
	}
	h.Responder.Created(w, r, publishActivityResponse{
		ActivityID:       rec.ActivityID,
		ObjectID:         rec.ObjectID,
		Type:             rec.ActivityType,
		QueuedDeliveries: queued,
		CreatedAt:        rec.CreatedAt,
	})
}

// --- Admin Instance Defederation Policy ---

func (h Handlers) adminListDomains(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "federation.unavailable")
		return
	}
	policies, err := h.Store.ListDomainPolicies(r.Context())
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "federation.unavailable")
		return
	}
	items := make([]domainPolicyDTO, 0, len(policies))
	for _, pol := range policies {
		items = append(items, toDomainPolicyDTO(pol))
	}
	h.Responder.OK(w, r, domainPolicyListResponse{Items: items})
}

func (h Handlers) adminUpsertDomain(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "federation.unavailable")
		return
	}
	domain := strings.ToLower(strings.TrimSpace(r.PathValue("domain")))
	if !validDomainRe.MatchString(domain) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "federation.invalid_input")
		return
	}
	var req upsertDomainPolicyRequest
	if !h.decodeRequiredJSON(w, r, &req) {
		return
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	switch action {
	case api.DomainActionAllow, api.DomainActionBlock, api.DomainActionSilence:
	default:
		h.writeErr(w, r, http.StatusUnprocessableEntity, "federation.invalid_input")
		return
	}
	reason := strings.TrimSpace(req.Reason)
	if utf8.RuneCountInString(reason) > maxReasonRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "federation.invalid_input")
		return
	}

	saved, err := h.Store.UpsertDomainPolicy(r.Context(), api.DomainPolicy{
		Domain:    domain,
		Action:    action,
		Reason:    reason,
		UpdatedBy: p.AccountID,
		UpdatedAt: h.nowMillis(),
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "federation.unavailable")
		return
	}

	// Audit recorder handles its own durability alerts; do not mask a committed domain policy update.
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  auditDomainUpdate,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("federation_domain", domain),
		Outcome: audit.Succeeded,
	})
	h.Responder.OK(w, r, toDomainPolicyDTO(saved))
}

func (h Handlers) adminDeleteDomain(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "federation.unavailable")
		return
	}
	domain := strings.ToLower(strings.TrimSpace(r.PathValue("domain")))
	if !validDomainRe.MatchString(domain) {
		h.writeErr(w, r, http.StatusBadRequest, "federation.invalid_input")
		return
	}
	if err := h.Store.DeleteDomainPolicy(r.Context(), domain); err != nil {
		if errors.Is(err, api.ErrNotFound) {
			h.writeErr(w, r, http.StatusNotFound, "federation.not_found")
			return
		}
		h.writeErr(w, r, http.StatusServiceUnavailable, "federation.unavailable")
		return
	}

	// Audit recorder handles its own durability alerts; do not mask a committed domain policy deletion.
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  auditDomainDelete,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("federation_domain", domain),
		Outcome: audit.Succeeded,
	})
	h.Responder.NoContent(w, r)
}

func (h Handlers) adminListActors(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "federation.unavailable")
		return
	}
	q := r.URL.Query()
	pg, errs := transport.ParseOffsetPage(q, 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "federation.invalid_input", errs...)
		return
	}
	var enabledPtr *bool
	if raw := strings.ToLower(strings.TrimSpace(q.Get("enabled"))); raw != "" {
		switch raw {
		case "true", "1":
			v := true
			enabledPtr = &v
		case "false", "0":
			v := false
			enabledPtr = &v
		default:
			h.writeErr(w, r, http.StatusUnprocessableEntity, "federation.invalid_input")
			return
		}
	}
	actors, total, err := h.Store.ListActors(r.Context(), api.AdminListActorsQuery{
		Enabled:  enabledPtr,
		Query:    strings.TrimSpace(q.Get("q")),
		Page:     pg.Page,
		PageSize: pg.PageSize,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "federation.unavailable")
		return
	}
	cfg := h.settings(r.Context())
	items := make([]adminActorDTO, 0, len(actors))
	for _, a := range actors {
		followers, _ := h.Store.CountFollowers(r.Context(), a.Handle)
		outbox, _ := h.Store.CountOutboxActivities(r.Context(), a.Handle)
		items = append(items, adminActorDTO{
			AccountID:     a.AccountID,
			UID:           a.UID,
			Handle:        a.Handle,
			DisplayName:   a.DisplayName,
			Summary:       a.Summary,
			Enabled:       a.Enabled,
			ActorURI:      engine.ActorURI(cfg.InstanceDomain, a.Handle),
			DID:           a.DID,
			FollowerCount: followers,
			OutboxCount:   outbox,
			CreatedAt:     a.CreatedAt,
			UpdatedAt:     a.UpdatedAt,
		})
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

func (h Handlers) adminDisableActor(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "federation.unavailable")
		return
	}
	handle := strings.ToLower(strings.TrimSpace(r.PathValue("handle")))
	if handle == "" || !validHandleRe.MatchString(handle) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "federation.invalid_input")
		return
	}
	rec, err := h.Store.DisableActorByHandle(r.Context(), handle, h.nowMillis())
	if err != nil {
		if errors.Is(err, api.ErrNotFound) {
			h.writeErr(w, r, http.StatusNotFound, "federation.not_found")
			return
		}
		h.writeErr(w, r, http.StatusServiceUnavailable, "federation.unavailable")
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  auditActorDisable,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("federation_actor", rec.Handle),
		Outcome: audit.Succeeded,
	})
	cfg := h.settings(r.Context())
	followers, _ := h.Store.CountFollowers(r.Context(), rec.Handle)
	outbox, _ := h.Store.CountOutboxActivities(r.Context(), rec.Handle)
	h.Responder.OK(w, r, adminActorDTO{
		AccountID:     rec.AccountID,
		UID:           rec.UID,
		Handle:        rec.Handle,
		DisplayName:   rec.DisplayName,
		Summary:       rec.Summary,
		Enabled:       rec.Enabled,
		ActorURI:      engine.ActorURI(cfg.InstanceDomain, rec.Handle),
		DID:           rec.DID,
		FollowerCount: followers,
		OutboxCount:   outbox,
		CreatedAt:     rec.CreatedAt,
		UpdatedAt:     rec.UpdatedAt,
	})
}
