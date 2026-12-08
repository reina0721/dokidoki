package store

import "github.com/reina0721/dokidoki/backend/contracts/infra/datastore"

func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:          "factors",
		Order:       30,
		Suborder:    0,
		Collections: collections(),
	}
}
