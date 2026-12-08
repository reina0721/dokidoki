package store

import "github.com/reina0721/dokidoki/backend/contracts/infra/datastore"

// Schema returns the engine-agnostic datastore.schemas@1 specification for domains.history.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:          "history",
		Order:       80,
		Suborder:    0,
		Collections: historyCollections(),
	}
}
