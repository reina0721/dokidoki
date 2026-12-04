package assets

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/internal/inventory"
)

type ReportInputs struct {
	Profiles, Groups, Videos media.Reader
	Facts                    api.InventoryFacts
	Reports                  maintenance.RetentionSink
}

func RegisterReport(in ReportInputs) error {
	return in.Reports.AddReport(inventory.Report(in.Facts, in.Profiles, in.Groups, in.Videos))
}
