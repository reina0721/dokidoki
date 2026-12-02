package comments

import "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"

func RegisterRetention(out maintenance.RetentionSink) error {
	return out.AddReport(maintenance.Retention{ID: "comments", Views: []maintenance.RetentionView{
		{Name: "retention-comments-archive", Counts: maintenance.Flags("numericVideoId", "numericFloor", "operatorPresent", "operatorUidNumeric", "routePresent", "contentPresent")},
	}})
}
