// Package naturalkey preserves the ordered-string encoding used by historical
// deterministic insert keys. Mongo owners convert the digest to a BSON ObjectID.
package naturalkey

import (
	"crypto/sha256"
	"encoding/json"
)

func Digest12(parts ...string) [12]byte {
	encoded, _ := json.Marshal(parts)
	sum := sha256.Sum256(encoded)
	return [12]byte(sum[:12])
}

// Provider lets a storage owner return the historical 12-byte key in its
// native type without adding a driver dependency to the embedding contract.
type Provider[T ~[12]byte] interface{ StableDocumentID(...string) T }

// Resolve preserves the historical key for zero-value and legacy embeddings.
func Resolve[T ~[12]byte](selected Provider[T], parts ...string) T {
	if selected != nil {
		return selected.StableDocumentID(parts...)
	}
	return T(Digest12(parts...))
}
