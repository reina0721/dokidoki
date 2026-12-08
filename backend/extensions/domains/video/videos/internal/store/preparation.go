package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

// Preparation aliases Schema for callers that reference the persistence spec.
func Preparation() datastore.SchemaSpec {
	return Schema()
}
