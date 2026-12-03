package verification

import (
	"context"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	settings "github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// Only the report of this owner reads the two declared business TTL keys.
// The same loader and defaults are used by the code verifier.
func LoadRetention(ctx context.Context, section config.Section) (Settings, error) {
	mode, _ := section.Lookup("MONGO_MAINTENANCE_MODE")
	report, _ := section.Lookup("MONGO_MAINTENANCE_REPORT")
	if mode != "retention" || report != "" && report != "verification" {
		return Settings{}, ctx.Err()
	}
	return settings.Load(ctx, section)
}

type RetentionInputs struct {
	Settings Settings
	Reports  maintenance.RetentionSink
}

func RegisterRetention(in RetentionInputs) error {
	in.Settings = in.Settings.WithDefaults()
	return in.Reports.AddReport(maintenance.Retention{ID: "verification", Views: []maintenance.RetentionView{
		{Name: "retention-verification-general", Counts: challengeCounts(in.Settings.Email.TTL)},
		{Name: "retention-verification-factor", Counts: challengeCounts(in.Settings.FactorEmail.TTL)},
		{Name: "retention-verification-totp", Counts: maintenance.Flags("enabled", "pending", "stateUnknown", "secretPresent", "uriPresent", "backupMaterialPresent", "recoveryMaterialPresent")},
	}})
}

func challengeCounts(ttl time.Duration) func(time.Time) map[string]any {
	return func(now time.Time) map[string]any {
		y, m, d := now.Date()
		day := time.Date(y, m, d, 0, 0, 0, 0, now.Location()).UnixMilli()
		cutoff := now.Add(-ttl).UnixMilli()
		and := func(parts ...any) bson.M { return bson.M{"$and": parts} }
		cmp := func(op string, a, b any) bson.M { return bson.M{op: bson.A{a, b}} }
		used := cmp("$eq", "$used", true)
		unused := cmp("$eq", "$used", false)
		dates := cmp("$ne", "$issuedMs", nil)
		expired := and(unused, dates, cmp("$lt", "$issuedMs", cutoff))
		return map[string]any{
			"records": true,
			"used":    used, "expiredUnused": expired,
			"unusedInsideTTL": and(unused, dates, cmp("$gte", "$issuedMs", cutoff)),
			"unclassified":    bson.M{"$or": bson.A{cmp("$eq", "$used", nil), cmp("$eq", "$issuedMs", nil)}},
			"usedWithCode":    and(used, "$codePresent"), "expiredWithCode": and(expired, "$codePresent"),
			"createQuotaToday":     and(unused, "$sendsPositive", cmp("$gte", "$issuedMs", day)),
			"attemptQuotaToday":    and(unused, "$attemptsPositive", cmp("$gte", "$attemptMs", day)),
			"attemptUsesIssueTime": "$usesIssueTime", "unknownAttemptTime": cmp("$eq", "$attemptMs", nil),
		}
	}
}
