package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

// Schema returns the engine-agnostic datastore.schemas@1 specification for domains.playgrounds.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		SequencePrefixes: []string{"playgrounds_ach:"},
		ID:               "playgrounds",
		Order:            59,
		Suborder:         4,
		Collections:      collections(),
	}
}
