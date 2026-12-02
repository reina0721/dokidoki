package videos

import "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"

func RegisterRetention(out maintenance.RetentionSink) error {
	return out.AddReport(maintenance.Retention{ID: "videos", Views: []maintenance.RetentionView{
		{Name: "retention-videos-archive", Counts: maintenance.Flags("numericId", "operatorPresent", "operatorUidNumeric", "editTimeNumeric", "contentPresent")},
	}})
}
