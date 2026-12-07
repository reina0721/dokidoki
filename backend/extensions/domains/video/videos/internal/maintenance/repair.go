package maintenance

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"

	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
)

func Repair(conn docconn.Connection) (port.Repair, error) {
	return docconn.NewSequenceBuilder(conn).SequenceRepair(docconn.SequencePlan{
		ID: "videos.id", Version: 1, Namespace: "video", Maximum: 1<<53 - 1, SeedEmpty: true,
		Sources: []docconn.SequenceSource{{Collection: "videos", Value: "videoId", Group: ""}, {Collection: "removed-videos", Value: "videoId", Group: ""}},
		Counter: func(_ context.Context, group int64) string { return "video" },
	})
}
