package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/api"
)

const collectionConsumptionProgress = "consumption-progress"

type consumptionDoc struct {
	AccountID              string  `store:"accountId"`
	UID                    int64   `store:"uid"`
	TargetType             string  `store:"targetType"`
	TargetID               string  `store:"targetId"`
	ReadPercent            float64 `store:"readPercent,omitempty"`
	ParagraphHash          string  `store:"paragraphHash,omitempty"`
	PositionSeconds        float64 `store:"positionSeconds,omitempty"`
	DurationSeconds        float64 `store:"durationSeconds,omitempty"`
	WatchedDurationSeconds float64 `store:"watchedDurationSeconds,omitempty"`
	Completed              bool    `store:"completed"`
	Title                  string  `store:"title,omitempty"`
	DeviceID               string  `store:"deviceId,omitempty"`
	ClientUpdatedAt        int64   `store:"clientUpdatedAt"`
	UpdatedAt              int64   `store:"updatedAt"`
}

func toConsumptionAPI(d consumptionDoc) api.ConsumptionProgress {
	return api.ConsumptionProgress{
		AccountID:              d.AccountID,
		UID:                    d.UID,
		TargetType:             d.TargetType,
		TargetID:               d.TargetID,
		ReadPercent:            d.ReadPercent,
		ParagraphHash:          d.ParagraphHash,
		PositionSeconds:        d.PositionSeconds,
		DurationSeconds:        d.DurationSeconds,
		WatchedDurationSeconds: d.WatchedDurationSeconds,
		Completed:              d.Completed,
		Title:                  d.Title,
		DeviceID:               d.DeviceID,
		ClientUpdatedAt:        d.ClientUpdatedAt,
		UpdatedAt:              d.UpdatedAt,
	}
}

type ConsumptionRepo struct {
	store datastore.Store
}

func NewConsumptionRepo(store datastore.Store) ConsumptionRepo {
	return ConsumptionRepo{store: store}
}

// Sync atomically upserts cross-genre consumption progress while enforcing monotonic
// clientUpdatedAt ordering so out-of-order pings never regress state.
func (r ConsumptionRepo) Sync(ctx context.Context, in api.ConsumptionSyncInput) (api.ConsumptionProgress, bool, error) {
	if r.store == nil {
		return api.ConsumptionProgress{}, false, errors.New("history datastore unavailable")
	}
	col := r.store.Collection(collectionConsumptionProgress)
	match := datastore.And(
		datastore.Eq("accountId", in.AccountID),
		datastore.Eq("targetType", in.TargetType),
		datastore.Eq("targetId", in.TargetID),
	)

	var result consumptionDoc
	var accepted bool
	runOnce := func() error {
		return r.store.WithinTx(ctx, func(txCtx context.Context) error {
			var existing consumptionDoc
			err := col.FindOne(txCtx, match, datastore.FindOneOptions{}, &existing)
			if errors.Is(err, datastore.ErrNotFound) {
				doc := consumptionDoc{
					AccountID:              in.AccountID,
					UID:                    in.UID,
					TargetType:             in.TargetType,
					TargetID:               in.TargetID,
					ReadPercent:            in.ReadPercent,
					ParagraphHash:          in.ParagraphHash,
					PositionSeconds:        in.PositionSeconds,
					DurationSeconds:        in.DurationSeconds,
					WatchedDurationSeconds: in.WatchedDurationSeconds,
					Completed:              in.Completed,
					Title:                  in.Title,
					DeviceID:               in.DeviceID,
					ClientUpdatedAt:        in.ClientUpdatedAt,
					UpdatedAt:              in.UpdatedAt,
				}
				if err := col.InsertOne(txCtx, doc); err != nil {
					return err
				}
				result = doc
				accepted = true
				return nil
			}
			if err != nil {
				return err
			}
			if in.ClientUpdatedAt < existing.ClientUpdatedAt {
				result = existing
				accepted = false
				return nil
			}
			next := consumptionDoc{
				AccountID:              in.AccountID,
				UID:                    in.UID,
				TargetType:             in.TargetType,
				TargetID:               in.TargetID,
				ReadPercent:            in.ReadPercent,
				ParagraphHash:          in.ParagraphHash,
				PositionSeconds:        in.PositionSeconds,
				DurationSeconds:        in.DurationSeconds,
				WatchedDurationSeconds: in.WatchedDurationSeconds,
				Completed:              in.Completed,
				Title:                  existing.Title,
				DeviceID:               in.DeviceID,
				ClientUpdatedAt:        in.ClientUpdatedAt,
				UpdatedAt:              in.UpdatedAt,
			}
			if in.Title != "" {
				next.Title = in.Title
			}
			if _, err := col.ReplaceOne(txCtx, match, next, false); err != nil {
				return err
			}
			result = next
			accepted = true
			return nil
		})
	}
	err := runOnce()
	if errors.Is(err, datastore.ErrDuplicateKey) {
		err = runOnce()
	}
	if err != nil {
		return api.ConsumptionProgress{}, false, err
	}
	return toConsumptionAPI(result), accepted, nil
}

func (r ConsumptionRepo) Get(ctx context.Context, accountID, targetType, targetID string) (api.ConsumptionProgress, bool, error) {
	col, err := collection(r.store, collectionConsumptionProgress)
	if err != nil {
		return api.ConsumptionProgress{}, false, err
	}
	var doc consumptionDoc
	err = col.FindOne(ctx, datastore.And(
		datastore.Eq("accountId", accountID),
		datastore.Eq("targetType", targetType),
		datastore.Eq("targetId", targetID),
	), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.ConsumptionProgress{}, false, nil
	}
	if err != nil {
		return api.ConsumptionProgress{}, false, err
	}
	return toConsumptionAPI(doc), true, nil
}

func (r ConsumptionRepo) List(ctx context.Context, q api.ConsumptionListQuery) ([]api.ConsumptionProgress, int64, error) {
	col, err := collection(r.store, collectionConsumptionProgress)
	if err != nil {
		return nil, 0, err
	}
	filter := datastore.Eq("accountId", q.AccountID)
	if q.TargetType != "" {
		filter = datastore.And(filter, datastore.Eq("targetType", q.TargetType))
	}
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.ConsumptionProgress{}, 0, nil
	}
	skip := int64((q.Page - 1) * q.PageSize)
	var docs []consumptionDoc
	err = col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("updatedAt"), datastore.Asc("targetId")},
		Skip:  skip,
		Limit: int64(q.PageSize),
	}, &docs)
	if err != nil {
		return nil, 0, err
	}
	out := make([]api.ConsumptionProgress, 0, len(docs))
	for _, d := range docs {
		out = append(out, toConsumptionAPI(d))
	}
	return out, total, nil
}
