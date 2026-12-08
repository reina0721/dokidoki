package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "block",
		Order:    40,
		Suborder: 0,
		Collections: []datastore.CollectionSpec{
			{
				Name:       "blocklists",
				PrimaryKey: "_id",
				Indexes:    blockIndexes(),
			},
		},
	}
}
