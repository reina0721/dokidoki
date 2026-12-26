package store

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

var articleIndexPlans = []indexPlan{
	{id: "articles-id", collection: articlesCollection, keys: []string{"articleId"}, unique: true},
	{id: "articles-no", collection: articlesCollection, keys: []string{"articleNo"}, unique: true},
	{id: "articles-public", collection: articlesCollection, keys: []string{"status", "visibility", "circleOnly", "publishedAt", "articleId"}},
	{id: "articles-author", collection: articlesCollection, keys: []string{"authorAccountId", "status", "createdAt"}},
	{id: "articles.circle-replied", collection: articlesCollection, keys: []string{"circleId", "status", "circlePinned", "lastRepliedAt"}},
	{id: "articles.circle-hot", collection: articlesCollection, keys: []string{"circleId", "status", "circlePinned", "hotScore"}},
	{id: "articles.circle-published", collection: articlesCollection, keys: []string{"circleId", "status", "circlePinned", "publishedAt"}},
	{id: "articles.circle-flair", collection: articlesCollection, keys: []string{"circleId", "status", "flairId", "circlePinned", "lastRepliedAt"}},
	{id: "articles.circle-essence", collection: articlesCollection, keys: []string{"circleId", "status", "circleEssence", "publishedAt"}},
	{id: "articles.partition-hot", collection: articlesCollection, keys: []string{"partition", "status", "visibility", "hotScore"}},
	{id: "articles-tags", collection: articlesCollection, keys: []string{"status", "tagIds", "publishedAt"}},
	{id: "articles.collaborators-array", collection: articlesCollection, keys: []string{"status", "collaboratorAccountIds", "publishedAt"}},
	{id: "articles.working-drafts.id", collection: workingDraftsCollection, keys: []string{"articleId"}, unique: true},
	{id: "articles.working-drafts.author", collection: workingDraftsCollection, keys: []string{"authorAccountId", "updatedAt"}},
	{id: "articles.revisions.unique", collection: revisionsCollection, keys: []string{"articleId", "revisionNumber"}, unique: true},
	{id: "articles.errata.id", collection: errataCollection, keys: []string{"errataId"}, unique: true},
	{id: "articles.errata.article", collection: errataCollection, keys: []string{"articleId", "status", "createdAt"}},
	{id: "articles.collaborators.unique", collection: collaboratorsCollection, keys: []string{"articleId", "accountId"}, unique: true},
	{id: "articles.collaborators.account", collection: collaboratorsCollection, keys: []string{"accountId", "status", "createdAt"}},
	{id: "articles.collaborators.article", collection: collaboratorsCollection, keys: []string{"articleId", "status", "sortOrder"}},
	{id: "articles.attachments.id", collection: attachmentsCollection, keys: []string{"attachmentId"}, unique: true},
	{id: "articles.attachments.article", collection: attachmentsCollection, keys: []string{"articleId", "sortOrder"}},
	{id: "articles.attachments.asset", collection: attachmentsCollection, keys: []string{"assetKey"}},
	{id: "articles.anthologies.id", collection: anthologiesCollection, keys: []string{"anthologyId"}, unique: true},
	{id: "articles.anthologies.owner", collection: anthologiesCollection, keys: []string{"ownerAccountId", "createdAt"}},
	{id: "articles.anthology-subs.unique", collection: anthologySubscriptionsCollection, keys: []string{"anthologyId", "accountId"}, unique: true},
	{id: "articles.removed.id", collection: removedArticlesCollection, keys: []string{"articleId"}, unique: true},
}

// Inspection builds the maintenance.inspect@1 contributor verifying all 9 collections and indexes of domains.articles.
func Inspection(st datastore.Store) port.Inspection {
	return port.Inspection{
		ID:      "articles",
		Version: 1,
		Inspect: func(ctx context.Context) ([]port.Finding, error) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if st == nil {
				return nil, errors.New("articles datastore unavailable")
			}
			statsByCol := make(map[string]datastore.CollectionStats, 9)
			out := make([]port.Finding, 0, len(articleIndexPlans)*3)
			for _, p := range articleIndexPlans {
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
