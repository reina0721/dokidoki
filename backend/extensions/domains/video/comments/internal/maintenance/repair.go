package maintenance

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
)

const legacyFloorRepairDef = "comments.floor.v1:reconcile-legacy-video-comment-floor-sequences"

// Repair reconciles per-videoId legacy floor counters ("KVID-<videoId>")
// against active and archived comments.
func Repair(st datastore.Store) (port.Repair, error) {
	sum := sha256.Sum256([]byte(legacyFloorRepairDef))
	def := hex.EncodeToString(sum[:])
	return port.NewRepair(
		"comments.floor",
		1,
		def,
		func(cp port.Checkpoint) bool { return cp.Phase == 0 || cp.Phase == 1 },
		func(ctx context.Context, cp port.Checkpoint, batch port.Batch) (port.Checkpoint, bool, error) {
			if st == nil {
				return cp, false, errors.New("comments datastore unavailable")
			}
			colName := "video-comments"
			if cp.Phase == 1 {
				colName = "removed-video-comments"
			}
			var lastVideoID int64
			if len(cp.Token) > 0 {
				parsed, err := strconv.ParseInt(string(cp.Token), 10, 64)
				if err != nil {
					return cp, false, err
				}
				lastVideoID = parsed
			}
			var groups []struct {
				VideoID  int64 `store:"_id"`
				MaxIndex int64 `store:"maxIndex"`
			}
			err := st.Collection(colName).AggregateGroup(ctx, datastore.GroupQuery{
				Match: datastore.And(
					datastore.Exists("videoId", true),
					datastore.Gt("videoId", lastVideoID),
					datastore.Exists("commentIndex", true),
					datastore.Gt("commentIndex", int64(0)),
				),
				GroupBy: []string{"videoId"},
				Metrics: []datastore.GroupMetric{{As: "maxIndex", Func: datastore.AggMax, Field: "commentIndex"}},
				Sort:    []datastore.SortField{datastore.Asc("videoId")},
				Limit:   int64(batch.Limit),
			}, &groups)
			if err != nil {
				return cp, false, err
			}
			for _, g := range groups {
				if g.VideoID <= 0 || g.MaxIndex <= 0 {
					continue
				}
				cp.Checked++
				seqKey := "KVID-" + strconv.FormatInt(g.VideoID, 10)
				current, err := st.EnsureSequenceAtLeast(ctx, seqKey, 0)
				if err != nil {
					return cp, false, err
				}
				if current < g.MaxIndex {
					cp.Pending++
					if batch.Apply {
						if _, err := st.EnsureSequenceAtLeast(ctx, seqKey, g.MaxIndex); err != nil {
							return cp, false, err
						}
						cp.Changed++
					}
				}
				cp.Cursor++
				lastVideoID = g.VideoID
			}
			if len(groups) < batch.Limit {
				if cp.Phase == 0 {
					cp.Phase = 1
					cp.Token = nil
					return cp, false, nil
				}
				cp.Token = []byte(strconv.FormatInt(lastVideoID, 10))
				return cp, true, nil
			}
			cp.Token = []byte(strconv.FormatInt(lastVideoID, 10))
			return cp, false, nil
		},
	)
}

const uuidFloorRepairDef = "comments.uuidfloor.v1:reconcile-video-comment-uuid-sequences"

// RepairUUIDFloor reconciles per-videoUuid floor counters ("video-comment:<videoUuid>")
// against active and archived modern comments.
func RepairUUIDFloor(st datastore.Store) (port.Repair, error) {
	sum := sha256.Sum256([]byte(uuidFloorRepairDef))
	def := hex.EncodeToString(sum[:])
	return port.NewRepair(
		"comments.uuidfloor",
		1,
		def,
		func(cp port.Checkpoint) bool { return cp.Phase == 0 || cp.Phase == 1 },
		func(ctx context.Context, cp port.Checkpoint, batch port.Batch) (port.Checkpoint, bool, error) {
			if st == nil {
				return cp, false, errors.New("comments datastore unavailable")
			}
			active := st.Collection("video-comments")
			removed := st.Collection("removed-video-comments")
			lastID := string(cp.Token)

			reconcile := func(videoUUID string) error {
				maxFloor := int64(0)
				for _, col := range []datastore.Collection{active, removed} {
					var row struct {
						Floor int64 `store:"floor"`
					}
					err := col.FindOne(ctx, datastore.Eq("videoUuid", videoUUID), datastore.FindOneOptions{
						Sort:       []datastore.SortField{datastore.Desc("floor")},
						Projection: []string{"floor"},
					}, &row)
					if err != nil && !errors.Is(err, datastore.ErrNotFound) {
						return err
					}
					if row.Floor > maxFloor {
						maxFloor = row.Floor
					}
				}
				if maxFloor <= 0 {
					return nil
				}
				cp.Checked++
				seqKey := "video-comment:" + videoUUID
				current, err := st.EnsureSequenceAtLeast(ctx, seqKey, 0)
				if err != nil {
					return err
				}
				if current < maxFloor {
					cp.Pending++
					if batch.Apply {
						if _, err := st.EnsureSequenceAtLeast(ctx, seqKey, maxFloor); err != nil {
							return err
						}
						cp.Changed++
					}
				}
				return nil
			}

			col := active
			if cp.Phase == 1 {
				col = removed
			}
			var groups []struct {
				ID string `store:"_id"`
			}
			err := col.AggregateGroup(ctx, datastore.GroupQuery{
				Match: datastore.And(
					datastore.Exists("videoUuid", true),
					datastore.Gt("videoUuid", lastID),
				),
				GroupBy: []string{"videoUuid"},
				Sort:    []datastore.SortField{datastore.Asc("videoUuid")},
				Limit:   int64(batch.Limit),
			}, &groups)
			if err != nil {
				return cp, false, err
			}
			ids := make([]string, 0, len(groups))
			for _, g := range groups {
				if g.ID != "" {
					ids = append(ids, g.ID)
				}
			}
			for _, id := range ids {
				if err := reconcile(id); err != nil {
					return cp, false, err
				}
				cp.Cursor++
				lastID = id
			}
			if len(ids) < batch.Limit {
				if cp.Phase == 0 {
					cp.Phase = 1
					cp.Token = nil
					return cp, false, nil
				}
				cp.Token = []byte(lastID)
				return cp, true, nil
			}
			cp.Token = []byte(lastID)
			return cp, false, nil
		},
	)
}

const voteCountersRepairDef = "comments.votecounters.v1:reconcile-video-comment-votes-into-video-comments"

// RepairVoteCounters reconciles cached upvotes/downvotes on video-comments from video-comment-votes.
func RepairVoteCounters(st datastore.Store) (port.Repair, error) {
	sum := sha256.Sum256([]byte(voteCountersRepairDef))
	def := hex.EncodeToString(sum[:])
	return port.NewRepair(
		"comments.votecounters",
		1,
		def,
		func(cp port.Checkpoint) bool { return cp.Phase == 0 },
		func(ctx context.Context, cp port.Checkpoint, batch port.Batch) (port.Checkpoint, bool, error) {
			if st == nil {
				return cp, false, errors.New("comments datastore unavailable")
			}
			comments := st.Collection("video-comments")
			votes := st.Collection("video-comment-votes")
			lastID := string(cp.Token)

			type row struct {
				CommentID string `store:"commentId"`
				Upvotes   int64  `store:"upvotes"`
				Downvotes int64  `store:"downvotes"`
			}
			var rows []row
			if err := comments.Find(ctx, datastore.Gt("commentId", lastID), datastore.FindOptions{
				Projection: []string{"commentId", "upvotes", "downvotes"},
				Sort:       []datastore.SortField{datastore.Asc("commentId")},
				Limit:      int64(batch.Limit),
			}, &rows); err != nil {
				return cp, false, err
			}
			for _, r := range rows {
				up, err := votes.Count(ctx, datastore.And(datastore.Eq("commentId", r.CommentID), datastore.Eq("direction", api.VoteUp)))
				if err != nil {
					return cp, false, err
				}
				down, err := votes.Count(ctx, datastore.And(datastore.Eq("commentId", r.CommentID), datastore.Eq("direction", api.VoteDown)))
				if err != nil {
					return cp, false, err
				}
				cp.Checked++
				if r.Upvotes != up || r.Downvotes != down {
					cp.Pending++
					if batch.Apply {
						if _, err := comments.UpdateOne(
							ctx,
							datastore.Eq("commentId", r.CommentID),
							datastore.NewMutation().Set("upvotes", up).Set("downvotes", down),
							false,
						); err != nil {
							return cp, false, err
						}
						cp.Changed++
					}
				}
				cp.Cursor++
				lastID = r.CommentID
			}
			cp.Token = []byte(lastID)
			if len(rows) < batch.Limit {
				return cp, true, nil
			}
			return cp, false, nil
		},
	)
}
