package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

// Schema returns the datastore.schemas@1 specification for domains.openplatform.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:          "openplatform",
		Order:       62,
		Suborder:    0,
		Collections: collections(),
	}
}
