package store

import "github.com/reina0721/dokidoki/backend/contracts/infra/datastore"

func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:          "accounts",
		Order:       20,
		Suborder:    0,
		Collections: collections(),
	}
}
