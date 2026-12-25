package store

import (
	"slices"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/notifications/api"
)

type notificationDoc struct {
	NotificationID     string   `store:"notificationId"`
	RecipientAccountID string   `store:"recipientAccountId"`
	Category           string   `store:"category"`
	EventType          string   `store:"eventType"`
	ActorAccountID     string   `store:"actorAccountId,omitempty"`
	ActorUID           int64    `store:"actorUid,omitempty"`
	RecentActorIDs     []string `store:"recentActorIds,omitempty"`
	ActorCount         int64    `store:"actorCount"`
	TargetKind         string   `store:"targetKind,omitempty"`
	TargetID           string   `store:"targetId,omitempty"`
	Title              string   `store:"title"`
	Summary            string   `store:"summary,omitempty"`
	LinkPath           string   `store:"linkPath,omitempty"`
	Priority           string   `store:"priority"`
	ReadAt             int64    `store:"readAt"`
	FoldWindowEnd      int64    `store:"foldWindowEnd,omitempty"`
	BroadcastID        string   `store:"broadcastId,omitempty"`
	CreatedAt          int64    `store:"createdAt"`
	UpdatedAt          int64    `store:"updatedAt"`
}

func (d notificationDoc) toAPI() api.Notification {
	actorCount := d.ActorCount
	if actorCount <= 0 {
		actorCount = 1
	}
	return api.Notification{
		NotificationID:     d.NotificationID,
		RecipientAccountID: d.RecipientAccountID,
		Category:           d.Category,
		EventType:          d.EventType,
		ActorAccountID:     d.ActorAccountID,
		ActorUID:           d.ActorUID,
		RecentActorIDs:     slices.Clone(d.RecentActorIDs),
		ActorCount:         actorCount,
		TargetKind:         d.TargetKind,
		TargetID:           d.TargetID,
		Title:              d.Title,
		Summary:            d.Summary,
		LinkPath:           d.LinkPath,
		Priority:           d.Priority,
		ReadAt:             d.ReadAt,
		FoldWindowEnd:      d.FoldWindowEnd,
		BroadcastID:        d.BroadcastID,
		CreatedAt:          d.CreatedAt,
		UpdatedAt:          d.UpdatedAt,
	}
}

type counterDoc struct {
	AccountID  string           `store:"accountId"`
	Total      int64            `store:"total"`
	ByCategory map[string]int64 `store:"byCategory"`
	UpdatedAt  int64            `store:"updatedAt"`
}

func (d counterDoc) toAPI() api.UnreadCounts {
	out := api.EmptyUnreadCounts()
	if d.Total > 0 {
		out.Total = d.Total
	}
	for _, cat := range api.AllCategories() {
		if v := d.ByCategory[cat]; v > 0 {
			out.ByCategory[cat] = v
		}
	}
	return out
}

type channelPrefsDoc struct {
	InApp       bool `store:"inApp"`
	Realtime    bool `store:"realtime"`
	WebPush     bool `store:"webPush"`
	MobilePush  bool `store:"mobilePush"`
	EmailDigest bool `store:"emailDigest"`
}

type settingsDoc struct {
	AccountID       string                     `store:"accountId"`
	Matrix          map[string]channelPrefsDoc `store:"matrix"`
	DigestFrequency string                     `store:"digestFrequency"`
	DigestLocalHour int                        `store:"digestLocalHour"`
	DNDEnabled      bool                       `store:"dndEnabled"`
	DNDStartHour    int                        `store:"dndStartHour"`
	DNDEndHour      int                        `store:"dndEndHour"`
	UpdatedAt       int64                      `store:"updatedAt"`
}

func settingsDocFromAPI(s api.NotificationSettings) settingsDoc {
	norm := api.NormalizeSettings(s)
	matrix := make(map[string]channelPrefsDoc, 6)
	for _, cat := range api.AllCategories() {
		ch := norm.Matrix[cat]
		matrix[cat] = channelPrefsDoc{
			InApp:       ch.InApp,
			Realtime:    ch.Realtime,
			WebPush:     ch.WebPush,
			MobilePush:  ch.MobilePush,
			EmailDigest: ch.EmailDigest,
		}
	}
	return settingsDoc{
		AccountID:       norm.AccountID,
		Matrix:          matrix,
		DigestFrequency: norm.DigestFrequency,
		DigestLocalHour: norm.DigestLocalHour,
		DNDEnabled:      norm.DNDEnabled,
		DNDStartHour:    norm.DNDStartHour,
		DNDEndHour:      norm.DNDEndHour,
		UpdatedAt:       norm.UpdatedAt,
	}
}

func (d settingsDoc) toAPI() api.NotificationSettings {
	matrix := make(map[string]api.ChannelPrefs, len(d.Matrix))
	for cat, ch := range d.Matrix {
		matrix[cat] = api.ChannelPrefs{
			InApp:       ch.InApp,
			Realtime:    ch.Realtime,
			WebPush:     ch.WebPush,
			MobilePush:  ch.MobilePush,
			EmailDigest: ch.EmailDigest,
		}
	}
	return api.NormalizeSettings(api.NotificationSettings{
		AccountID:       d.AccountID,
		Matrix:          matrix,
		DigestFrequency: d.DigestFrequency,
		DigestLocalHour: d.DigestLocalHour,
		DNDEnabled:      d.DNDEnabled,
		DNDStartHour:    d.DNDStartHour,
		DNDEndHour:      d.DNDEndHour,
		UpdatedAt:       d.UpdatedAt,
	})
}

type webPushSubDoc struct {
	SubscriptionID string `store:"subscriptionId"`
	AccountID      string `store:"accountId"`
	Endpoint       string `store:"endpoint"`
	P256dh         string `store:"p256dh"`
	Auth           string `store:"auth"`
	UserAgent      string `store:"userAgent,omitempty"`
	CreatedAt      int64  `store:"createdAt"`
	UpdatedAt      int64  `store:"updatedAt"`
}

func (d webPushSubDoc) toAPI() api.WebPushSubscription {
	return api.WebPushSubscription{
		SubscriptionID: d.SubscriptionID,
		AccountID:      d.AccountID,
		Endpoint:       d.Endpoint,
		P256dh:         d.P256dh,
		Auth:           d.Auth,
		UserAgent:      d.UserAgent,
		CreatedAt:      d.CreatedAt,
		UpdatedAt:      d.UpdatedAt,
	}
}

type devicePushTokenDoc struct {
	DeviceID   string `store:"deviceId"`
	AccountID  string `store:"accountId"`
	Platform   string `store:"platform"`
	Token      string `store:"token"`
	DeviceName string `store:"deviceName,omitempty"`
	CreatedAt  int64  `store:"createdAt"`
	UpdatedAt  int64  `store:"updatedAt"`
}

func (d devicePushTokenDoc) toAPI() api.DevicePushToken {
	return api.DevicePushToken{
		DeviceID:   d.DeviceID,
		AccountID:  d.AccountID,
		Platform:   d.Platform,
		Token:      d.Token,
		DeviceName: d.DeviceName,
		CreatedAt:  d.CreatedAt,
		UpdatedAt:  d.UpdatedAt,
	}
}

type digestStateDoc struct {
	AccountID           string `store:"accountId"`
	LastDigestAt        int64  `store:"lastDigestAt"`
	LastDigestLocalDate string `store:"lastDigestLocalDate"`
	LastDigestCount     int    `store:"lastDigestCount"`
	UpdatedAt           int64  `store:"updatedAt"`
}

func (d digestStateDoc) toAPI() api.DigestState {
	return api.DigestState{
		AccountID:           d.AccountID,
		LastDigestAt:        d.LastDigestAt,
		LastDigestLocalDate: d.LastDigestLocalDate,
		LastDigestCount:     d.LastDigestCount,
		UpdatedAt:           d.UpdatedAt,
	}
}

type systemBroadcastDoc struct {
	BroadcastID    string `store:"broadcastId"`
	EventType      string `store:"eventType"`
	Title          string `store:"title"`
	Summary        string `store:"summary,omitempty"`
	LinkPath       string `store:"linkPath,omitempty"`
	TargetKind     string `store:"targetKind,omitempty"`
	TargetID       string `store:"targetId,omitempty"`
	Broadcast      bool   `store:"broadcast"`
	RecipientCount int    `store:"recipientCount"`
	Delivered      int    `store:"delivered"`
	ActorAccountID string `store:"actorAccountId,omitempty"`
	ActorUID       int64  `store:"actorUid,omitempty"`
	CreatedAt      int64  `store:"createdAt"`
	RecalledAt     int64  `store:"recalledAt,omitempty"`
	RecalledBy     string `store:"recalledBy,omitempty"`
	RecalledCount  int64  `store:"recalledCount,omitempty"`
}

func systemBroadcastDocFromAPI(b api.SystemBroadcast) systemBroadcastDoc {
	return systemBroadcastDoc{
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
		RecalledAt:     b.RecalledAt,
		RecalledBy:     b.RecalledBy,
		RecalledCount:  b.RecalledCount,
	}
}

func (d systemBroadcastDoc) toAPI() api.SystemBroadcast {
	return api.SystemBroadcast{
		BroadcastID:    d.BroadcastID,
		EventType:      d.EventType,
		Title:          d.Title,
		Summary:        d.Summary,
		LinkPath:       d.LinkPath,
		TargetKind:     d.TargetKind,
		TargetID:       d.TargetID,
		Broadcast:      d.Broadcast,
		RecipientCount: d.RecipientCount,
		Delivered:      d.Delivered,
		ActorAccountID: d.ActorAccountID,
		ActorUID:       d.ActorUID,
		CreatedAt:      d.CreatedAt,
		RecalledAt:     d.RecalledAt,
		RecalledBy:     d.RecalledBy,
		RecalledCount:  d.RecalledCount,
	}
}
