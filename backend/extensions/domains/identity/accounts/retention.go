package accounts

import "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"

func RegisterRetention(out maintenance.RetentionSink) error {
	return out.AddReport(maintenance.Retention{ID: "accounts", Views: []maintenance.RetentionView{
		{Name: "retention-accounts-auth", Counts: maintenance.Flags("tokenPresent", "passwordDigestPresent", "bootstrapHintPresent", "passwordHintPresent", "factorConfigured")},
	}})
}
