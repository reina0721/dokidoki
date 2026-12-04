package maintenance

import (
	"context"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"strconv"
)

type source = struct{ Collection, Value, Group string }
type sequencePlan = struct {
	ID, Namespace string
	Version       int
	Maximum       int64
	SeedEmpty     bool
	Sources       []source
	Counter       func(context.Context, int64) string
}
type RepairBuilder interface {
	SequenceRepair(sequencePlan) (port.Repair, error)
}

func Repair(native RepairBuilder) (port.Repair, error) {
	return native.SequenceRepair(sequencePlan{
		ID: "comments.floor", Version: 1, Namespace: "KVID-", Maximum: 1<<53 - 1, SeedEmpty: false,
		Sources: []source{{Collection: "video-comments", Value: "commentIndex", Group: "videoId"}, {Collection: "removed-video-comments", Value: "commentIndex", Group: "videoId"}},
		Counter: func(_ context.Context, group int64) string { return "KVID-" + strconv.FormatInt(group, 10) },
	})
}
