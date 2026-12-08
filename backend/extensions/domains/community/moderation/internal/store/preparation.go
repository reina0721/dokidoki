package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

// Schema returns the engine-agnostic datastore.schemas@1 specification for all 15 private moderation collections.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:          "moderation",
		Order:       59,
		Suborder:    1,
		Collections: collections(),
	}
}
