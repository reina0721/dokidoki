// Package maintenance contains this owner's native read-only maintenance plans.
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

var videoIndexPlans = []indexPlan{
	{id: "videos.active-id", collection: "videos", keys: []string{"videoId"}, unique: true},
	{id: "videos.archive-id", collection: "removed-videos", keys: []string{"videoId"}, unique: true},
	{id: "videos.pending", collection: "videos", keys: []string{"pendingReview", "editDateTime", "videoUuid"}},
	{id: "videos.latest", collection: "videos", keys: []string{"pendingReview", "uploadDate", "videoId"}},
	{id: "videos.popular", collection: "videos", keys: []string{"pendingReview", "watchedCount", "videoId"}},
	{id: "videos.author-feed", collection: "videos", keys: []string{"uploaderUUID", "pendingReview", "uploadDate", "videoId"}},
	{id: "videos.tags", collection: "videos", keys: []string{"pendingReview", "tagIds", "uploadDate"}},
	{id: "videos.partition", collection: "videos", keys: []string{"status", "visibility", "partition", "subPartition", "uploadDate"}},
}

func Inspection(st datastore.Store) port.Inspection {
	return port.Inspection{ID: "videos", Version: 1, Inspect: func(ctx context.Context) ([]port.Finding, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if st == nil {
			return nil, errors.New("videos datastore unavailable")
		}
		statsByCol := make(map[string]datastore.CollectionStats, 2)
		out := make([]port.Finding, 0, len(videoIndexPlans)*3)
		for _, p := range videoIndexPlans {
			stats, ok := statsByCol[p.collection]
			if !ok {
				var err error
				stats, err = st.Inspect(ctx, p.collection)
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
	}}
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
