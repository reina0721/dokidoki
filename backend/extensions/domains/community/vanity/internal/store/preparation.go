package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

// Schema returns the engine-agnostic datastore.schemas@1 specification for domains.vanity.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:          "vanity",
		Order:       59,
		Suborder:    3,
		Collections: collections(),
	}
}
