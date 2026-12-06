package service

import (
	"context"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/compliance/api"
)

// PolicyReader reads an account's real-name and youth-mode compliance snapshot.
type PolicyReader interface {
	GetPolicySnapshot(ctx context.Context, accountID string) (api.PolicySnapshot, error)
}

// Evaluator enforces age-rating access guards and Youth Mode curfew/quota/pool rules.
type Evaluator struct {
	Store PolicyReader
	Clock clock.Source
}

// EvaluateAccess implements contracts/infra/access.ComplianceEvaluator.
func (e Evaluator) EvaluateAccess(ctx context.Context, principal *access.Principal, contentRating string, youthApproved bool) (access.ComplianceDecision, error) {
	rating := strings.ToLower(strings.TrimSpace(contentRating))
	var snap api.PolicySnapshot
	if principal != nil && principal.AccountID != "" && e.Store != nil {
		var err error
		snap, err = e.Store.GetPolicySnapshot(ctx, principal.AccountID)
		if err != nil {
			return access.ComplianceDecision{}, err
		}
	}

	now := clock.Now(e.Clock)
	youthEnabled := snap.YouthMode != nil && snap.YouthMode.Enabled
	extended := youthEnabled && snap.YouthMode.ExtendedUntil != nil && *snap.YouthMode.ExtendedUntil > now.UnixMilli()

	if youthEnabled && !extended {
		loc := ResolveLocation(snap.YouthMode.Timezone)
		localNow := now.In(loc)
		if InCurfew(localNow.Hour(), snap.YouthMode.CurfewStartHour, snap.YouthMode.CurfewEndHour) {
			return access.ComplianceDecision{Allowed: false, Code: "youth_curfew", YouthOnly: true}, nil
		}
		today := localNow.Format("2006-01-02")
		used := 0
		if snap.YouthMode.UsageDay == today {
			used = snap.YouthMode.UsedSecondsToday
		}
		if snap.YouthMode.DailyLimitMinutes > 0 && used >= snap.YouthMode.DailyLimitMinutes*60 {
			return access.ComplianceDecision{Allowed: false, Code: "youth_quota_exceeded", YouthOnly: true}, nil
		}
		if !youthApproved || (rating != "" && rating != access.RatingAll) {
			return access.ComplianceDecision{Allowed: false, Code: "youth_pool_only", YouthOnly: true}, nil
		}
	}

	if rating == access.RatingAdult {
		verifiedAdult := principal != nil && snap.Verification != nil && snap.Verification.IsAdult
		if !verifiedAdult {
			return access.ComplianceDecision{Allowed: false, Code: "age_restricted", YouthOnly: youthEnabled}, nil
		}
	}

	return access.ComplianceDecision{Allowed: true, YouthOnly: youthEnabled}, nil
}

// InCurfew checks whether hour (0..23) falls inside [startHour, endHour), supporting midnight wrap-around (e.g. 22..6).
func InCurfew(hour, startHour, endHour int) bool {
	if startHour == endHour {
		return false
	}
	if startHour < endHour {
		return hour >= startHour && hour < endHour
	}
	return hour >= startHour || hour < endHour
}

// ResolveLocation loads a valid IANA timezone, falling back to Asia/Shanghai and then UTC.
func ResolveLocation(tz string) *time.Location {
	tz = strings.TrimSpace(tz)
	if tz != "" && !strings.EqualFold(tz, "local") {
		if loc, err := time.LoadLocation(tz); err == nil {
			return loc
		}
	}
	if loc, err := time.LoadLocation(api.DefaultTimezone); err == nil {
		return loc
	}
	return time.UTC
}

// ValidateTimezone ensures a caller-supplied timezone is a valid non-Local IANA identifier.
func ValidateTimezone(tz string) (string, bool) {
	tz = strings.TrimSpace(tz)
	if tz == "" || len(tz) > 64 || strings.EqualFold(tz, "local") {
		return "", false
	}
	if _, err := time.LoadLocation(tz); err != nil {
		return "", false
	}
	return tz, true
}
