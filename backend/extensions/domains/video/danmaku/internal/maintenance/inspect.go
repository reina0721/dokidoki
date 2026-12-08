// Package maintenance contains danmaku's native read-only index maintenance plan.
package maintenance

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
)

type indexPlan struct {
	id         string
	collection string
	keys       []string
	unique     bool
}

var plans = []indexPlan{
	{id: "danmaku.id", collection: "danmakus", keys: []string{"danmakuId"}, unique: true},
	{id: "danmaku.timeline", collection: "danmakus", keys: []string{"videoUuid", "timeSeconds", "createdAt"}},
	{id: "danmaku.part_timeline", collection: "danmakus", keys: []string{"videoUuid", "partId", "timeSeconds", "createdAt"}},
	{id: "danmaku.part_day", collection: "danmakus", keys: []string{"videoUuid", "partId", "dayKey", "timeSeconds"}},
	{id: "danmaku.part_pool", collection: "danmakus", keys: []string{"videoUuid", "partId", "pool", "timeSeconds"}},
	{id: "danmaku.part_pool_account", collection: "danmakus", keys: []string{"videoUuid", "partId", "pool", "accountId"}},
	{id: "danmaku.removed.id", collection: "removed-danmakus", keys: []string{"danmakuId"}, unique: true},
	{id: "danmaku.removed.video", collection: "removed-danmakus", keys: []string{"videoUuid", "removedAt"}},
	{id: "danmaku.upvotes.unique", collection: "danmaku-upvotes", keys: []string{"danmakuId", "accountId"}, unique: true},
	{id: "danmaku.upvotes.account", collection: "danmaku-upvotes", keys: []string{"accountId", "createdAt"}},
	{id: "danmaku.masks.segment", collection: "danmaku-mask-segments", keys: []string{"videoUuid", "partId", "segmentIndex"}, unique: true},
	{id: "danmaku.masks.range", collection: "danmaku-mask-segments", keys: []string{"videoUuid", "partId", "startMs", "endMs"}},
}

func Inspection(store datastore.Store) port.Inspection {
	return port.Inspection{
		ID:      "danmaku",
		Version: 1,
		Inspect: func(ctx context.Context) ([]port.Finding, error) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if store == nil {
				return nil, errors.New("datastore unavailable")
			}
			statsByCol := make(map[string]datastore.CollectionStats)
			out := make([]port.Finding, 0, len(plans)*3)
			for _, p := range plans {
				stats, ok := statsByCol[p.collection]
				if !ok {
					var err error
					stats, err = store.Inspect(ctx, p.collection)
					if err != nil {
						return nil, err
					}
					statsByCol[p.collection] = stats
				}
				out = append(out, port.Finding{ID: p.id, Class: "data.documents", Count: stats.Count})
				if hasIndex(stats.Indexes, p.keys, p.unique) {
					out = append(out, port.Finding{ID: p.id, Class: "index.present", Count: 1})
					if p.unique {
						out = append(out, port.Finding{ID: p.id, Class: "data.unique-enforced", Count: 1})
					}
				} else {
					out = append(out, port.Finding{ID: p.id, Class: "index.missing", Count: 1})
				}
			}
			slices.SortFunc(out, func(a, b port.Finding) int {
				return cmp.Or(
					cmp.Compare(a.ID, b.ID),
					cmp.Compare(a.Class, b.Class),
					cmp.Compare(a.Dimension, b.Dimension),
					cmp.Compare(a.Representation, b.Representation),
				)
			})
			return out, nil
		},
	}
}

func hasIndex(indexes []datastore.IndexInfo, wantKeys []string, wantUnique bool) bool {
	for _, idx := range indexes {
		if wantUnique && !idx.Unique {
			continue
		}
		if len(idx.Keys) != len(wantKeys) {
			continue
		}
		match := true
		for i, k := range idx.Keys {
			field, _, _ := strings.Cut(k, ":")
			if field != wantKeys[i] {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}
