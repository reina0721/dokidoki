package maintenance

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
)

func Retention(ds datastore.Store, general, factor time.Duration, invalid error) port.Retention {
	return port.Retention{
		ID:       "verification",
		Version:  1,
		Validate: func() error { return invalid },
		Count: func(ctx context.Context, asOf time.Time) ([]port.Tally, error) {
			if ds == nil {
				return nil, errors.New("verification retention datastore unavailable")
			}
			generalRows, err := countChallengeRetention(ctx, ds, "general-email-verification-codes", "retention-verification-general", general, asOf)
			if err != nil {
				return nil, err
			}
			factorRows, err := countChallengeRetention(ctx, ds, "general-2fa-email-verification-codes", "retention-verification-factor", factor, asOf)
			if err != nil {
				return nil, err
			}
			totpRows, err := countTOTPRetention(ctx, ds)
			if err != nil {
				return nil, err
			}
			out := make([]port.Tally, 0, len(generalRows)+len(factorRows)+len(totpRows))
			out = append(out, generalRows...)
			out = append(out, factorRows...)
			out = append(out, totpRows...)
			return out, nil
		},
	}
}

func countChallengeRetention(ctx context.Context, ds datastore.Store, coll, group string, ttl time.Duration, asOf time.Time) ([]port.Tally, error) {
	y, m, d := asOf.Date()
	day := time.Date(y, m, d, 0, 0, 0, 0, asOf.Location()).UnixMilli()
	cutoff := asOf.Add(-ttl).UnixMilli()

	var (
		attemptQuotaToday    int64
		attemptUsesIssueTime int64
		createQuotaToday     int64
		expiredUnused        int64
		expiredWithCode      int64
		records              int64
		unclassified         int64
		unknownAttemptTime   int64
		unusedInsideTTL      int64
		usedCount            int64
		usedWithCode         int64
	)
	err := ds.ScanCollection(ctx, coll, 512, func(rows []datastore.RawDoc) error {
		for _, row := range rows {
			records++
			usedVal, hasUsed := row.Doc["used"].(bool)
			issuedMs, hasIssued := parseInt64Value(row.Doc["verificationCreatedDate"])
			lastRaw, existsLast := row.Doc["lastVerifierAttemptDate"]
			usesIssueTime := !existsLast || lastRaw == nil
			if usesIssueTime {
				attemptUsesIssueTime++
			}
			var attemptMs int64
			var hasAttempt bool
			if usesIssueTime {
				attemptMs, hasAttempt = issuedMs, hasIssued
			} else {
				attemptMs, hasAttempt = parseInt64Value(lastRaw)
			}
			if !hasAttempt {
				unknownAttemptTime++
			}
			codePresent := nonEmptyString(row.Doc["verificationCode"])
			sendsPositive := positiveNumber(row.Doc["totalCreateTimesToday"])
			attemptsPositive := positiveNumber(row.Doc["totalVerifierTimesToday"])

			if !hasUsed || !hasIssued {
				unclassified++
			}
			if hasUsed && usedVal {
				usedCount++
				if codePresent {
					usedWithCode++
				}
			}
			if hasUsed && !usedVal {
				if hasIssued && issuedMs < cutoff {
					expiredUnused++
					if codePresent {
						expiredWithCode++
					}
				}
				if hasIssued && issuedMs >= cutoff {
					unusedInsideTTL++
				}
				if sendsPositive && hasIssued && issuedMs >= day {
					createQuotaToday++
				}
				if attemptsPositive && hasAttempt && attemptMs >= day {
					attemptQuotaToday++
				}
			}
		}
		return nil
	})
	if err != nil && !errors.Is(err, datastore.ErrNotFound) {
		return nil, err
	}
	return []port.Tally{
		{Group: group, Class: "attemptQuotaToday", Count: attemptQuotaToday},
		{Group: group, Class: "attemptUsesIssueTime", Count: attemptUsesIssueTime},
		{Group: group, Class: "createQuotaToday", Count: createQuotaToday},
		{Group: group, Class: "expiredUnused", Count: expiredUnused},
		{Group: group, Class: "expiredWithCode", Count: expiredWithCode},
		{Group: group, Class: "records", Count: records},
		{Group: group, Class: "unclassified", Count: unclassified},
		{Group: group, Class: "unknownAttemptTime", Count: unknownAttemptTime},
		{Group: group, Class: "unusedInsideTTL", Count: unusedInsideTTL},
		{Group: group, Class: "used", Count: usedCount},
		{Group: group, Class: "usedWithCode", Count: usedWithCode},
	}, nil
}

func countTOTPRetention(ctx context.Context, ds datastore.Store) ([]port.Tally, error) {
	const group = "retention-verification-totp"
	var (
		backupMaterialPresent   int64
		enabled                 int64
		pending                 int64
		records                 int64
		recoveryMaterialPresent int64
		secretPresent           int64
		stateUnknown            int64
		uriPresent              int64
	)
	err := ds.ScanCollection(ctx, "user-totp-authenticators", 512, func(rows []datastore.RawDoc) error {
		for _, row := range rows {
			records++
			if b, ok := row.Doc["enabled"].(bool); ok {
				if b {
					enabled++
				} else {
					pending++
				}
			} else {
				stateUnknown++
			}
			if nonEmptyString(row.Doc["secret"]) {
				secretPresent++
			}
			if nonEmptyString(row.Doc["otpAuth"]) {
				uriPresent++
			}
			if nonEmptyString(row.Doc["recoveryCodeHash"]) {
				recoveryMaterialPresent++
			}
			if nonEmptySlice(row.Doc["backupCodeHash"]) {
				backupMaterialPresent++
			}
		}
		return nil
	})
	if err != nil && !errors.Is(err, datastore.ErrNotFound) {
		return nil, err
	}
	return []port.Tally{
		{Group: group, Class: "backupMaterialPresent", Count: backupMaterialPresent},
		{Group: group, Class: "enabled", Count: enabled},
		{Group: group, Class: "pending", Count: pending},
		{Group: group, Class: "records", Count: records},
		{Group: group, Class: "recoveryMaterialPresent", Count: recoveryMaterialPresent},
		{Group: group, Class: "secretPresent", Count: secretPresent},
		{Group: group, Class: "stateUnknown", Count: stateUnknown},
		{Group: group, Class: "uriPresent", Count: uriPresent},
	}, nil
}

func nonEmptyString(v any) bool {
	s, ok := v.(string)
	return ok && s != ""
}

func nonEmptySlice(v any) bool {
	switch s := v.(type) {
	case []any:
		return len(s) > 0
	case []string:
		return len(s) > 0
	default:
		return false
	}
}

func parseInt64Value(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int32:
		return int64(n), true
	case int64:
		return n, true
	case float64:
		if math.IsNaN(n) || math.IsInf(n, 0) || math.Trunc(n) != n {
			return 0, false
		}
		return int64(n), true
	default:
		return 0, false
	}
}

func positiveNumber(v any) bool {
	switch n := v.(type) {
	case int:
		return n > 0
	case int32:
		return n > 0
	case int64:
		return n > 0
	case float64:
		return !math.IsNaN(n) && n > 0
	default:
		return false
	}
}
