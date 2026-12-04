package maintenance

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"

	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
)

func Repair(conn dbconn.Connection) (port.Repair, error) {
	return dbconn.NewSequenceBuilder(conn).SequenceRepair(dbconn.SequencePlan{
		ID: "videos.id", Version: 1, Namespace: "video", Maximum: 1<<53 - 1, SeedEmpty: true,
		Sources: []dbconn.SequenceSource{{Collection: "videos", Value: "videoId", Group: ""}, {Collection: "removed-videos", Value: "videoId", Group: ""}},
		Counter: func(_ context.Context, group int64) string { return "video" },
	})
}
