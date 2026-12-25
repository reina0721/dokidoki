// Package httpapi implements HTTP transport handlers for webhooks, official bots,
// and RSS/Atom/JSON Feed syndication owned by domains.openplatform.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/openplatform/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/openplatform/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/openplatform/internal/dispatcher"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/openplatform/internal/locales"
)

const (
	permOpenPlatformManage = "admin.openplatform.manage"
	maxRequestBodyBytes    = 1 << 20
	maxNameRunes           = 100
	maxSummaryRunes        = 500
	maxArgsRunes           = 1000
)

var (
	validHandleRe  = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{1,39}$`)
	validCommandRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)
	validRefRe     = regexp.MustCompile(`^[a-zA-Z0-9._:@-]{1,128}$`)

	auditWebhookCreate  = audit.Define("openplatform.webhook.create")
	auditWebhookUpdate  = audit.Define("openplatform.webhook.update")
	auditWebhookDelete  = audit.Define("openplatform.webhook.delete")
	auditWebhookTest    = audit.Define("openplatform.webhook.test")
	auditBotCreate      = audit.Define("openplatform.bot.create")
	auditBotUpdate      = audit.Define("openplatform.bot.update")
	auditBotDelete      = audit.Define("openplatform.bot.delete")
	auditBotCommand         = audit.Define("openplatform.bot.command")
	auditFeedItemCreate     = audit.Define("openplatform.feed_item.create")
	auditFeedItemDelete     = audit.Define("openplatform.feed_item.delete")
	auditAdminWebhookUpdate = audit.Define("openplatform.admin.webhook.update")
)

// Guard structurally matches sessionguard.decisions@1.
type Guard interface {
	Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

// Handlers binds all HTTP endpoints owned by domains.openplatform.
type Handlers struct {
	Circles    api.CircleAuthority
	Store      api.Store
	Dispatcher api.Dispatcher
	RuntimeCfg runtimecfg.Reader
	Guard      Guard
	Responder  transport.Responder
	Audit      audit.Recorder
	Admission  admission.Policy
	Clock      clock.Source
	Random     io.Reader
}

// Register contributes all HTTP endpoints owned by domains.openplatform.
func (h Handlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		// Creator Webhooks
		{Method: http.MethodGet, Path: "/api/v1/me/webhooks", PATScope: "webhooks:manage", Handle: h.Guard.RequireActiveSession(h.listMyWebhooks)},
		{Method: http.MethodPost, Path: "/api/v1/me/webhooks", PATScope: "webhooks:manage", Handle: h.Guard.RequireActiveSession(h.createMyWebhook)},
		{Method: http.MethodPatch, Path: "/api/v1/me/webhooks/{webhookId}", PATScope: "webhooks:manage", Handle: h.Guard.RequireActiveSession(h.patchMyWebhook)},
		{Method: http.MethodDelete, Path: "/api/v1/me/webhooks/{webhookId}", PATScope: "webhooks:manage", Handle: h.Guard.RequireActiveSession(h.deleteMyWebhook)},
		{Method: http.MethodPost, Path: "/api/v1/me/webhooks/{webhookId}/test", PATScope: "webhooks:manage", Handle: h.Guard.RequireActiveSession(h.testMyWebhook)},
		{Method: http.MethodGet, Path: "/api/v1/me/webhooks/{webhookId}/deliveries", PATScope: "webhooks:manage", Handle: h.Guard.RequireActiveSession(h.listMyWebhookDeliveries)},

		// Circle Webhooks
		{Method: http.MethodGet, Path: "/api/v1/circles/{circleId}/webhooks", PATScope: "webhooks:manage", Handle: h.Guard.RequireActiveSession(h.listCircleWebhooks)},
		{Method: http.MethodPost, Path: "/api/v1/circles/{circleId}/webhooks", PATScope: "webhooks:manage", Handle: h.Guard.RequireActiveSession(h.createCircleWebhook)},
		{Method: http.MethodDelete, Path: "/api/v1/circles/{circleId}/webhooks/{webhookId}", PATScope: "webhooks:manage", Handle: h.Guard.RequireActiveSession(h.deleteCircleWebhook)},

		// Official Bots & Slash-Command Gateway
		{Method: http.MethodGet, Path: "/api/v1/admin/webhooks", Permission: permOpenPlatformManage, Handle: h.Guard.RequirePermission(permOpenPlatformManage, h.adminListWebhooks)},
		{Method: http.MethodPatch, Path: "/api/v1/admin/webhooks/{webhookId}", Permission: permOpenPlatformManage, Handle: h.Guard.RequirePermission(permOpenPlatformManage, h.adminPatchWebhook)},
		{Method: http.MethodGet, Path: "/api/v1/admin/bots", Permission: permOpenPlatformManage, Handle: h.Guard.RequirePermission(permOpenPlatformManage, h.adminListBots)},
		{Method: http.MethodPost, Path: "/api/v1/admin/bots", Permission: permOpenPlatformManage, Handle: h.Guard.RequirePermission(permOpenPlatformManage, h.adminCreateBot)},
		{Method: http.MethodPatch, Path: "/api/v1/admin/bots/{botId}", Permission: permOpenPlatformManage, Handle: h.Guard.RequirePermission(permOpenPlatformManage, h.adminPatchBot)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/bots/{botId}", Permission: permOpenPlatformManage, Handle: h.Guard.RequirePermission(permOpenPlatformManage, h.adminDeleteBot)},
		{Method: http.MethodGet, Path: "/api/v1/bots", Handle: h.Guard.Optional(h.listPublicBots)},
		{Method: http.MethodPost, Path: "/api/v1/bots/{botId}/commands", Handle: h.Guard.RequireActiveSession(h.invokeBotCommand)},

		// Standard Syndication Feeds
		{Method: http.MethodGet, Path: "/api/v1/feeds/users/{uid}/{format}", Handle: h.Guard.Optional(h.getUserFeed)},
		{Method: http.MethodGet, Path: "/api/v1/feeds/anthologies/{anthologyId}/{format}", Handle: h.Guard.Optional(h.getAnthologyFeed)},
		{Method: http.MethodGet, Path: "/api/v1/feeds/circles/{circleId}/{format}", Handle: h.Guard.Optional(h.getCircleFeed)},
		{Method: http.MethodGet, Path: "/api/v1/feeds/tags/{tagId}/{format}", Handle: h.Guard.Optional(h.getTagFeed)},
		{Method: http.MethodGet, Path: "/api/v1/admin/feeds/items", Permission: permOpenPlatformManage, Handle: h.Guard.RequirePermission(permOpenPlatformManage, h.adminListFeedItems)},
		{Method: http.MethodPost, Path: "/api/v1/admin/feeds/items", Permission: permOpenPlatformManage, Handle: h.Guard.RequirePermission(permOpenPlatformManage, h.adminUpsertFeedItem)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/feeds/items/{itemId}", Permission: permOpenPlatformManage, Handle: h.Guard.RequirePermission(permOpenPlatformManage, h.adminDeleteFeedItem)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "openplatform"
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

func (h Handlers) admitWrite(w http.ResponseWriter, r *http.Request, subject string) (func(), bool) {
	release, allowed, retrySec := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(subject))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retrySec, "openplatform.rate_limited", nil)
		return nil, false
	}
	return release, true
}

func (h Handlers) decodeRequiredJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Body == nil {
		h.writeErr(w, r, http.StatusBadRequest, "openplatform.invalid_input")
		return false
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxRequestBodyBytes))
	if err != nil || len(strings.TrimSpace(string(raw))) == 0 {
		h.writeErr(w, r, http.StatusBadRequest, "openplatform.invalid_input")
		return false
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		h.writeErr(w, r, http.StatusBadRequest, "openplatform.invalid_input")
		return false
	}
	return true
}

func normalizeWebhookEvents(raw []string) ([]string, bool) {
	supported := dispatcher.SupportedWebhookEvents()
	out := make([]string, 0, len(raw))
	for _, ev := range raw {
		trimmed := strings.TrimSpace(ev)
		if trimmed == "" || !slices.Contains(supported, trimmed) {
			return nil, false
		}
		if !slices.Contains(out, trimmed) {
			out = append(out, trimmed)
		}
	}
	return out, len(out) > 0
}

func normalizeBotCommands(raw []string) ([]string, bool) {
	out := make([]string, 0, len(raw))
	for _, c := range raw {
		cmd := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(c), "/"))
		if !validCommandRe.MatchString(cmd) {
			return nil, false
		}
		if !slices.Contains(out, cmd) {
			out = append(out, cmd)
		}
	}
	return out, len(out) > 0
}

// --- Creator Webhooks ---

func (h Handlers) listMyWebhooks(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		return
	}
	hooks, err := h.Store.ListWebhooks(r.Context(), api.OwnerCreator, p.AccountID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		return
	}
	items := make([]webhookDTO, 0, len(hooks))
	for _, hk := range hooks {
		items = append(items, toWebhookDTO(hk))
	}
	h.Responder.OK(w, r, webhookListResponse{Items: items})
}

func (h Handlers) createMyWebhook(w http.ResponseWriter, r *http.Request, p access.Principal) {
	h.createWebhook(w, r, p, api.OwnerCreator, p.AccountID)
}

func (h Handlers) createWebhook(w http.ResponseWriter, r *http.Request, p access.Principal, ownerType, ownerID string) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitWrite(w, r, p.AccountID)
	if !ok {
		return
	}
	defer release()

	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		return
	}
	cfg := h.settings(r.Context())
	if !cfg.WebhooksEnabled {
		h.writeErr(w, r, http.StatusForbidden, "openplatform.webhooks_disabled")
		return
	}

	var req createWebhookRequest
	if !h.decodeRequiredJSON(w, r, &req) {
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || utf8.RuneCountInString(name) > maxNameRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "openplatform.invalid_input")
		return
	}
	targetURL := strings.TrimSpace(req.TargetURL)
	if err := dispatcher.ValidatePublicHTTPSURL(targetURL); err != nil {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "openplatform.invalid_url")
		return
	}
	events, validEvents := normalizeWebhookEvents(req.Events)
	if !validEvents {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "openplatform.invalid_events")
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	secret, err := dispatcher.GenerateSigningSecret(h.Random)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		return
	}

	maxAllowed := cfg.MaxWebhooksPerCreator
	if ownerType == api.OwnerCircle {
		maxAllowed = cfg.MaxWebhooksPerCircle
	}

	rec, err := h.Store.CreateWebhook(r.Context(), api.CreateWebhookInput{
		OwnerType:        ownerType,
		OwnerID:          ownerID,
		CreatorAccountID: p.AccountID,
		Name:             name,
		TargetURL:        targetURL,
		Events:           events,
		SigningSecret:    secret,
		Enabled:          enabled,
		MaxAllowed:       maxAllowed,
		Now:              h.nowMillis(),
	})
	if err != nil {
		if errors.Is(err, api.ErrLimitReached) {
			h.writeErr(w, r, http.StatusConflict, "openplatform.limit_reached")
			return
		}
		if errors.Is(err, api.ErrDuplicate) {
			h.writeErr(w, r, http.StatusConflict, "openplatform.duplicate")
			return
		}
		h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		return
	}

	// Audit recorder handles its own durability alerts; do not mask a committed webhook creation.
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  auditWebhookCreate,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("webhook", rec.WebhookID),
		Outcome: audit.Succeeded,
	})

	h.Responder.Created(w, r, createWebhookResponse{
		Webhook:       toWebhookDTO(rec),
		SigningSecret: secret,
	})
}

func (h Handlers) patchMyWebhook(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitWrite(w, r, p.AccountID)
	if !ok {
		return
	}
	defer release()

	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		return
	}
	webhookID := strings.TrimSpace(r.PathValue("webhookId"))
	if webhookID == "" {
		h.writeErr(w, r, http.StatusBadRequest, "openplatform.invalid_input")
		return
	}
	if r.Body == nil {
		h.writeErr(w, r, http.StatusBadRequest, "openplatform.invalid_input")
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxRequestBodyBytes))
	if err != nil || len(strings.TrimSpace(string(raw))) == 0 {
		h.writeErr(w, r, http.StatusBadRequest, "openplatform.invalid_input")
		return
	}
	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal(raw, &rawMap); err != nil {
		h.writeErr(w, r, http.StatusBadRequest, "openplatform.invalid_input")
		return
	}
	var req patchWebhookRequest
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		h.writeErr(w, r, http.StatusBadRequest, "openplatform.invalid_input")
		return
	}
	_, req.HasEvents = rawMap["events"]

	upd := api.UpdateWebhookInput{Now: h.nowMillis()}
	if req.Name != nil {
		n := strings.TrimSpace(*req.Name)
		if n == "" || utf8.RuneCountInString(n) > maxNameRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "openplatform.invalid_input")
			return
		}
		upd.Name = &n
	}
	if req.TargetURL != nil {
		u := strings.TrimSpace(*req.TargetURL)
		if err := dispatcher.ValidatePublicHTTPSURL(u); err != nil {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "openplatform.invalid_url")
			return
		}
		upd.TargetURL = &u
	}
	if req.HasEvents {
		events, valid := normalizeWebhookEvents(req.Events)
		if !valid {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "openplatform.invalid_events")
			return
		}
		upd.Events = events
		upd.HasEvents = true
	}
	if req.Enabled != nil {
		upd.Enabled = req.Enabled
	}

	rec, err := h.Store.UpdateWebhook(r.Context(), webhookID, api.OwnerCreator, p.AccountID, upd)
	if err != nil {
		if errors.Is(err, api.ErrNotFound) {
			h.writeErr(w, r, http.StatusNotFound, "openplatform.not_found")
			return
		}
		h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		return
	}

	// Audit recorder handles its own durability alerts; do not mask a committed webhook update.
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  auditWebhookUpdate,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("webhook", rec.WebhookID),
		Outcome: audit.Succeeded,
	})

	h.Responder.OK(w, r, toWebhookDTO(rec))
}

func (h Handlers) deleteMyWebhook(w http.ResponseWriter, r *http.Request, p access.Principal) {
	h.deleteWebhook(w, r, p, api.OwnerCreator, p.AccountID)
}

func (h Handlers) deleteWebhook(w http.ResponseWriter, r *http.Request, p access.Principal, ownerType, ownerID string) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitWrite(w, r, p.AccountID)
	if !ok {
		return
	}
	defer release()

	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		return
	}
	webhookID := strings.TrimSpace(r.PathValue("webhookId"))
	if webhookID == "" {
		h.writeErr(w, r, http.StatusBadRequest, "openplatform.invalid_input")
		return
	}
	if err := h.Store.DeleteWebhook(r.Context(), webhookID, ownerType, ownerID); err != nil {
		if errors.Is(err, api.ErrNotFound) {
			h.writeErr(w, r, http.StatusNotFound, "openplatform.not_found")
			return
		}
		h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		return
	}

	// Audit recorder handles its own durability alerts; do not mask a committed webhook deletion.
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  auditWebhookDelete,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("webhook", webhookID),
		Outcome: audit.Succeeded,
	})
	h.Responder.NoContent(w, r)
}

func (h Handlers) testMyWebhook(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitWrite(w, r, p.AccountID)
	if !ok {
		return
	}
	defer release()

	if h.Store == nil || h.Dispatcher == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		return
	}
	webhookID := strings.TrimSpace(r.PathValue("webhookId"))
	hook, found, err := h.Store.GetWebhook(r.Context(), webhookID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		return
	}
	if !found || hook.OwnerType != api.OwnerCreator || hook.OwnerID != p.AccountID {
		h.writeErr(w, r, http.StatusNotFound, "openplatform.not_found")
		return
	}

	del, err := h.Dispatcher.TriggerPing(r.Context(), hook)
	if err != nil {
		if errors.Is(err, api.ErrFeatureDisabled) {
			h.writeErr(w, r, http.StatusForbidden, "openplatform.webhooks_disabled")
			return
		}
		h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		return
	}

	// Audit recorder handles its own durability alerts; do not mask a committed test ping.
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  auditWebhookTest,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("webhook", hook.WebhookID),
		Outcome: audit.Succeeded,
	})
	h.Responder.Created(w, r, toDeliveryDTO(del))
}

func (h Handlers) listMyWebhookDeliveries(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		return
	}
	webhookID := strings.TrimSpace(r.PathValue("webhookId"))
	hook, found, err := h.Store.GetWebhook(r.Context(), webhookID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		return
	}
	if !found || hook.OwnerType != api.OwnerCreator || hook.OwnerID != p.AccountID {
		h.writeErr(w, r, http.StatusNotFound, "openplatform.not_found")
		return
	}
	limit := 50
	if rawLimit := strings.TrimSpace(r.URL.Query().Get("limit")); rawLimit != "" {
		if parsed, parseErr := strconv.Atoi(rawLimit); parseErr == nil && parsed > 0 && parsed <= 100 {
			limit = parsed
		}
	}
	deliveries, err := h.Store.ListDeliveries(r.Context(), webhookID, limit)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		return
	}
	items := make([]deliveryDTO, 0, len(deliveries))
	for _, d := range deliveries {
		items = append(items, toDeliveryDTO(d))
	}
	h.Responder.OK(w, r, deliveryListResponse{Items: items})
}

// --- Circle Webhooks ---

func (h Handlers) requireCircleAdmin(w http.ResponseWriter, r *http.Request, p access.Principal) (string, bool) {
	w.Header().Set("Cache-Control", "no-store")
	circleID := strings.TrimSpace(r.PathValue("circleId"))
	if !validRefRe.MatchString(circleID) {
		h.writeErr(w, r, http.StatusBadRequest, "openplatform.invalid_input")
		return "", false
	}
	if h.Store == nil || h.Circles == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		return "", false
	}
	active, admin, err := h.Circles.CheckCircleAdmin(r.Context(), circleID, p.AccountID)
	switch {
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
	case !active:
		h.writeErr(w, r, http.StatusNotFound, "openplatform.not_found")
	case !admin:
		h.writeErr(w, r, http.StatusForbidden, "openplatform.forbidden")
	default:
		return circleID, true
	}
	return "", false
}

func (h Handlers) listCircleWebhooks(w http.ResponseWriter, r *http.Request, p access.Principal) {
	circleID, ok := h.requireCircleAdmin(w, r, p)
	if !ok {
		return
	}
	hooks, err := h.Store.ListWebhooks(r.Context(), api.OwnerCircle, circleID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		return
	}
	items := make([]webhookDTO, 0, len(hooks))
	for _, hk := range hooks {
		items = append(items, toWebhookDTO(hk))
	}
	h.Responder.OK(w, r, webhookListResponse{Items: items})
}

func (h Handlers) createCircleWebhook(w http.ResponseWriter, r *http.Request, p access.Principal) {
	circleID, ok := h.requireCircleAdmin(w, r, p)
	if !ok {
		return
	}
	h.createWebhook(w, r, p, api.OwnerCircle, circleID)
}

func (h Handlers) deleteCircleWebhook(w http.ResponseWriter, r *http.Request, p access.Principal) {
	circleID, ok := h.requireCircleAdmin(w, r, p)
	if !ok {
		return
	}
	h.deleteWebhook(w, r, p, api.OwnerCircle, circleID)
}

// --- Official Bots & Slash Commands ---

func (h Handlers) adminListBots(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		return
	}
	bots, err := h.Store.ListBots(r.Context(), false)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		return
	}
	items := make([]botDTO, 0, len(bots))
	for _, b := range bots {
		items = append(items, toBotDTO(b, true))
	}
	h.Responder.OK(w, r, botListResponse{Items: items})
}

func (h Handlers) adminCreateBot(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		return
	}
	var req createBotRequest
	if !h.decodeRequiredJSON(w, r, &req) {
		return
	}
	handle := strings.TrimSpace(req.Handle)
	if !validHandleRe.MatchString(handle) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "openplatform.invalid_input")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = handle
	}
	if utf8.RuneCountInString(name) > maxNameRunes || utf8.RuneCountInString(req.Description) > maxSummaryRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "openplatform.invalid_input")
		return
	}
	callbackURL := strings.TrimSpace(req.CallbackURL)
	if callbackURL != "" {
		if err := dispatcher.ValidatePublicHTTPSURL(callbackURL); err != nil {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "openplatform.invalid_url")
			return
		}
	}
	cmds, okCmds := normalizeBotCommands(req.AllowedCommands)
	if !okCmds {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "openplatform.invalid_input")
		return
	}
	secret := strings.TrimSpace(req.SigningSecret)
	if secret == "" && callbackURL != "" {
		var genErr error
		secret, genErr = dispatcher.GenerateSigningSecret(h.Random)
		if genErr != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
			return
		}
	}
	active := true
	if req.Active != nil {
		active = *req.Active
	}
	rec, err := h.Store.CreateBot(r.Context(), api.CreateBotInput{
		Handle:          handle,
		Name:            name,
		Summary:         strings.TrimSpace(req.Description),
		CallbackURL:     callbackURL,
		SigningSecret:   secret,
		AllowedCommands: cmds,
		Active:          active,
		CreatedBy:       p.AccountID,
		Now:             h.nowMillis(),
	})
	if err != nil {
		if errors.Is(err, api.ErrDuplicate) {
			h.writeErr(w, r, http.StatusConflict, "openplatform.duplicate")
			return
		}
		h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		return
	}

	// Audit recorder handles its own durability alerts; do not mask a committed bot registration.
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  auditBotCreate,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("bot", rec.BotID),
		Outcome: audit.Succeeded,
	})
	h.Responder.Created(w, r, createBotResponse{
		Bot:           toBotDTO(rec, true),
		SigningSecret: secret,
	})
}

func (h Handlers) adminPatchBot(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		return
	}
	botID := strings.TrimSpace(r.PathValue("botId"))
	if botID == "" || r.Body == nil {
		h.writeErr(w, r, http.StatusBadRequest, "openplatform.invalid_input")
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxRequestBodyBytes))
	if err != nil || len(strings.TrimSpace(string(raw))) == 0 {
		h.writeErr(w, r, http.StatusBadRequest, "openplatform.invalid_input")
		return
	}
	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal(raw, &rawMap); err != nil {
		h.writeErr(w, r, http.StatusBadRequest, "openplatform.invalid_input")
		return
	}
	var req patchBotRequest
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		h.writeErr(w, r, http.StatusBadRequest, "openplatform.invalid_input")
		return
	}
	_, hasCommands := rawMap["allowedCommands"]

	upd := api.UpdateBotInput{Now: h.nowMillis()}
	if req.Name != nil {
		n := strings.TrimSpace(*req.Name)
		if n == "" || utf8.RuneCountInString(n) > maxNameRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "openplatform.invalid_input")
			return
		}
		upd.Name = &n
	}
	if req.Description != nil {
		d := strings.TrimSpace(*req.Description)
		if utf8.RuneCountInString(d) > maxSummaryRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "openplatform.invalid_input")
			return
		}
		upd.Summary = &d
	}
	if req.CallbackURL != nil {
		u := strings.TrimSpace(*req.CallbackURL)
		if u != "" {
			if err := dispatcher.ValidatePublicHTTPSURL(u); err != nil {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "openplatform.invalid_url")
				return
			}
		}
		upd.CallbackURL = &u
	}
	if hasCommands {
		cmds, okCmds := normalizeBotCommands(req.AllowedCommands)
		if !okCmds {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "openplatform.invalid_input")
			return
		}
		upd.AllowedCommands = cmds
		upd.HasCommands = true
	}
	if req.Active != nil {
		upd.Active = req.Active
	}
	var rotatedSecret string
	if req.RotateSecret {
		sec, genErr := dispatcher.GenerateSigningSecret(h.Random)
		if genErr != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
			return
		}
		rotatedSecret = sec
		upd.SigningSecret = &sec
	}

	rec, err := h.Store.UpdateBot(r.Context(), botID, upd)
	if err != nil {
		if errors.Is(err, api.ErrNotFound) {
			h.writeErr(w, r, http.StatusNotFound, "openplatform.not_found")
			return
		}
		h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		return
	}

	// Audit recorder handles its own durability alerts; do not mask a committed bot update.
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  auditBotUpdate,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("bot", rec.BotID),
		Outcome: audit.Succeeded,
	})
	dto := toBotDTO(rec, true)
	if rotatedSecret != "" {
		dto.SigningSecret = rotatedSecret
	}
	h.Responder.OK(w, r, dto)
}

func (h Handlers) adminDeleteBot(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		return
	}
	botID := strings.TrimSpace(r.PathValue("botId"))
	if botID == "" {
		h.writeErr(w, r, http.StatusBadRequest, "openplatform.invalid_input")
		return
	}
	if err := h.Store.DeleteBot(r.Context(), botID); err != nil {
		if errors.Is(err, api.ErrNotFound) {
			h.writeErr(w, r, http.StatusNotFound, "openplatform.not_found")
			return
		}
		h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		return
	}

	// Audit recorder handles its own durability alerts; do not mask a committed bot deletion.
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  auditBotDelete,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("bot", botID),
		Outcome: audit.Succeeded,
	})
	h.Responder.NoContent(w, r)
}

func (h Handlers) listPublicBots(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		return
	}
	cfg := h.settings(r.Context())
	if !cfg.BotsEnabled {
		h.writeErr(w, r, http.StatusForbidden, "openplatform.bots_disabled")
		return
	}
	bots, err := h.Store.ListBots(r.Context(), true)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		return
	}
	items := make([]botDTO, 0, len(bots))
	for _, b := range bots {
		items = append(items, toBotDTO(b, false))
	}
	h.Responder.OK(w, r, botListResponse{Items: items})
}

func (h Handlers) invokeBotCommand(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitWrite(w, r, p.AccountID)
	if !ok {
		return
	}
	defer release()

	if h.Dispatcher == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		return
	}
	botID := strings.TrimSpace(r.PathValue("botId"))
	if botID == "" {
		h.writeErr(w, r, http.StatusBadRequest, "openplatform.invalid_input")
		return
	}
	var req invokeBotCommandRequest
	if !h.decodeRequiredJSON(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Command) == "" || utf8.RuneCountInString(req.Args) > maxArgsRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "openplatform.invalid_input")
		return
	}

	inv, err := h.Dispatcher.InvokeBotCommand(r.Context(), api.InvokeBotCommandInput{
		BotID:          botID,
		ActorAccountID: p.AccountID,
		ActorUID:       p.UID,
		Command:        req.Command,
		Args:           strings.TrimSpace(req.Args),
		ContextType:    strings.TrimSpace(req.ContextType),
		ContextID:      strings.TrimSpace(req.ContextID),
	})
	if err != nil {
		switch {
		case errors.Is(err, api.ErrFeatureDisabled):
			h.writeErr(w, r, http.StatusForbidden, "openplatform.bots_disabled")
		case errors.Is(err, api.ErrNotFound):
			h.writeErr(w, r, http.StatusNotFound, "openplatform.not_found")
		case errors.Is(err, api.ErrBotInactive):
			h.writeErr(w, r, http.StatusForbidden, "openplatform.bot_inactive")
		case errors.Is(err, api.ErrUnsupportedCommand):
			h.writeErr(w, r, http.StatusUnprocessableEntity, "openplatform.command_unsupported")
		default:
			h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		}
		return
	}

	// Audit recorder handles its own durability alerts; do not mask a committed bot command.
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  auditBotCommand,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("bot_command", inv.InvocationID),
		Outcome: audit.Succeeded,
	})
	h.Responder.Created(w, r, botCommandResponse{
		InvocationID: inv.InvocationID,
		BotID:        inv.BotID,
		BotHandle:    inv.BotHandle,
		Command:      inv.Command,
		Status:       inv.Status,
		StatusCode:   inv.StatusCode,
		Output:       inv.OutputText,
		LatencyMs:    inv.LatencyMs,
		CreatedAt:    inv.CreatedAt,
	})
}

// --- Standard Syndication Feeds ---

func (h Handlers) getUserFeed(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	h.serveFeed(w, r, api.FeedScopeUser, r.PathValue("uid"), r.PathValue("format"))
}

func (h Handlers) getAnthologyFeed(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	h.serveFeed(w, r, api.FeedScopeAnthology, r.PathValue("anthologyId"), r.PathValue("format"))
}

func (h Handlers) getCircleFeed(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	h.serveFeed(w, r, api.FeedScopeCircle, r.PathValue("circleId"), r.PathValue("format"))
}

func (h Handlers) getTagFeed(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	h.serveFeed(w, r, api.FeedScopeTag, r.PathValue("tagId"), r.PathValue("format"))
}

func (h Handlers) serveFeed(w http.ResponseWriter, r *http.Request, scope, ref, format string) {
	if h.Dispatcher == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		return
	}
	trimmedRef := strings.TrimSpace(ref)
	if !validRefRe.MatchString(trimmedRef) {
		h.writeErr(w, r, http.StatusBadRequest, "openplatform.invalid_input")
		return
	}
	rendered, err := h.Dispatcher.RenderFeed(r.Context(), scope, trimmedRef, format)
	if err != nil {
		switch {
		case errors.Is(err, api.ErrFeatureDisabled):
			h.writeErr(w, r, http.StatusForbidden, "openplatform.feeds_disabled")
		case errors.Is(err, api.ErrUnsupportedFormat):
			h.writeErr(w, r, http.StatusBadRequest, "openplatform.invalid_format")
		default:
			h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		}
		return
	}

	w.Header().Set("ETag", rendered.ETag)
	w.Header().Set("Cache-Control", "public, max-age=300")
	if strings.TrimSpace(r.Header.Get("If-None-Match")) == rendered.ETag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", rendered.ContentType)
	w.WriteHeader(http.StatusOK)
	// Client disconnect mid-write is a standard network condition after headers are committed.
	_, _ = w.Write(rendered.Body)
}

func (h Handlers) adminUpsertFeedItem(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		return
	}
	var req seedFeedItemRequest
	if !h.decodeRequiredJSON(w, r, &req) {
		return
	}
	scope := strings.ToLower(strings.TrimSpace(req.Scope))
	switch scope {
	case api.FeedScopeUser, api.FeedScopeAnthology, api.FeedScopeCircle, api.FeedScopeTag:
	default:
		h.writeErr(w, r, http.StatusUnprocessableEntity, "openplatform.invalid_input")
		return
	}
	scopeRef := strings.TrimSpace(req.ScopeRef)
	title := strings.TrimSpace(req.Title)
	if !validRefRe.MatchString(scopeRef) || title == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "openplatform.invalid_input")
		return
	}
	now := h.nowMillis()
	pub := now
	if req.PublishedAt != nil && *req.PublishedAt > 0 {
		pub = *req.PublishedAt
	}
	rec, err := h.Store.UpsertSyndicationItem(r.Context(), api.SyndicationRecord{
		ItemID:      strings.TrimSpace(req.ItemID),
		Scope:       scope,
		ScopeRef:    scopeRef,
		Title:       title,
		Summary:     strings.TrimSpace(req.Summary),
		ContentHTML: req.ContentHTML,
		LinkPath:    strings.TrimSpace(req.LinkPath),
		AuthorName:  strings.TrimSpace(req.AuthorName),
		VideoRef:    strings.TrimSpace(req.VideoRef),
		PublishedAt: pub,
		UpdatedAt:   now,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		return
	}

	// Audit recorder handles its own durability alerts; do not mask a committed feed item write.
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  auditFeedItemCreate,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("feed_item", rec.ItemID),
		Outcome: audit.Succeeded,
	})
	h.Responder.Created(w, r, seedFeedItemResponse{
		ItemID:      rec.ItemID,
		Scope:       rec.Scope,
		ScopeRef:    rec.ScopeRef,
		Title:       rec.Title,
		LinkPath:    rec.LinkPath,
		PublishedAt: rec.PublishedAt,
	})
}

func (h Handlers) adminListWebhooks(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		return
	}
	q := r.URL.Query()
	pg, errs := transport.ParseOffsetPage(q, 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "openplatform.invalid_input", errs...)
		return
	}
	ownerType := strings.ToLower(strings.TrimSpace(q.Get("ownerType")))
	switch ownerType {
	case "", "all", api.OwnerCreator, api.OwnerCircle:
	default:
		h.writeErr(w, r, http.StatusUnprocessableEntity, "openplatform.invalid_input")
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
			h.writeErr(w, r, http.StatusUnprocessableEntity, "openplatform.invalid_input")
			return
		}
	}
	hooks, total, err := h.Store.ListAdminWebhooks(r.Context(), api.AdminListWebhooksQuery{
		OwnerType: ownerType,
		Enabled:   enabledPtr,
		Query:     strings.TrimSpace(q.Get("q")),
		Page:      pg.Page,
		PageSize:  pg.PageSize,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		return
	}
	items := make([]adminWebhookDTO, 0, len(hooks))
	for _, hk := range hooks {
		dto := adminWebhookDTO{webhookDTO: toWebhookDTO(hk)}
		if dels, dErr := h.Store.ListDeliveries(r.Context(), hk.WebhookID, 20); dErr == nil && len(dels) > 0 {
			dto.LastDeliveryStatus = dels[0].Status
			dto.LastStatusCode = dels[0].StatusCode
			dto.LastDeliveredAt = dels[0].DeliveredAt
			for _, d := range dels {
				switch d.Status {
				case api.DeliveryStatusFailed:
					dto.FailedCount++
				case api.DeliveryStatusRetrying:
					dto.RetryingCount++
				case api.DeliveryStatusSucceeded:
					dto.SucceededCount++
				}
			}
		}
		items = append(items, dto)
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

func (h Handlers) adminPatchWebhook(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		return
	}
	webhookID := strings.TrimSpace(r.PathValue("webhookId"))
	if webhookID == "" {
		h.writeErr(w, r, http.StatusBadRequest, "openplatform.invalid_input")
		return
	}
	var req adminPatchWebhookRequest
	if !h.decodeRequiredJSON(w, r, &req) {
		return
	}
	if req.Enabled == nil {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "openplatform.invalid_input")
		return
	}
	rec, err := h.Store.AdminUpdateWebhookEnabled(r.Context(), webhookID, *req.Enabled, h.nowMillis())
	if err != nil {
		if errors.Is(err, api.ErrNotFound) {
			h.writeErr(w, r, http.StatusNotFound, "openplatform.not_found")
			return
		}
		h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  auditAdminWebhookUpdate,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("webhook", rec.WebhookID),
		Outcome: audit.Succeeded,
	})
	h.Responder.OK(w, r, toWebhookDTO(rec))
}

func (h Handlers) adminListFeedItems(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		return
	}
	q := r.URL.Query()
	pg, errs := transport.ParseOffsetPage(q, 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "openplatform.invalid_input", errs...)
		return
	}
	scope := strings.ToLower(strings.TrimSpace(q.Get("scope")))
	switch scope {
	case "", "all", api.FeedScopeUser, api.FeedScopeAnthology, api.FeedScopeCircle, api.FeedScopeTag:
	default:
		h.writeErr(w, r, http.StatusUnprocessableEntity, "openplatform.invalid_input")
		return
	}
	rows, total, err := h.Store.ListAdminSyndicationItems(r.Context(), api.AdminListFeedItemsQuery{
		Scope:    scope,
		ScopeRef: strings.TrimSpace(q.Get("scopeRef")),
		Query:    strings.TrimSpace(q.Get("q")),
		Page:     pg.Page,
		PageSize: pg.PageSize,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		return
	}
	items := make([]feedItemDTO, 0, len(rows))
	for _, rec := range rows {
		items = append(items, feedItemDTO{
			ItemID:      rec.ItemID,
			Scope:       rec.Scope,
			ScopeRef:    rec.ScopeRef,
			Title:       rec.Title,
			Summary:     rec.Summary,
			LinkPath:    rec.LinkPath,
			AuthorName:  rec.AuthorName,
			VideoRef:    rec.VideoRef,
			PublishedAt: rec.PublishedAt,
			UpdatedAt:   rec.UpdatedAt,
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

func (h Handlers) adminDeleteFeedItem(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		return
	}
	itemID := strings.TrimSpace(r.PathValue("itemId"))
	if itemID == "" {
		h.writeErr(w, r, http.StatusBadRequest, "openplatform.invalid_input")
		return
	}
	if err := h.Store.DeleteSyndicationItem(r.Context(), itemID); err != nil {
		if errors.Is(err, api.ErrNotFound) {
			h.writeErr(w, r, http.StatusNotFound, "openplatform.not_found")
			return
		}
		h.writeErr(w, r, http.StatusServiceUnavailable, "openplatform.unavailable")
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  auditFeedItemDelete,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("feed_item", itemID),
		Outcome: audit.Succeeded,
	})
	h.Responder.NoContent(w, r)
}
