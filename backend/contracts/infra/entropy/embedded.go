package entropy

import (
	"encoding/binary"
	"encoding/hex"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"io"
	"sync/atomic"
)

type EmbeddedIDs interface{ NextEmbeddedID() string }

// EmbeddedSequence preserves the 12-byte identifiers already exposed by wire DTOs.
// One process prefix and one wrapping counter are shared by parts and nested tags.
type EmbeddedSequence struct {
	source clock.Source
	prefix [5]byte
	next   atomic.Uint32
}

func NewEmbeddedSequence(source clock.Source, random io.Reader) (*EmbeddedSequence, error) {
	var seed [8]byte
	if _, err := io.ReadFull(Reader(random), seed[:]); err != nil {
		return nil, err
	}
	s := &EmbeddedSequence{source: source}
	copy(s.prefix[:], seed[:5])
	s.next.Store(binary.BigEndian.Uint32(seed[4:]) & 0xffffff)
	return s, nil
}
func (s *EmbeddedSequence) NextEmbeddedID() string {
	var id [12]byte
	binary.BigEndian.PutUint32(id[:4], uint32(clock.Now(s.source).Unix()))
	copy(id[4:9], s.prefix[:])
	n := s.next.Add(1)
	id[9], id[10], id[11] = byte(n>>16), byte(n>>8), byte(n)
	return hex.EncodeToString(id[:])
}
