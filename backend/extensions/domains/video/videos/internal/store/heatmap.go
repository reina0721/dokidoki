package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/heatmap"
)

type heatmapDoc struct {
	VideoUUID    string  `store:"videoUuid"`
	PartID       int     `store:"partId"`
	Buckets      []int64 `store:"buckets"`
	TotalSamples int64   `store:"totalSamples"`
	UpdatedAt    int64   `store:"updatedAt"`
}

type HeatmapStore struct {
	Store datastore.Store
}

func (s HeatmapStore) FlushHeatmap(ctx context.Context, deltas map[heatmap.Key][heatmap.BucketCount]int64, now int64) error {
	if len(deltas) == 0 {
		return nil
	}
	if s.Store == nil {
		return errors.New("videos datastore unavailable")
	}

	type pendingDelta struct {
		key   heatmap.Key
		arr   [heatmap.BucketCount]int64
		total int64
	}
	pending := make([]pendingDelta, 0, len(deltas))
	keyFilters := make([]datastore.Filter, 0, len(deltas))
	for k, arr := range deltas {
		if k.VideoUUID == "" || k.PartID <= 0 {
			continue
		}
		var total int64
		for i := 0; i < heatmap.BucketCount; i++ {
			if arr[i] > 0 {
				total += arr[i]
			}
		}
		if total <= 0 {
			continue
		}
		pending = append(pending, pendingDelta{key: k, arr: arr, total: total})
		keyFilters = append(keyFilters, datastore.And(
			datastore.Eq("videoUuid", k.VideoUUID),
			datastore.Eq("partId", k.PartID),
		))
	}
	if len(pending) == 0 {
		return nil
	}

	col := s.Store.Collection("video-heatmaps")
	return s.Store.WithinTx(ctx, func(tx context.Context) error {
		var existing []heatmapDoc
		if err := col.Find(tx, datastore.Or(keyFilters...), datastore.FindOptions{}, &existing); err != nil {
			return err
		}
		byKey := make(map[heatmap.Key]heatmapDoc, len(existing))
		for _, doc := range existing {
			byKey[heatmap.Key{VideoUUID: doc.VideoUUID, PartID: doc.PartID}] = doc
		}
		ops := make([]datastore.BulkOp, 0, len(pending))
		for _, item := range pending {
			buckets := make([]int64, heatmap.BucketCount)
			var total int64
			if prev, ok := byKey[item.key]; ok {
				for i := 0; i < len(prev.Buckets) && i < heatmap.BucketCount; i++ {
					buckets[i] = prev.Buckets[i]
				}
				total = prev.TotalSamples
			}
			for i := 0; i < heatmap.BucketCount; i++ {
				if item.arr[i] > 0 {
					buckets[i] += item.arr[i]
				}
			}
			total += item.total
			ops = append(ops, datastore.BulkOp{
				Kind:   datastore.BulkUpdateOne,
				Filter: datastore.And(datastore.Eq("videoUuid", item.key.VideoUUID), datastore.Eq("partId", item.key.PartID)),
				Mutation: datastore.NewMutation().
					Set("videoUuid", item.key.VideoUUID).
					Set("partId", item.key.PartID).
					Set("buckets", buckets).
					Set("totalSamples", total).
					Set("updatedAt", now),
				Upsert: true,
			})
		}
		_, err := col.BulkWrite(tx, ops, false)
		return err
	})
}

func (s HeatmapStore) GetHeatmap(ctx context.Context, videoUUID string, partID int) (heatmap.RecordData, error) {
	if s.Store == nil {
		return heatmap.RecordData{}, errors.New("videos datastore unavailable")
	}
	var doc heatmapDoc
	err := s.Store.Collection("video-heatmaps").FindOne(
		ctx,
		datastore.And(datastore.Eq("videoUuid", videoUUID), datastore.Eq("partId", partID)),
		datastore.FindOneOptions{},
		&doc,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return heatmap.RecordData{}, nil
	}
	if err != nil {
		return heatmap.RecordData{}, err
	}
	var out heatmap.RecordData
	for i := 0; i < len(doc.Buckets) && i < heatmap.BucketCount; i++ {
		out.Buckets[i] = doc.Buckets[i]
	}
	out.TotalSamples = doc.TotalSamples
	out.UpdatedAt = doc.UpdatedAt
	return out, nil
}
