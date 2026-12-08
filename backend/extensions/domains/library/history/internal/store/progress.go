package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/api"
)

const collectionPlaybackProgress = "playback-progress"

type ProgressRepo struct {
	store datastore.Store
}

func NewProgressRepo(store datastore.Store) ProgressRepo {
	return ProgressRepo{store: store}
}

type partProgressDoc struct {
	PartID          string  `store:"partId"`
	PositionSeconds float64 `store:"positionSeconds"`
	DurationSeconds float64 `store:"durationSeconds"`
	Completed       bool    `store:"completed"`
	DeviceID        string  `store:"deviceId,omitempty"`
	ClientUpdatedAt int64   `store:"clientUpdatedAt"`
	UpdatedAt       int64   `store:"updatedAt"`
}

type playbackProgressDoc struct {
	AccountID  string                     `store:"accountId"`
	UID        int64                      `store:"uid"`
	VideoUUID  string                     `store:"videoUuid"`
	VideoID    int64                      `store:"videoId,omitempty"`
	LastPartID string                     `store:"lastPartId"`
	Parts      map[string]partProgressDoc `store:"parts"`
	UpdatedAt  int64                      `store:"updatedAt"`
}

func toPlaybackProgressAPI(d playbackProgressDoc) api.PlaybackProgress {
	parts := make(map[string]api.PartProgress, len(d.Parts))
	for k, v := range d.Parts {
		parts[k] = api.PartProgress{
			PartID:          v.PartID,
			PositionSeconds: v.PositionSeconds,
			DurationSeconds: v.DurationSeconds,
			Completed:       v.Completed,
			DeviceID:        v.DeviceID,
			ClientUpdatedAt: v.ClientUpdatedAt,
			UpdatedAt:       v.UpdatedAt,
		}
	}
	return api.PlaybackProgress{
		AccountID:  d.AccountID,
		UID:        d.UID,
		VideoUUID:  d.VideoUUID,
		VideoID:    d.VideoID,
		LastPartID: d.LastPartID,
		Parts:      parts,
		UpdatedAt:  d.UpdatedAt,
	}
}

// UpsertProgressBatch atomically persists coalesced playback progress items while enforcing the
// monotonic clientUpdatedAt guard so stale out-of-order pings never overwrite newer state.
func (r ProgressRepo) UpsertProgressBatch(ctx context.Context, items []api.ProgressSyncInput) error {
	if len(items) == 0 {
		return nil
	}
	if r.store == nil {
		return errors.New("history datastore unavailable")
	}
	for _, item := range items {
		if err := r.upsertOneProgress(ctx, item); err != nil {
			return err
		}
	}
	return nil
}

func (r ProgressRepo) upsertOneProgress(ctx context.Context, in api.ProgressSyncInput) error {
	match := datastore.And(
		datastore.Eq("accountId", in.AccountID),
		datastore.Eq("videoUuid", in.VideoUUID),
	)
	newPart := partProgressDoc{
		PartID:          in.PartID,
		PositionSeconds: in.PositionSeconds,
		DurationSeconds: in.DurationSeconds,
		Completed:       in.Completed,
		DeviceID:        in.DeviceID,
		ClientUpdatedAt: in.ClientUpdatedAt,
		UpdatedAt:       in.UpdatedAt,
	}

	col := r.store.Collection(collectionPlaybackProgress)
	runOnce := func() error {
		return r.store.WithinTx(ctx, func(txCtx context.Context) error {
			var existing playbackProgressDoc
			err := col.FindOne(txCtx, match, datastore.FindOneOptions{}, &existing)
			if errors.Is(err, datastore.ErrNotFound) {
				doc := playbackProgressDoc{
					AccountID:  in.AccountID,
					UID:        in.UID,
					VideoUUID:  in.VideoUUID,
					VideoID:    in.VideoID,
					LastPartID: in.PartID,
					Parts:      map[string]partProgressDoc{in.PartID: newPart},
					UpdatedAt:  in.UpdatedAt,
				}
				return col.InsertOne(txCtx, doc)
			}
			if err != nil {
				return err
			}
			if existing.Parts == nil {
				existing.Parts = map[string]partProgressDoc{}
			}
			existing.UID = in.UID
			if in.VideoID > 0 {
				existing.VideoID = in.VideoID
			}
			oldPart, hasPart := existing.Parts[in.PartID]
			isMonotonicNewer := !hasPart || in.ClientUpdatedAt >= oldPart.ClientUpdatedAt
			isLatestForVideo := isMonotonicNewer && in.UpdatedAt >= existing.UpdatedAt
			if isMonotonicNewer {
				existing.Parts[in.PartID] = newPart
			}
			if isLatestForVideo {
				existing.LastPartID = in.PartID
				existing.UpdatedAt = in.UpdatedAt
			}
			_, err = col.ReplaceOne(txCtx, match, existing, false)
			return err
		})
	}
	err := runOnce()
	if errors.Is(err, datastore.ErrDuplicateKey) {
		err = runOnce()
	}
	return err
}

func (r ProgressRepo) GetProgress(ctx context.Context, accountID, videoUUID string) (api.PlaybackProgress, bool, error) {
	col, err := collection(r.store, collectionPlaybackProgress)
	if err != nil {
		return api.PlaybackProgress{}, false, err
	}
	var doc playbackProgressDoc
	err = col.FindOne(ctx, datastore.And(
		datastore.Eq("accountId", accountID),
		datastore.Eq("videoUuid", videoUUID),
	), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.PlaybackProgress{}, false, nil
	}
	if err != nil {
		return api.PlaybackProgress{}, false, err
	}
	return toPlaybackProgressAPI(doc), true, nil
}

func (r ProgressRepo) ListProgress(ctx context.Context, accountID string, page, pageSize int) ([]api.PlaybackProgress, int64, error) {
	col, err := collection(r.store, collectionPlaybackProgress)
	if err != nil {
		return nil, 0, err
	}
	filter := datastore.Eq("accountId", accountID)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.PlaybackProgress{}, 0, nil
	}
	skip := int64((page - 1) * pageSize)
	var docs []playbackProgressDoc
	err = col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("updatedAt"), datastore.Asc("videoUuid")},
		Skip:  skip,
		Limit: int64(pageSize),
	}, &docs)
	if err != nil {
		return nil, 0, err
	}
	out := make([]api.PlaybackProgress, 0, len(docs))
	for _, d := range docs {
		out = append(out, toPlaybackProgressAPI(d))
	}
	return out, total, nil
}
