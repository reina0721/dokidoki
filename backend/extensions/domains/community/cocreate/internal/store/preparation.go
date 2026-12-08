package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

// Schema returns the datastore.schemas@1 specification for domains.cocreate.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:          "cocreate",
		Order:       59,
		Suborder:    5,
		Collections: collectionSpecs(),
	}
}
