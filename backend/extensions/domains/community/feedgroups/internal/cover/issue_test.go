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
		if r := (Issuer{s}).Cover(t.Context(), "owner"); r != nil {
			t.Fatal(r)
		}
	}
	r := (Issuer{signer{url: "signed"}}).Cover(t.Context(), "owner")
	if !r.Success || r.Result.(map[string]string)["fileName"] != "cover" {
		t.Fatal(r)
	}
}
