// Package maintenance contains comments' native read-only index maintenance plan.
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

var commentIndexPlans = []indexPlan{
	{id: "comments.id", collection: "video-comments", keys: []string{"commentId"}, unique: true},
	{id: "comments.floor", collection: "video-comments", keys: []string{"videoUuid", "floor"}, unique: true},
	{id: "comments.target-floor", collection: "video-comments", keys: []string{"targetType", "targetId", "floor"}, unique: true},
	{id: "comments.hot", collection: "video-comments", keys: []string{"targetType", "targetId", "rootCommentId", "pinned", "hotScore", "commentId"}},
	{id: "comments.latest", collection: "video-comments", keys: []string{"targetType", "targetId", "rootCommentId", "createdAt", "commentId"}},
	{id: "comments.replies", collection: "video-comments", keys: []string{"rootCommentId", "createdAt", "commentId"}},
	{id: "comments.author-only", collection: "video-comments", keys: []string{"targetType", "targetId", "isTargetAuthor", "rootCommentId", "createdAt"}},
	{id: "comments.paragraph", collection: "video-comments", keys: []string{"targetType", "targetId", "paragraphHash", "rootCommentId", "createdAt"}},
	{id: "comments.block", collection: "video-comments", keys: []string{"targetType", "targetId", "blockId", "rootCommentId", "createdAt"}},
	{id: "comments.moderation", collection: "video-comments", keys: []string{"targetType", "targetId", "moderationStatus", "createdAt"}},
	{id: "comments.author-export", collection: "video-comments", keys: []string{"accountId", "createdAt"}},
	{id: "comments.archive-id", collection: "removed-video-comments", keys: []string{"commentId"}, unique: true},
	{id: "comments.votes", collection: "video-comment-votes", keys: []string{"commentId", "accountId"}, unique: true},
	{id: "comments.votes.tally", collection: "video-comment-votes", keys: []string{"commentId", "direction"}},
}

func Inspection(st datastore.Store) port.Inspection {
	return port.Inspection{ID: "comments", Version: 1, Inspect: func(ctx context.Context) ([]port.Finding, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if st == nil {
			return nil, errors.New("comments datastore unavailable")
		}
		statsByCol := make(map[string]datastore.CollectionStats, 3)
		out := make([]port.Finding, 0, len(commentIndexPlans)*3)
		for _, p := range commentIndexPlans {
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
