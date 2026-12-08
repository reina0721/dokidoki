package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

// Schema returns the engine-agnostic datastore.schemas@1 specification for all 16 studio private collections.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:          "studio",
		Order:       58,
		Suborder:    0,
		Collections: collections(),
	}
}
