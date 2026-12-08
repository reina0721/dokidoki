package store

import "github.com/reina0721/dokidoki/backend/contracts/infra/datastore"

// Schema returns the engine-agnostic datastore.schemas@1 specification for domains.bookmarks.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "bookmarks",
		Order:    115,
		Suborder: 0,
		Collections: []datastore.CollectionSpec{
			{
				Name:       collectionBookmarks,
				PrimaryKey: "_id",
				Indexes:    bookmarkIndexes(),
			},
		},
	}
}
