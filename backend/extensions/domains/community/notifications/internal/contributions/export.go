package contributions

import (
	"encoding/json"
	"slices"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/notifications/api"
)

// marshalExportBundle serializes ExportBundle as camelCase JSON without introducing
// wire json struct tags outside internal/http.
func marshalExportBundle(bundle api.ExportBundle) ([]byte, error) {
	notifs := make([]map[string]any, 0, len(bundle.Notifications))
	for _, n := range bundle.Notifications {
		recent := slices.Clone(n.RecentActorIDs)
		if recent == nil {
			recent = []string{}
		}
		item := map[string]any{
			"notificationId":     n.NotificationID,
			"recipientAccountId": n.RecipientAccountID,
			"category":           n.Category,
			"eventType":          n.EventType,
			"recentActorIds":     recent,
			"actorCount":         n.ActorCount,
			"title":              n.Title,
			"priority":           n.Priority,
			"readAt":             n.ReadAt,
			"createdAt":          n.CreatedAt,
			"updatedAt":          n.UpdatedAt,
		}
		if n.ActorAccountID != "" {
			item["actorAccountId"] = n.ActorAccountID
		}
		if n.ActorUID > 0 {
			item["actorUid"] = n.ActorUID
		}
		if n.TargetKind != "" {
			item["targetKind"] = n.TargetKind
		}
		if n.TargetID != "" {
			item["targetId"] = n.TargetID
		}
		if n.Summary != "" {
			item["summary"] = n.Summary
		}
		if n.LinkPath != "" {
			item["linkPath"] = n.LinkPath
		}
		notifs = append(notifs, item)
	}

	norm := api.NormalizeSettings(bundle.Settings)
	matrix := make(map[string]any, 6)
	for _, cat := range api.AllCategories() {
		ch := norm.Matrix[cat]
		matrix[cat] = map[string]any{
			"inApp":       ch.InApp,
			"realtime":    ch.Realtime,
			"webPush":     ch.WebPush,
			"mobilePush":  ch.MobilePush,
			"emailDigest": ch.EmailDigest,
		}
	}
	settings := map[string]any{
		"matrix":          matrix,
		"digestFrequency": norm.DigestFrequency,
		"digestLocalHour": norm.DigestLocalHour,
		"dndEnabled":      norm.DNDEnabled,
		"dndStartHour":    norm.DNDStartHour,
		"dndEndHour":      norm.DNDEndHour,
		"updatedAt":       norm.UpdatedAt,
	}

	webSubs := make([]map[string]any, 0, len(bundle.WebPushSubscriptions))
	for _, sub := range bundle.WebPushSubscriptions {
		row := map[string]any{
			"subscriptionId": sub.SubscriptionID,
			"endpoint":       sub.Endpoint,
			"createdAt":      sub.CreatedAt,
			"updatedAt":      sub.UpdatedAt,
		}
		if sub.UserAgent != "" {
			row["userAgent"] = sub.UserAgent
		}
		webSubs = append(webSubs, row)
	}

	devTokens := make([]map[string]any, 0, len(bundle.DevicePushTokens))
	for _, dev := range bundle.DevicePushTokens {
		row := map[string]any{
			"deviceId":  dev.DeviceID,
			"platform":  dev.Platform,
			"createdAt": dev.CreatedAt,
			"updatedAt": dev.UpdatedAt,
		}
		if dev.DeviceName != "" {
			row["deviceName"] = dev.DeviceName
		}
		devTokens = append(devTokens, row)
	}

	payload := map[string]any{
		"notifications":        notifs,
		"settings":             settings,
		"webPushSubscriptions": webSubs,
		"devicePushTokens":     devTokens,
	}
	if bundle.DigestState != nil {
		payload["digestState"] = map[string]any{
			"lastDigestAt":        bundle.DigestState.LastDigestAt,
			"lastDigestLocalDate": bundle.DigestState.LastDigestLocalDate,
			"lastDigestCount":     bundle.DigestState.LastDigestCount,
			"updatedAt":           bundle.DigestState.UpdatedAt,
		}
	}
	return json.MarshalIndent(payload, "", "  ")
}
