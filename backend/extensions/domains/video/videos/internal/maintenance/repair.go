package maintenance

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
)

const (
	videoIDRepairDef = "videos.id.v1:reconcile-video-sequence-counter"
	maxVideoID       = int64(1<<53 - 1)
)

func Repair(st datastore.Store) (port.Repair, error) {
	sum := sha256.Sum256([]byte(videoIDRepairDef))
	def := hex.EncodeToString(sum[:])
	return port.NewRepair(
		"videos.id",
		1,
		def,
		func(cp port.Checkpoint) bool { return cp.Phase == 0 },
		func(ctx context.Context, cp port.Checkpoint, batch port.Batch) (port.Checkpoint, bool, error) {
			if st == nil {
				return cp, false, errors.New("videos datastore unavailable")
			}
			var highest int64
			for _, colName := range []string{"videos", "removed-videos"} {
				var row struct {
					ID int64 `store:"videoId"`
				}
				err := st.Collection(colName).FindOne(
					ctx,
					datastore.And(datastore.Gt("videoId", int64(0)), datastore.Lte("videoId", maxVideoID)),
					datastore.FindOneOptions{
						Sort:       []datastore.SortField{datastore.Desc("videoId")},
						Projection: []string{"videoId"},
					},
					&row,
				)
				if err != nil && !errors.Is(err, datastore.ErrNotFound) {
					return cp, false, err
				}
				if row.ID > highest {
					highest = row.ID
				}
			}
			cp.Checked++
			if highest > 0 {
				current, err := st.EnsureSequenceAtLeast(ctx, "video", 0)
				if err != nil {
					return cp, false, err
				}
				if current < highest {
					cp.Pending++
					if batch.Apply {
						if _, err := st.EnsureSequenceAtLeast(ctx, "video", highest); err != nil {
							return cp, false, err
						}
						cp.Changed++
					}
				}
			}
			cp.Cursor++
			return cp, true, nil
		},
	)
}
