package store

import "github.com/reina0721/dokidoki/backend/contracts/infra/datastore"

func bookmarkIndexes() []datastore.IndexSpec {
	return []datastore.IndexSpec{
		{
			Name:   "bookmarks_id_unique",
			Keys:   []datastore.IndexKey{datastore.AscKey("bookmarkId")},
			Unique: true,
		},
		{
			Name: "bookmarks_account_created_desc",
			Keys: []datastore.IndexKey{
				datastore.AscKey("accountId"),
				datastore.DescKey("createdAt"),
			},
		},
		{
			Name: "bookmarks_account_target",
			Keys: []datastore.IndexKey{
				datastore.AscKey("accountId"),
				datastore.AscKey("targetType"),
				datastore.AscKey("targetId"),
			},
		},
		{
			Name: "bookmarks_account_tags",
			Keys: []datastore.IndexKey{
				datastore.AscKey("accountId"),
				datastore.AscKey("tags"),
			},
		},
	}
}
