package comments

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"strconv"
)

type RepairSink interface {
	AddRepair(maintenance.Repair) error
}

func RegisterRepair(out RepairSink) error {
	return out.AddRepair(maintenance.Repair{
		ID: "comments.floor", Version: 1, Namespace: "KVID-", Maximum: 1<<53 - 1, SeedEmpty: false,
		Sources: []maintenance.Source{{Collection: "video-comments", Value: "commentIndex", Group: "videoId"}, {Collection: "removed-video-comments", Value: "commentIndex", Group: "videoId"}},
		Counter: func(_ context.Context, group int64) string { return "KVID-" + strconv.FormatInt(group, 10) },
	})
}
