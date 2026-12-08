package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

const (
	collectionTags          = "video-tags"
	collectionSubscriptions = "tag-subscriptions"
	collectionWikiRevisions = "tag-wiki-revisions"
	tagSequenceKey          = "video-tag"
)

func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		SequencePrefixes: []string{tagSequenceKey},
		ID:               "video-tag",
		Order:            60,
		Suborder:         0,
		Collections: []datastore.CollectionSpec{
			{
				Name:       collectionTags,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "tagId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("tagId")},
						Unique: true,
					},
					{
						Name:   "names_primaryName_unique",
						Keys:   []datastore.IndexKey{datastore.MultikeyKey("names.primaryName")},
						Unique: true,
					},
					{
						Name: "mergedIntoTagId",
						Keys: []datastore.IndexKey{datastore.AscKey("mergedIntoTagId")},
					},
					{
						Name: "parentTagIds",
						Keys: []datastore.IndexKey{datastore.MultikeyKey("parentTagIds")},
					},
				},
			},
			{
				Name:       collectionSubscriptions,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name: "accountId_tagId_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.AscKey("tagId"),
						},
						Unique: true,
					},
					{
						Name: "tagId_createdAt",
						Keys: []datastore.IndexKey{
							datastore.AscKey("tagId"),
							datastore.AscKey("createdAt"),
						},
					},
					{
						Name: "accountId_createdAt",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.AscKey("createdAt"),
						},
					},
				},
			},
			{
				Name:       collectionWikiRevisions,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name: "tagId_revisionNumber_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("tagId"),
							datastore.AscKey("revisionNumber"),
						},
						Unique: true,
					},
				},
			},
		},
		Seed: func(ctx context.Context, st datastore.Store) error {
			_, err := st.EnsureSequenceAtLeast(ctx, tagSequenceKey, 0)
			return err
		},
	}
}
