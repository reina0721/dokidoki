package cover

import (
	"context"
	"errors"
	"testing"
)

type signer struct {
	url string
	err error
}

func (s signer) GroupCover(context.Context, string) (string, string, error) {
	return s.url, "cover", s.err
}
func TestEmptyURLAndSigningFailureProduceNoReply(t *testing.T) {
	for _, s := range []signer{{}, {"ignored", errors.New("signing failed")}} {
		if r := (Issuer{s}).Cover(t.Context(), "owner"); r.Err != s.err || r.URL != s.url {
			t.Fatal(r)
		}
	}
	r := (Issuer{signer{url: "signed"}}).Cover(t.Context(), "owner")
	if r.Err != nil || r.URL != "signed" || r.FileName != "cover" {
		t.Fatal(r)
	}
}
