package entropy_test

import (
	"crypto/rand"
	"errors"
	"io"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
)

type failedReader struct {
	err   error
	calls int
}

func (f *failedReader) Read([]byte) (int, error) {
	f.calls++
	return 0, f.err
}

func TestExplicitRandomnessFailureCannotFallBackToDifferentBytes(t *testing.T) {
	if entropy.Reader(nil) != rand.Reader {
		t.Fatal("missing binding must use crypto/rand.Reader")
	}
	marker := errors.New("source unavailable")
	source := &failedReader{err: marker}
	dst := []byte{1, 2, 3}
	n, err := io.ReadFull(entropy.Reader(source), dst)
	if n != 0 || err != marker || source.calls != 1 || dst[0] != 1 {
		t.Fatal("bound source failure was replaced")
	}
	var calls int
	gen := entropy.GenerateFunc(func(alphabet string, length int) (string, error) {
		calls++
		if alphabet != "010" || length != 6 {
			t.Fatal("caller alphabet or length rewritten")
		}
		return "", marker
	})
	if out, err := gen.Generate("010", 6); out != "" || err != marker || calls != 1 {
		t.Fatal("generator did not preserve original result")
	}
}
