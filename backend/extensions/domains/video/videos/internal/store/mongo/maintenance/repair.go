package maintenance

import (
	"context"

	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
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
		ID: "videos.id", Version: 1, Namespace: "video", Maximum: 1<<53 - 1, SeedEmpty: true,
		Sources: []source{{Collection: "videos", Value: "videoId", Group: ""}, {Collection: "removed-videos", Value: "videoId", Group: ""}},
		Counter: func(_ context.Context, group int64) string { return "video" },
	})
}
