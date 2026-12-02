package store

import (
	"crypto/sha256"
	"encoding/json"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// Stable insert IDs prevent concurrent upserts from creating duplicate documents
// on collections without a matching unique index. Existing IDs are never replaced.
func stableDocumentID(parts ...string) bson.ObjectID {
	key, _ := json.Marshal(parts)
	sum := sha256.Sum256(key)
	return bson.ObjectID(sum[:12])
}
