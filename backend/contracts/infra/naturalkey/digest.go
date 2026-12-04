// Package naturalkey preserves the ordered-string encoding used by historical
// deterministic insert keys. The wire-compatible fingerprint is 12 bytes long.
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
