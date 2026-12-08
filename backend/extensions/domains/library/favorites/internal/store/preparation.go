package store

import "github.com/reina0721/dokidoki/backend/contracts/infra/datastore"

// Schema returns the engine-agnostic datastore.schemas@1 specification for domains.favorites.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		SequencePrefixes: []string{"favorites"},
		ID:               "favorites",
		Order:            100,
		Suborder:         0,
		Collections:      favoritesCollections(),
	}
}
