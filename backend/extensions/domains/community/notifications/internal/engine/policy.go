package engine

import (
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/notifications/api"
)

// ResolveLocation loads an IANA timezone, falling back to UTC if empty or invalid.
func ResolveLocation(timezone string) (*time.Location, string) {
	tz := strings.TrimSpace(timezone)
	if tz == "" {
		return time.UTC, "UTC"
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return time.UTC, "UTC"
	}
	return loc, tz
}

// IsInQuietHours reports whether now falls inside the user's configured DND quiet hours
// evaluated in the user's local IANA timezone. Correctly handles overnight wraps (e.g. 23 -> 7).
func IsInQuietHours(now time.Time, timezone string, settings api.NotificationSettings) bool {
	if !settings.DNDEnabled {
		return false
	}
	loc, _ := ResolveLocation(timezone)
	hour := now.In(loc).Hour()
	start := settings.DNDStartHour
	end := settings.DNDEndHour
	if start == end {
		return true
	}
	if start < end {
		return hour >= start && hour < end
	}
	return hour >= start || hour < end
}

// IsDigestDue reports whether a user with settings and prior digest state should receive
// an email digest at instant now evaluated in their local IANA timezone.
// Returns (due, localDateYYYYMMDD).
func IsDigestDue(now time.Time, timezone string, settings api.NotificationSettings, state api.DigestState) (bool, string) {
	if settings.DigestFrequency != api.DigestDaily && settings.DigestFrequency != api.DigestWeekly {
		return false, ""
	}
	loc, _ := ResolveLocation(timezone)
	localNow := now.In(loc)
	localDate := localNow.Format("2006-01-02")
	if localNow.Hour() != settings.DigestLocalHour {
		return false, localDate
	}
	if state.LastDigestLocalDate == localDate {
		return false, localDate
	}
	if settings.DigestFrequency == api.DigestWeekly && localNow.Weekday() != time.Monday {
		return false, localDate
	}
	return true, localDate
}

// DigestEnabledCategories returns the sorted categories where EmailDigest is enabled in settings.
func DigestEnabledCategories(settings api.NotificationSettings) []string {
	norm := api.NormalizeSettings(settings)
	out := make([]string, 0, 6)
	for _, cat := range api.AllCategories() {
		if norm.Matrix[cat].EmailDigest {
			out = append(out, cat)
		}
	}
	return out
}

// NormalizeNoticeEvent canonicalizes category, event type, and priority for an incoming event.
func NormalizeNoticeEvent(ev api.NoticeEvent) (api.NoticeEvent, error) {
	ev.RecipientAccountID = strings.TrimSpace(ev.RecipientAccountID)
	ev.ActorAccountID = strings.TrimSpace(ev.ActorAccountID)
	ev.Category = strings.ToLower(strings.TrimSpace(ev.Category))
	ev.EventType = strings.ToLower(strings.TrimSpace(ev.EventType))
	ev.TargetKind = strings.TrimSpace(ev.TargetKind)
	ev.TargetID = strings.TrimSpace(ev.TargetID)
	ev.Title = strings.TrimSpace(ev.Title)
	ev.Summary = strings.TrimSpace(ev.Summary)
	ev.LinkPath = strings.TrimSpace(ev.LinkPath)
	ev.Priority = strings.ToLower(strings.TrimSpace(ev.Priority))

	if ev.EventType == "" {
		return ev, api.ErrInvalidEventType
	}
	inferredCat, known := api.CategoryForEvent(ev.EventType)
	if !known {
		return ev, api.ErrInvalidEventType
	}
	if ev.Category == "" {
		ev.Category = inferredCat
	} else if !api.ValidCategory(ev.Category) {
		return ev, api.ErrInvalidCategory
	}

	if api.IsSystemEvent(ev.EventType) || ev.Priority == api.PriorityCritical {
		ev.Priority = api.PriorityCritical
	} else {
		ev.Priority = api.PriorityNormal
	}
	return ev, nil
}
