package sqlite

import (
	"context"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
)

func Inspection(db Database) maintenance.Inspection {
	return maintenance.Inspection{ID: "verification", Version: 1, Inspect: func(ctx context.Context) ([]maintenance.Finding, error) {
		run, err := db.Runner(ctx)
		if err != nil {
			return nil, err
		}
		var findings []maintenance.Finding
		for _, i := range []struct {
			id, table, columns string
			partial            bool
		}{
			{"verification.email", "verification_email_challenges", "email", true}, {"verification.email-lower", "verification_email_challenges", "kind,owner", false}, {"verification.email-created", "verification_email_challenges", "kind,created_ms", false},
			{"verification.factor-uuid", "verification_email_challenges", "kind,owner", false}, {"verification.factor-created", "verification_email_challenges", "kind,created_ms", false},
			{"verification.authenticator-uri", "verification_totp_devices", "otp_auth", false}, {"verification.authenticator-owner", "verification_totp_devices", "uuid,secret", false},
		} {
			var count int64
			err := run.QueryRowContext(ctx, `SELECT count(*) FROM pragma_index_list(?) i WHERE i."unique"=1 AND i.partial=? AND (SELECT group_concat(name,',' ORDER BY seqno) FROM pragma_index_info(i.name))=?`, i.table, i.partial, i.columns).Scan(&count)
			if err != nil {
				return nil, err
			}
			findings = append(findings, maintenance.Finding{ID: i.id, Class: "sqlite.unique-index", Count: count})
		}
		return findings, nil
	}}
}
func Retention(db Database, general, factor time.Duration, invalid error) maintenance.Retention {
	return maintenance.Retention{ID: "verification", Version: 1, Validate: func() error { return invalid }, Count: func(ctx context.Context, asOf time.Time) ([]maintenance.Tally, error) {
		run, err := db.Runner(ctx)
		if err != nil {
			return nil, err
		}
		var out []maintenance.Tally
		day := time.Date(asOf.Year(), asOf.Month(), asOf.Day(), 0, 0, 0, 0, asOf.Location()).UnixMilli()
		for _, v := range []struct {
			kind string
			ttl  time.Duration
		}{{"general", general}, {"factor", factor}} {
			cutoff := asOf.Add(-v.ttl).UnixMilli()
			labels := []string{"records", "used", "expiredUnused", "unusedInsideTTL", "unclassified", "usedWithCode", "expiredWithCode", "createQuotaToday", "attemptQuotaToday", "attemptUsesIssueTime", "unknownAttemptTime"}
			row := run.QueryRowContext(ctx, `SELECT count(*),count(*) FILTER (WHERE used),count(*) FILTER(WHERE NOT used AND created_ms<?),count(*) FILTER(WHERE NOT used AND created_ms>=?),0,count(*) FILTER(WHERE used AND code_present),count(*) FILTER(WHERE NOT used AND created_ms<? AND code_present),count(*) FILTER(WHERE NOT used AND sends_positive AND created_ms>=?),count(*) FILTER(WHERE NOT used AND attempts_positive AND attempt_ms>=?),count(*) FILTER(WHERE uses_issue_time),0 FROM verification_challenge_retention WHERE kind=?`, cutoff, cutoff, cutoff, day, day, v.kind)
			counts := make([]int64, len(labels))
			dest := make([]any, len(labels))
			for i := range counts {
				dest[i] = &counts[i]
			}
			if err := row.Scan(dest...); err != nil {
				return nil, err
			}
			for i, label := range labels {
				out = append(out, maintenance.Tally{Group: "retention-verification-" + v.kind, Class: label, Count: counts[i]})
			}
		}
		var counts [8]int64
		err = run.QueryRowContext(ctx, `SELECT count(*),count(*) FILTER(WHERE enabled),count(*) FILTER(WHERE NOT enabled),0,count(*) FILTER(WHERE secret_present),count(*) FILTER(WHERE uri_present),count(*) FILTER(WHERE backup_present),count(*) FILTER(WHERE recovery_present) FROM verification_device_retention`).Scan(&counts[0], &counts[1], &counts[2], &counts[3], &counts[4], &counts[5], &counts[6], &counts[7])
		if err != nil {
			return nil, err
		}
		for i, label := range []string{"records", "enabled", "pending", "stateUnknown", "secretPresent", "uriPresent", "backupMaterialPresent", "recoveryMaterialPresent"} {
			out = append(out, maintenance.Tally{Group: "retention-verification-totp", Class: label, Count: counts[i]})
		}
		return out, nil
	}}
}
