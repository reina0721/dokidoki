// Package entropy declares the narrow generation port. The caller owns the
// alphabet, length, uniqueness constraints and presentation of failure.
// A release may share one Generator or io.Reader across concurrent requests
// and multiple consumers. Its provider must support concurrent calls.
package entropy

import (
	"crypto/rand"
	"io"
)

type Generator interface {
	Generate(string, int) (string, error)
}
type GenerateFunc func(string, int) (string, error)

func (f GenerateFunc) Generate(alphabet string, size int) (string, error) {
	return f(alphabet, size)
}

// Reader supplies cryptographic random bytes when a caller embeds a leaf
// without explicit bindings.
func Reader(source io.Reader) io.Reader {
	if source != nil {
		return source
	}
	return rand.Reader
}
