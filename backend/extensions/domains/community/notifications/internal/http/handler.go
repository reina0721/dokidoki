// Package httpapi implements the HTTP transport handlers for domains.notifications.
package httpapi

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/push"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/notifications/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/notifications/internal/locales"
)

const (
	permissionAdminSend = "admin.notifications.send"

	maxTitleRunes       = 200
	maxSummaryRunes     = 1000
	maxLinkPathBytes    = 512
	maxEndpointBytes    = 2048
	maxPushKeyBytes     = 512
	maxUserAgentBytes   = 256
	maxDeviceTokenBytes = 512
	maxDeviceNameRunes  = 128
	maxTargetBatchSize  = 1000
)

// Guard structurally matches sessionguard.decisions@1.
type Guard interface {
	Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

// ProfileCard structurally matches profiles.cards@1.
type ProfileCard = domain.ProfileCard

// ProfileCards structurally matches profiles.cards@1.
type ProfileCards interface {
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]ProfileCard, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]ProfileCard, error)
}

// UserPreferences structurally matches profiles.preferences@1.
type UserPreferences = domain.UserPreferences

// ProfilePreferences structurally matches profiles.preferences@1.
type ProfilePreferences interface {
	PreferencesByAccountID(ctx context.Context, accountID string) (UserPreferences, bool, error)
}

// AccountSummary structurally matches accounts.directory@1.
type AccountSummary = domain.AccountSummary

// AccountDirectory structurally matches accounts.directory@1.
type AccountDirectory interface {
	ByAccountID(ctx context.Context, accountID string) (AccountSummary, bool, error)
	ByUID(ctx context.Context, uid int64) (AccountSummary, bool, error)
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]AccountSummary, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]AccountSummary, error)
}

// Handlers binds all HTTP routes owned by domains.notifications.
type Handlers struct {
	Store       api.Store
	Dispatcher  api.Dispatcher
	Guard       Guard
	Responder   transport.Responder
	Profiles    ProfileCards
	Preferences ProfilePreferences
	Accounts    AccountDirectory
	Push        push.Sender
	Audit       audit.Recorder
	Admission   admission.Policy
	Clock       clock.Source
}

// Register contributes all HTTP routes owned by domains.notifications.
func (h Handlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		{Method: http.MethodGet, Path: "/api/v1/me/notifications", PATScope: "notifications:read", Handle: h.Guard.RequireSession(h.listNotifications)},
		{Method: http.MethodGet, Path: "/api/v1/me/notifications/unread-count", PATScope: "notifications:read", Handle: h.Guard.RequireSession(h.getUnreadCount)},
		{Method: http.MethodPost, Path: "/api/v1/me/notifications/{notificationId}/read", Handle: h.Guard.RequireSession(h.markRead)},
		{Method: http.MethodPost, Path: "/api/v1/me/notifications/read-all", Handle: h.Guard.RequireSession(h.markAllRead)},
		{Method: http.MethodDelete, Path: "/api/v1/me/notifications/{notificationId}", Handle: h.Guard.RequireSession(h.deleteNotification)},

		{Method: http.MethodGet, Path: "/api/v1/me/notification-settings", PATScope: "notifications:read", Handle: h.Guard.RequireSession(h.getSettings)},
		{Method: http.MethodPut, Path: "/api/v1/me/notification-settings", Handle: h.Guard.RequireSession(h.updateSettings)},
		{Method: http.MethodPost, Path: "/api/v1/me/notifications/digest/preview", Handle: h.Guard.RequireSession(h.previewDigest)},

		{Method: http.MethodGet, Path: "/api/v1/push/vapid-public-key", Handle: h.Guard.Optional(h.getVAPIDPublicKey)},
		{Method: http.MethodGet, Path: "/api/v1/me/push-subscriptions/web", Handle: h.Guard.RequireSession(h.listWebPushSubscriptions)},
		{Method: http.MethodPost, Path: "/api/v1/me/push-subscriptions/web", Handle: h.Guard.RequireSession(h.registerWebPushSubscription)},
		{Method: http.MethodDelete, Path: "/api/v1/me/push-subscriptions/web", Handle: h.Guard.RequireSession(h.deleteWebPushSubscription)},
		{Method: http.MethodGet, Path: "/api/v1/me/push-subscriptions/device", Handle: h.Guard.RequireSession(h.listDevicePushTokens)},
		{Method: http.MethodPost, Path: "/api/v1/me/push-subscriptions/device", Handle: h.Guard.RequireSession(h.registerDevicePushToken)},
		{Method: http.MethodDelete, Path: "/api/v1/me/push-subscriptions/device", Handle: h.Guard.RequireSession(h.deleteDevicePushToken)},

		{
			Method:     http.MethodGet,
			Path:       "/api/v1/admin/notifications/system",
			Permission: permissionAdminSend,
			Handle:     h.Guard.RequirePermission(permissionAdminSend, h.adminListSystemNotices),
		},
		{
			Method:     http.MethodPost,
			Path:       "/api/v1/admin/notifications/system",
			Permission: permissionAdminSend,
			Handle:     h.Guard.RequirePermission(permissionAdminSend, h.adminSendSystemNotice),
		},
		{
			Method:     http.MethodDelete,
			Path:       "/api/v1/admin/notifications/system/{broadcastId}",
			Permission: permissionAdminSend,
			Handle:     h.Guard.RequirePermission(permissionAdminSend, h.adminRecallSystemNotice),
		},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "notifications"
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
	transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "notifications.rate_limited", nil)
}

func (h Handlers) decodeOptionalBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Body == nil || r.ContentLength == 0 {
		if r.Body != nil {
			// Empty optional body requires no further decoding after draining.
			_, _ = io.Copy(io.Discard, r.Body)
		}
		return true
	}
	return h.Responder.Decode(w, r, dst)
}

func (h Handlers) hydrateActors(ctx context.Context, rows []api.Notification) map[string]ProfileCard {
	if h.Profiles == nil || len(rows) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(rows)*2)
	ids := make([]string, 0, len(rows)*2)
	add := func(id string) {
		if id == "" {
			return
		}
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	for _, n := range rows {
		add(n.ActorAccountID)
		for _, rid := range n.RecentActorIDs {
			add(rid)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	cards, err := h.Profiles.BatchByAccountIDs(ctx, ids)
	if err != nil {
		return nil
	}
	return cards
}

func (h Handlers) resolveTimezone(ctx context.Context, accountID string) string {
	if h.Preferences == nil || accountID == "" {
		return "UTC"
	}
	prefs, found, err := h.Preferences.PreferencesByAccountID(ctx, accountID)
	if err != nil || !found || strings.TrimSpace(prefs.Timezone) == "" {
		return "UTC"
	}
	return strings.TrimSpace(prefs.Timezone)
}

func (h Handlers) listNotifications(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	q := r.URL.Query()
	page, errs := transport.ParseCursorPage(q, 20, 100)
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "notifications.invalid_pagination", errs...)
		return
	}

	category := strings.ToLower(strings.TrimSpace(q.Get("category")))
	if category != "" && !api.ValidCategory(category) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "notifications.invalid_category")
		return
	}

	unreadOnly := false
	if rawUnread := strings.ToLower(strings.TrimSpace(q.Get("unreadOnly"))); rawUnread != "" {
		switch rawUnread {
		case "true", "1":
			unreadOnly = true
		case "false", "0":
			unreadOnly = false
		default:
			h.writeErr(w, r, http.StatusUnprocessableEntity, "notifications.invalid_input")
			return
		}
	}

	listQuery := api.ListQuery{
		RecipientAccountID: p.AccountID,
		Category:           category,
		UnreadOnly:         unreadOnly,
		Limit:              page.Limit,
	}
	if page.Cursor != "" {
		var cur inboxCursor
		if err := transport.DecodeCursor(page.Cursor, &cur); err != nil || cur.T <= 0 || cur.ID == "" {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "notifications.invalid_cursor")
			return
		}
		listQuery.HasCursor = true
		listQuery.CursorUpdatedAt = cur.T
		listQuery.CursorID = cur.ID
	}

	rows, hasMore, err := h.Store.ListNotifications(r.Context(), listQuery)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "notifications.service_unavailable")
		return
	}

	cards := h.hydrateActors(r.Context(), rows)
	items := make([]NotificationDTO, 0, len(rows))
	for _, row := range rows {
		items = append(items, toNotificationDTO(row, cards))
	}

	nextCursor := ""
	if hasMore && len(rows) > 0 {
		last := rows[len(rows)-1]
		if tok, err := transport.EncodeCursor(inboxCursor{T: last.UpdatedAt, ID: last.NotificationID}); err == nil {
			nextCursor = tok
		}
	}

	h.Responder.OK(w, r, items, &transport.Meta{
		Page: &transport.PageMeta{
			PageSize:   len(items),
			HasMore:    hasMore,
			NextCursor: nextCursor,
		},
	})
}

func (h Handlers) getUnreadCount(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	counts, err := h.Store.GetUnreadCounts(r.Context(), p.AccountID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "notifications.service_unavailable")
		return
	}
	h.Responder.OK(w, r, toUnreadCountsDTO(counts))
}

func (h Handlers) markRead(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	id := strings.TrimSpace(r.PathValue("notificationId"))
	if id == "" {
		h.writeErr(w, r, http.StatusNotFound, "notifications.not_found")
		return
	}
	notif, counts, err := h.Store.MarkRead(r.Context(), p.AccountID, id, clock.Now(h.Clock).UnixMilli())
	switch {
	case err == nil:
		cards := h.hydrateActors(r.Context(), []api.Notification{notif})
		h.Responder.OK(w, r, MarkReadDTO{
			Notification: toNotificationDTO(notif, cards),
			UnreadCounts: toUnreadCountsDTO(counts),
		})
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "notifications.not_found")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "notifications.service_unavailable")
	}
}

func (h Handlers) markAllRead(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var req ReadAllRequest
	if !h.decodeOptionalBody(w, r, &req) {
		return
	}
	category := strings.ToLower(strings.TrimSpace(req.Category))
	if category != "" && !api.ValidCategory(category) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "notifications.invalid_category")
		return
	}
	marked, counts, err := h.Store.MarkAllRead(r.Context(), p.AccountID, category, clock.Now(h.Clock).UnixMilli())
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "notifications.service_unavailable")
		return
	}
	h.Responder.OK(w, r, ReadAllDTO{
		MarkedCount:  marked,
		UnreadCounts: toUnreadCountsDTO(counts),
	})
}

func (h Handlers) deleteNotification(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	id := strings.TrimSpace(r.PathValue("notificationId"))
	if id == "" {
		h.writeErr(w, r, http.StatusNotFound, "notifications.not_found")
		return
	}
	_, err := h.Store.DeleteNotification(r.Context(), p.AccountID, id, clock.Now(h.Clock).UnixMilli())
	switch {
	case err == nil:
		h.Responder.NoContent(w, r)
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "notifications.not_found")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "notifications.service_unavailable")
	}
}

func (h Handlers) getSettings(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	settings, err := h.Store.GetSettings(r.Context(), p.AccountID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "notifications.service_unavailable")
		return
	}
	h.Responder.OK(w, r, toSettingsDTO(settings, h.resolveTimezone(r.Context(), p.AccountID)))
}

func (h Handlers) updateSettings(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var req UpdateNotificationSettingsRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}

	existing, err := h.Store.GetSettings(r.Context(), p.AccountID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "notifications.service_unavailable")
		return
	}
	next := api.NormalizeSettings(existing)

	for rawCat, ch := range req.Matrix {
		cat := strings.ToLower(strings.TrimSpace(rawCat))
		if !api.ValidCategory(cat) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "notifications.invalid_category")
			return
		}
		if cat == api.CategorySystem && !ch.InApp {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "notifications.system_inapp_required")
			return
		}
		next.Matrix[cat] = api.ChannelPrefs{
			InApp:       ch.InApp,
			Realtime:    ch.Realtime,
			WebPush:     ch.WebPush,
			MobilePush:  ch.MobilePush,
			EmailDigest: ch.EmailDigest,
		}
	}

	if req.DigestFrequency != nil {
		freq := strings.ToLower(strings.TrimSpace(*req.DigestFrequency))
		switch freq {
		case api.DigestOff, api.DigestDaily, api.DigestWeekly:
			next.DigestFrequency = freq
		default:
			h.writeErr(w, r, http.StatusUnprocessableEntity, "notifications.invalid_input")
			return
		}
	}
	if req.DigestLocalHour != nil {
		if *req.DigestLocalHour < 0 || *req.DigestLocalHour > 23 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "notifications.invalid_input")
			return
		}
		next.DigestLocalHour = *req.DigestLocalHour
	}
	if req.DNDEnabled != nil {
		next.DNDEnabled = *req.DNDEnabled
	}
	if req.DNDStartHour != nil {
		if *req.DNDStartHour < 0 || *req.DNDStartHour > 23 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "notifications.invalid_input")
			return
		}
		next.DNDStartHour = *req.DNDStartHour
	}
	if req.DNDEndHour != nil {
		if *req.DNDEndHour < 0 || *req.DNDEndHour > 23 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "notifications.invalid_input")
			return
		}
		next.DNDEndHour = *req.DNDEndHour
	}

	saved, err := h.Store.PutSettings(r.Context(), next, clock.Now(h.Clock).UnixMilli())
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "notifications.service_unavailable")
		return
	}
	h.Responder.OK(w, r, toSettingsDTO(saved, h.resolveTimezone(r.Context(), p.AccountID)))
}

func (h Handlers) previewDigest(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Dispatcher == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "notifications.service_unavailable")
		return
	}
	var req DigestPreviewRequest
	if !h.decodeOptionalBody(w, r, &req) {
		return
	}
	tz := strings.TrimSpace(req.Timezone)
	if tz != "" {
		if _, err := time.LoadLocation(tz); err != nil {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "notifications.invalid_timezone")
			return
		}
	}
	if req.Limit < 0 || req.Limit > 100 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "notifications.invalid_input")
		return
	}

	locale := strings.TrimSpace(req.Locale)
	if locale == "" {
		accepted := transport.AcceptedLocales(r.Context())
		if len(accepted) > 0 && accepted[0] != transport.DefaultLocale {
			locale = accepted[0]
		}
	}

	preview, err := h.Dispatcher.PreviewDigest(r.Context(), p.AccountID, locale, tz, req.IncludeAllUnread, req.Limit)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "notifications.service_unavailable")
		return
	}

	cards := h.hydrateActors(r.Context(), preview.Items)
	items := make([]NotificationDTO, 0, len(preview.Items))
	for _, it := range preview.Items {
		items = append(items, toNotificationDTO(it, cards))
	}
	h.Responder.OK(w, r, DigestPreviewDTO{
		Locale:      preview.Locale,
		Timezone:    preview.Timezone,
		Subject:     preview.Subject,
		Text:        preview.Text,
		HTML:        preview.HTML,
		UnreadCount: preview.UnreadCount,
		Items:       items,
	})
}

func (h Handlers) getVAPIDPublicKey(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	w.Header().Set("Cache-Control", "public, max-age=300")
	var key string
	var status push.ChannelStatus
	if h.Push != nil {
		key = h.Push.VAPIDPublicKey()
		status = h.Push.Channels()
	}
	h.Responder.OK(w, r, VAPIDPublicKeyDTO{
		PublicKey: key,
		Channels: PushChannelStatusDTO{
			WebPush: status.WebPush,
			APNs:    status.APNs,
			FCM:     status.FCM,
		},
	})
}

func (h Handlers) listWebPushSubscriptions(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	rows, err := h.Store.ListWebPushSubscriptions(r.Context(), p.AccountID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "notifications.service_unavailable")
		return
	}
	out := make([]WebPushSubscriptionDTO, 0, len(rows))
	for _, sub := range rows {
		out = append(out, toWebPushDTO(sub))
	}
	h.Responder.OK(w, r, out)
}

func (h Handlers) registerWebPushSubscription(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var req RegisterWebPushRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	endpoint := strings.TrimSpace(req.Endpoint)
	p256dh := strings.TrimSpace(req.P256dh)
	auth := strings.TrimSpace(req.Auth)
	if req.Keys != nil {
		if p256dh == "" {
			p256dh = strings.TrimSpace(req.Keys.P256dh)
		}
		if auth == "" {
			auth = strings.TrimSpace(req.Keys.Auth)
		}
	}
	if !isValidPushEndpoint(endpoint) || p256dh == "" || auth == "" || len(p256dh) > maxPushKeyBytes || len(auth) > maxPushKeyBytes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "notifications.invalid_subscription")
		return
	}
	ua := strings.TrimSpace(req.UserAgent)
	if ua == "" {
		ua = strings.TrimSpace(r.UserAgent())
	}
	if len(ua) > maxUserAgentBytes {
		ua = ua[:maxUserAgentBytes]
	}

	saved, err := h.Store.UpsertWebPushSubscription(r.Context(), api.WebPushSubscription{
		AccountID: p.AccountID,
		Endpoint:  endpoint,
		P256dh:    p256dh,
		Auth:      auth,
		UserAgent: ua,
	}, clock.Now(h.Clock).UnixMilli())
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "notifications.service_unavailable")
		return
	}
	h.Responder.Created(w, r, toWebPushDTO(saved))
}

func (h Handlers) deleteWebPushSubscription(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var req DeleteWebPushRequest
	if !h.decodeOptionalBody(w, r, &req) {
		return
	}
	subID := strings.TrimSpace(req.SubscriptionID)
	if subID == "" {
		subID = strings.TrimSpace(r.URL.Query().Get("subscriptionId"))
	}
	endpoint := strings.TrimSpace(req.Endpoint)
	if endpoint == "" {
		endpoint = strings.TrimSpace(r.URL.Query().Get("endpoint"))
	}
	if subID == "" && endpoint == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "notifications.invalid_subscription")
		return
	}
	deleted, err := h.Store.DeleteWebPushSubscription(r.Context(), p.AccountID, subID, endpoint)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "notifications.service_unavailable")
		return
	}
	if !deleted {
		h.writeErr(w, r, http.StatusNotFound, "notifications.subscription_not_found")
		return
	}
	h.Responder.NoContent(w, r)
}

func (h Handlers) listDevicePushTokens(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	rows, err := h.Store.ListDevicePushTokens(r.Context(), p.AccountID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "notifications.service_unavailable")
		return
	}
	out := make([]DevicePushTokenDTO, 0, len(rows))
	for _, dev := range rows {
		out = append(out, toDevicePushDTO(dev))
	}
	h.Responder.OK(w, r, out)
}

func (h Handlers) registerDevicePushToken(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var req RegisterDevicePushRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	platform := strings.ToLower(strings.TrimSpace(req.Platform))
	if !api.ValidDevicePlatform(platform) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "notifications.invalid_platform")
		return
	}
	token := strings.TrimSpace(req.Token)
	deviceName := strings.TrimSpace(req.DeviceName)
	if token == "" || len(token) > maxDeviceTokenBytes || utf8.RuneCountInString(deviceName) > maxDeviceNameRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "notifications.invalid_subscription")
		return
	}

	saved, err := h.Store.UpsertDevicePushToken(r.Context(), api.DevicePushToken{
		AccountID:  p.AccountID,
		Platform:   platform,
		Token:      token,
		DeviceName: deviceName,
	}, clock.Now(h.Clock).UnixMilli())
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "notifications.service_unavailable")
		return
	}
	h.Responder.Created(w, r, toDevicePushDTO(saved))
}

func (h Handlers) deleteDevicePushToken(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var req DeleteDevicePushRequest
	if !h.decodeOptionalBody(w, r, &req) {
		return
	}
	deviceID := strings.TrimSpace(req.DeviceID)
	if deviceID == "" {
		deviceID = strings.TrimSpace(r.URL.Query().Get("deviceId"))
	}
	token := strings.TrimSpace(req.Token)
	if token == "" {
		token = strings.TrimSpace(r.URL.Query().Get("token"))
	}
	if deviceID == "" && token == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "notifications.invalid_subscription")
		return
	}
	deleted, err := h.Store.DeleteDevicePushToken(r.Context(), p.AccountID, deviceID, token)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "notifications.service_unavailable")
		return
	}
	if !deleted {
		h.writeErr(w, r, http.StatusNotFound, "notifications.subscription_not_found")
		return
	}
	h.Responder.NoContent(w, r)
}

func (h Handlers) adminSendSystemNotice(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	if h.Dispatcher == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "notifications.service_unavailable")
		return
	}
	var req AdminSendSystemNoticeRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}

	eventType := strings.ToLower(strings.TrimSpace(req.EventType))
	if eventType == "" {
		eventType = api.EventSystemNotice
	}
	if !api.IsSystemEvent(eventType) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "notifications.invalid_input")
		return
	}
	title := strings.TrimSpace(req.Title)
	summary := strings.TrimSpace(req.Summary)
	linkPath := strings.TrimSpace(req.LinkPath)
	if title == "" || utf8.RuneCountInString(title) > maxTitleRunes || utf8.RuneCountInString(summary) > maxSummaryRunes || len(linkPath) > maxLinkPathBytes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "notifications.invalid_input")
		return
	}

	recipients := make([]string, 0, len(req.RecipientAccountIDs)+len(req.RecipientUIDs))
	for _, id := range req.RecipientAccountIDs {
		if trimmed := strings.TrimSpace(id); trimmed != "" {
			recipients = append(recipients, trimmed)
		}
	}
	if len(req.RecipientUIDs) > 0 && h.Accounts != nil {
		resolved, err := h.Accounts.BatchByUIDs(r.Context(), req.RecipientUIDs)
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "notifications.service_unavailable")
			return
		}
		for _, uid := range req.RecipientUIDs {
			if acct, ok := resolved[uid]; ok && acct.AccountID != "" {
				recipients = append(recipients, acct.AccountID)
			}
		}
	}
	if !req.Broadcast && (len(recipients) == 0 || len(recipients) > maxTargetBatchSize) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "notifications.invalid_input")
		return
	}

	objRef := eventType
	if req.Broadcast {
		objRef = "broadcast:" + eventType
	} else if len(recipients) == 1 {
		objRef = recipients[0]
	}

	out, err := h.Dispatcher.SendSystemNotice(r.Context(), api.SystemNoticeInput{
		EventType:           eventType,
		Title:               title,
		Summary:             summary,
		LinkPath:            linkPath,
		TargetKind:          strings.TrimSpace(req.TargetKind),
		TargetID:            strings.TrimSpace(req.TargetID),
		RecipientAccountIDs: recipients,
		Broadcast:           req.Broadcast,
		ActorAccountID:      p.AccountID,
		ActorUID:            p.UID,
	})
	event := audit.Event{
		Action:  audit.Define("notifications.system.send"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("notification", objRef),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		event.Outcome = audit.WriteFailure(err)
		// Audit emission is non-fatal when reporting failed administrative notification dispatch.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "notifications.service_unavailable")
		return
	}
	// Audit emission is non-fatal after administrative system notice delivery commits.
	_ = audit.Emit(r.Context(), h.Audit, event)
	h.Responder.Created(w, r, AdminSendSystemNoticeDTO{
		BroadcastID: out.BroadcastID,
		Delivered:   out.Delivered,
		Broadcast:   out.Broadcast,
	})
}

func (h Handlers) adminListSystemNotices(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "notifications.invalid_pagination", errs...)
		return
	}
	rows, total, err := h.Store.ListSystemBroadcasts(r.Context(), pg.Page, pg.PageSize)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "notifications.service_unavailable")
		return
	}
	items := make([]SystemBroadcastDTO, 0, len(rows))
	for _, row := range rows {
		items = append(items, toSystemBroadcastDTO(row))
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

func (h Handlers) adminRecallSystemNotice(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	bid := strings.TrimSpace(r.PathValue("broadcastId"))
	if bid == "" {
		h.writeErr(w, r, http.StatusNotFound, "notifications.not_found")
		return
	}
	rec, err := h.Store.RecallSystemBroadcast(r.Context(), bid, p.AccountID, clock.Now(h.Clock).UnixMilli())
	event := audit.Event{
		Action:  audit.Define("notifications.system.recall"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("notification_broadcast", bid),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.Responder.OK(w, r, toSystemBroadcastDTO(rec))
	case errors.Is(err, api.ErrNotFound):
		event.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "notifications.not_found")
	default:
		event.Outcome = audit.WriteFailure(err)
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "notifications.service_unavailable")
	}
}

func isValidPushEndpoint(raw string) bool {
	if raw == "" || len(raw) > maxEndpointBytes {
		return false
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return strings.EqualFold(parsed.Scheme, "https") && parsed.Host != ""
}
