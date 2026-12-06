package store

import (
	"slices"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/notifications/api"
)

type notificationDoc struct {
	NotificationID     string   `bson:"notificationId"`
	RecipientAccountID string   `bson:"recipientAccountId"`
	Category           string   `bson:"category"`
	EventType          string   `bson:"eventType"`
	ActorAccountID     string   `bson:"actorAccountId,omitempty"`
	ActorUID           int64    `bson:"actorUid,omitempty"`
	RecentActorIDs     []string `bson:"recentActorIds,omitempty"`
	ActorCount         int64    `bson:"actorCount"`
	TargetKind         string   `bson:"targetKind,omitempty"`
	TargetID           string   `bson:"targetId,omitempty"`
	Title              string   `bson:"title"`
	Summary            string   `bson:"summary,omitempty"`
	LinkPath           string   `bson:"linkPath,omitempty"`
	Priority           string   `bson:"priority"`
	ReadAt             int64    `bson:"readAt"`
	FoldWindowEnd      int64    `bson:"foldWindowEnd,omitempty"`
	CreatedAt          int64    `bson:"createdAt"`
	UpdatedAt          int64    `bson:"updatedAt"`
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
		CreatedAt:          d.CreatedAt,
		UpdatedAt:          d.UpdatedAt,
	}
}

type counterDoc struct {
	AccountID  string           `bson:"accountId"`
	Total      int64            `bson:"total"`
	ByCategory map[string]int64 `bson:"byCategory"`
	UpdatedAt  int64            `bson:"updatedAt"`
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
	InApp       bool `bson:"inApp"`
	Realtime    bool `bson:"realtime"`
	WebPush     bool `bson:"webPush"`
	MobilePush  bool `bson:"mobilePush"`
	EmailDigest bool `bson:"emailDigest"`
}

type settingsDoc struct {
	AccountID       string                     `bson:"accountId"`
	Matrix          map[string]channelPrefsDoc `bson:"matrix"`
	DigestFrequency string                     `bson:"digestFrequency"`
	DigestLocalHour int                        `bson:"digestLocalHour"`
	DNDEnabled      bool                       `bson:"dndEnabled"`
	DNDStartHour    int                        `bson:"dndStartHour"`
	DNDEndHour      int                        `bson:"dndEndHour"`
	UpdatedAt       int64                      `bson:"updatedAt"`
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
	SubscriptionID string `bson:"subscriptionId"`
	AccountID      string `bson:"accountId"`
	Endpoint       string `bson:"endpoint"`
	P256dh         string `bson:"p256dh"`
	Auth           string `bson:"auth"`
	UserAgent      string `bson:"userAgent,omitempty"`
	CreatedAt      int64  `bson:"createdAt"`
	UpdatedAt      int64  `bson:"updatedAt"`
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
	DeviceID   string `bson:"deviceId"`
	AccountID  string `bson:"accountId"`
	Platform   string `bson:"platform"`
	Token      string `bson:"token"`
	DeviceName string `bson:"deviceName,omitempty"`
	CreatedAt  int64  `bson:"createdAt"`
	UpdatedAt  int64  `bson:"updatedAt"`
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
	AccountID           string `bson:"accountId"`
	LastDigestAt        int64  `bson:"lastDigestAt"`
	LastDigestLocalDate string `bson:"lastDigestLocalDate"`
	LastDigestCount     int    `bson:"lastDigestCount"`
	UpdatedAt           int64  `bson:"updatedAt"`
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
