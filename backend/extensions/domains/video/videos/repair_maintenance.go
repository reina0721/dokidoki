package videos

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
)

type RepairSink interface {
	AddRepair(maintenance.Repair) error
}

func RegisterRepair(out RepairSink) error {
	return out.AddRepair(maintenance.Repair{
		ID: "videos.id", Version: 1, Namespace: "video", Maximum: 1<<53 - 1, SeedEmpty: true,
		Sources: []maintenance.Source{{Collection: "videos", Value: "videoId", Group: ""}, {Collection: "removed-videos", Value: "videoId", Group: ""}},
		Counter: func(_ context.Context, group int64) string { return "video" },
	})
}
