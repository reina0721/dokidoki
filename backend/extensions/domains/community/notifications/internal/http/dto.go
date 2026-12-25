package httpapi

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/notifications/api"
)

// ActorCardDTO represents a hydrated notification actor profile card.
type ActorCardDTO struct {
	AccountID string `json:"accountId"`
	UID       int64  `json:"uid,omitempty"`
	Username  string `json:"username,omitempty"`
	Nickname  string `json:"nickname,omitempty"`
	Avatar    string `json:"avatar,omitempty"`
}

// NotificationDTO is the wire representation of one inbox notification item.
type NotificationDTO struct {
	NotificationID string         `json:"notificationId"`
	Category       string         `json:"category"`
	EventType      string         `json:"eventType"`
	Actor          *ActorCardDTO  `json:"actor,omitempty"`
	RecentActors   []ActorCardDTO `json:"recentActors"`
	ActorCount     int64          `json:"actorCount"`
	TargetKind     string         `json:"targetKind,omitempty"`
	TargetID       string         `json:"targetId,omitempty"`
	Title          string         `json:"title"`
	Summary        string         `json:"summary,omitempty"`
	LinkPath       string         `json:"linkPath,omitempty"`
	Priority       string         `json:"priority"`
	Read           bool           `json:"read"`
	ReadAt         int64          `json:"readAt,omitempty"`
	CreatedAt      int64          `json:"createdAt"`
	UpdatedAt      int64          `json:"updatedAt"`
}

// UnreadCountsDTO reports total and per-category unread counts.
type UnreadCountsDTO struct {
	Total      int64            `json:"total"`
	ByCategory map[string]int64 `json:"byCategory"`
}

// MarkReadDTO is returned when marking one notification as read.
type MarkReadDTO struct {
	Notification NotificationDTO `json:"notification"`
	UnreadCounts UnreadCountsDTO `json:"unreadCounts"`
}

// ReadAllRequest optionally scopes mark-all-read to one category.
type ReadAllRequest struct {
	Category string `json:"category"`
}

// ReadAllDTO is returned by POST /api/v1/me/notifications/read-all.
type ReadAllDTO struct {
	MarkedCount  int64           `json:"markedCount"`
	UnreadCounts UnreadCountsDTO `json:"unreadCounts"`
}

// ChannelPrefsDTO describes per-channel switches for one notification category.
type ChannelPrefsDTO struct {
	InApp       bool `json:"inApp"`
	Realtime    bool `json:"realtime"`
	WebPush     bool `json:"webPush"`
	MobilePush  bool `json:"mobilePush"`
	EmailDigest bool `json:"emailDigest"`
}

// NotificationSettingsDTO represents the Type x Channel matrix, digest schedule, and DND settings.
type NotificationSettingsDTO struct {
	Matrix          map[string]ChannelPrefsDTO `json:"matrix"`
	DigestFrequency string                     `json:"digestFrequency"`
	DigestLocalHour int                        `json:"digestLocalHour"`
	DNDEnabled      bool                       `json:"dndEnabled"`
	DNDStartHour    int                        `json:"dndStartHour"`
	DNDEndHour      int                        `json:"dndEndHour"`
	Timezone        string                     `json:"timezone"`
	UpdatedAt       int64                      `json:"updatedAt,omitempty"`
}

// UpdateNotificationSettingsRequest updates the user's Type x Channel matrix, digest, and DND rules.
type UpdateNotificationSettingsRequest struct {
	Matrix          map[string]ChannelPrefsDTO `json:"matrix"`
	DigestFrequency *string                    `json:"digestFrequency"`
	DigestLocalHour *int                       `json:"digestLocalHour"`
	DNDEnabled      *bool                      `json:"dndEnabled"`
	DNDStartHour    *int                       `json:"dndStartHour"`
	DNDEndHour      *int                       `json:"dndEndHour"`
}

// DigestPreviewRequest optionally overrides locale/timezone or includes all unread items for preview.
type DigestPreviewRequest struct {
	Locale           string `json:"locale"`
	Timezone         string `json:"timezone"`
	IncludeAllUnread bool   `json:"includeAllUnread"`
	Limit            int    `json:"limit"`
}

// DigestPreviewDTO carries the rendered localized digest preview payload.
type DigestPreviewDTO struct {
	Locale      string            `json:"locale"`
	Timezone    string            `json:"timezone"`
	Subject     string            `json:"subject"`
	Text        string            `json:"text"`
	HTML        string            `json:"html"`
	UnreadCount int               `json:"unreadCount"`
	Items       []NotificationDTO `json:"items"`
}

// PushChannelStatusDTO reports which external push providers are configured on this deployment.
type PushChannelStatusDTO struct {
	WebPush bool `json:"webPush"`
	APNs    bool `json:"apns"`
	FCM     bool `json:"fcm"`
}

// VAPIDPublicKeyDTO exposes the browser Web Push VAPID public key and channel availability.
type VAPIDPublicKeyDTO struct {
	PublicKey string               `json:"publicKey"`
	Channels  PushChannelStatusDTO `json:"channels"`
}

// WebPushKeysInput supports the standard W3C PushSubscription.keys object shape.
type WebPushKeysInput struct {
	P256dh string `json:"p256dh"`
	Auth   string `json:"auth"`
}

// RegisterWebPushRequest registers or updates a browser Web Push subscription.
type RegisterWebPushRequest struct {
	Endpoint  string            `json:"endpoint"`
	P256dh    string            `json:"p256dh"`
	Auth      string            `json:"auth"`
	Keys      *WebPushKeysInput `json:"keys"`
	UserAgent string            `json:"userAgent"`
}

// DeleteWebPushRequest unregisters a browser Web Push subscription by id or endpoint.
type DeleteWebPushRequest struct {
	SubscriptionID string `json:"subscriptionId"`
	Endpoint       string `json:"endpoint"`
}

// WebPushSubscriptionDTO represents one registered browser push subscription.
type WebPushSubscriptionDTO struct {
	SubscriptionID string `json:"subscriptionId"`
	Endpoint       string `json:"endpoint"`
	UserAgent      string `json:"userAgent,omitempty"`
	CreatedAt      int64  `json:"createdAt"`
	UpdatedAt      int64  `json:"updatedAt"`
}

// RegisterDevicePushRequest registers or updates an iOS (APNs) or Android (FCM) device token.
type RegisterDevicePushRequest struct {
	Platform   string `json:"platform"`
	Token      string `json:"token"`
	DeviceName string `json:"deviceName"`
}

// DeleteDevicePushRequest unregisters a mobile push device token by deviceId or token.
type DeleteDevicePushRequest struct {
	DeviceID string `json:"deviceId"`
	Token    string `json:"token"`
}

// DevicePushTokenDTO represents one registered mobile device push endpoint.
type DevicePushTokenDTO struct {
	DeviceID   string `json:"deviceId"`
	Platform   string `json:"platform"`
	Token      string `json:"token"`
	DeviceName string `json:"deviceName,omitempty"`
	CreatedAt  int64  `json:"createdAt"`
	UpdatedAt  int64  `json:"updatedAt"`
}

// AdminSendSystemNoticeRequest dispatches a durable critical system notice to targeted accounts or broadcast.
type AdminSendSystemNoticeRequest struct {
	EventType           string   `json:"eventType"`
	Title               string   `json:"title"`
	Summary             string   `json:"summary"`
	LinkPath            string   `json:"linkPath"`
	TargetKind          string   `json:"targetKind"`
	TargetID            string   `json:"targetId"`
	RecipientAccountIDs []string `json:"recipientAccountIds"`
	RecipientUIDs       []int64  `json:"recipientUids"`
	Broadcast           bool     `json:"broadcast"`
}

// AdminSendSystemNoticeDTO summarizes the outcome of an admin system notice dispatch.
type AdminSendSystemNoticeDTO struct {
	BroadcastID string `json:"broadcastId,omitempty"`
	Delivered   int    `json:"delivered"`
	Broadcast   bool   `json:"broadcast"`
}

// SystemBroadcastDTO represents one administrative system notice or broadcast ledger record.
type SystemBroadcastDTO struct {
	BroadcastID    string `json:"broadcastId"`
	EventType      string `json:"eventType"`
	Title          string `json:"title"`
	Summary        string `json:"summary,omitempty"`
	LinkPath       string `json:"linkPath,omitempty"`
	TargetKind     string `json:"targetKind,omitempty"`
	TargetID       string `json:"targetId,omitempty"`
	Broadcast      bool   `json:"broadcast"`
	RecipientCount int    `json:"recipientCount"`
	Delivered      int    `json:"delivered"`
	ActorAccountID string `json:"actorAccountId,omitempty"`
	ActorUID       int64  `json:"actorUid,omitempty"`
	CreatedAt      int64  `json:"createdAt"`
	Recalled       bool   `json:"recalled"`
	RecalledAt     int64  `json:"recalledAt,omitempty"`
	RecalledBy     string `json:"recalledBy,omitempty"`
	RecalledCount  int64  `json:"recalledCount,omitempty"`
}

func toSystemBroadcastDTO(b api.SystemBroadcast) SystemBroadcastDTO {
	return SystemBroadcastDTO{
		BroadcastID:    b.BroadcastID,
		EventType:      b.EventType,
		Title:          b.Title,
		Summary:        b.Summary,
		LinkPath:       b.LinkPath,
		TargetKind:     b.TargetKind,
		TargetID:       b.TargetID,
		Broadcast:      b.Broadcast,
		RecipientCount: b.RecipientCount,
		Delivered:      b.Delivered,
		ActorAccountID: b.ActorAccountID,
		ActorUID:       b.ActorUID,
		CreatedAt:      b.CreatedAt,
		Recalled:       b.RecalledAt > 0,
		RecalledAt:     b.RecalledAt,
		RecalledBy:     b.RecalledBy,
		RecalledCount:  b.RecalledCount,
	}
}

type inboxCursor struct {
	T  int64  `json:"t"`
	ID string `json:"id"`
}

func toUnreadCountsDTO(c api.UnreadCounts) UnreadCountsDTO {
	byCat := make(map[string]int64, 6)
	for _, cat := range api.AllCategories() {
		byCat[cat] = c.ByCategory[cat]
	}
	return UnreadCountsDTO{
		Total:      c.Total,
		ByCategory: byCat,
	}
}

func toSettingsDTO(s api.NotificationSettings, timezone string) NotificationSettingsDTO {
	norm := api.NormalizeSettings(s)
	matrix := make(map[string]ChannelPrefsDTO, 6)
	for _, cat := range api.AllCategories() {
		ch := norm.Matrix[cat]
		matrix[cat] = ChannelPrefsDTO{
			InApp:       ch.InApp,
			Realtime:    ch.Realtime,
			WebPush:     ch.WebPush,
			MobilePush:  ch.MobilePush,
			EmailDigest: ch.EmailDigest,
		}
	}
	if timezone == "" {
		timezone = "UTC"
	}
	return NotificationSettingsDTO{
		Matrix:          matrix,
		DigestFrequency: norm.DigestFrequency,
		DigestLocalHour: norm.DigestLocalHour,
		DNDEnabled:      norm.DNDEnabled,
		DNDStartHour:    norm.DNDStartHour,
		DNDEndHour:      norm.DNDEndHour,
		Timezone:        timezone,
		UpdatedAt:       norm.UpdatedAt,
	}
}

func toWebPushDTO(sub api.WebPushSubscription) WebPushSubscriptionDTO {
	return WebPushSubscriptionDTO{
		SubscriptionID: sub.SubscriptionID,
		Endpoint:       sub.Endpoint,
		UserAgent:      sub.UserAgent,
		CreatedAt:      sub.CreatedAt,
		UpdatedAt:      sub.UpdatedAt,
	}
}

func toDevicePushDTO(dev api.DevicePushToken) DevicePushTokenDTO {
	return DevicePushTokenDTO{
		DeviceID:   dev.DeviceID,
		Platform:   dev.Platform,
		Token:      dev.Token,
		DeviceName: dev.DeviceName,
		CreatedAt:  dev.CreatedAt,
		UpdatedAt:  dev.UpdatedAt,
	}
}

func toActorCardDTO(accountID string, fallbackUID int64, cards map[string]ProfileCard) ActorCardDTO {
	if card, ok := cards[accountID]; ok {
		return ActorCardDTO{
			AccountID: accountID,
			UID:       card.UID,
			Username:  card.Username,
			Nickname:  card.Nickname,
			Avatar:    card.Avatar,
		}
	}
	return ActorCardDTO{
		AccountID: accountID,
		UID:       fallbackUID,
	}
}

func toNotificationDTO(n api.Notification, cards map[string]ProfileCard) NotificationDTO {
	var actor *ActorCardDTO
	if n.ActorAccountID != "" {
		a := toActorCardDTO(n.ActorAccountID, n.ActorUID, cards)
		actor = &a
	}
	recent := make([]ActorCardDTO, 0, len(n.RecentActorIDs))
	for _, id := range n.RecentActorIDs {
		if id == "" {
			continue
		}
		var uid int64
		if id == n.ActorAccountID {
			uid = n.ActorUID
		}
		recent = append(recent, toActorCardDTO(id, uid, cards))
	}
	actorCount := n.ActorCount
	if actorCount <= 0 {
		actorCount = 1
	}
	return NotificationDTO{
		NotificationID: n.NotificationID,
		Category:       n.Category,
		EventType:      n.EventType,
		Actor:          actor,
		RecentActors:   recent,
		ActorCount:     actorCount,
		TargetKind:     n.TargetKind,
		TargetID:       n.TargetID,
		Title:          n.Title,
		Summary:        n.Summary,
		LinkPath:       n.LinkPath,
		Priority:       n.Priority,
		Read:           n.ReadAt > 0,
		ReadAt:         n.ReadAt,
		CreatedAt:      n.CreatedAt,
		UpdatedAt:      n.UpdatedAt,
	}
}
