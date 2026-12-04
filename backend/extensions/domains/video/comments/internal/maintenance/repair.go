package maintenance

import (
	"context"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"strconv"
)

func Repair(conn dbconn.Connection) (port.Repair, error) {
	return dbconn.NewSequenceBuilder(conn).SequenceRepair(dbconn.SequencePlan{
		ID: "comments.floor", Version: 1, Namespace: "KVID-", Maximum: 1<<53 - 1, SeedEmpty: false,
		Sources: []dbconn.SequenceSource{{Collection: "video-comments", Value: "commentIndex", Group: "videoId"}, {Collection: "removed-video-comments", Value: "commentIndex", Group: "videoId"}},
		Counter: func(_ context.Context, group int64) string { return "KVID-" + strconv.FormatInt(group, 10) },
	})
}
