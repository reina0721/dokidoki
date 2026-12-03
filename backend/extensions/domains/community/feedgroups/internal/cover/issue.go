package cover

import (
	"context"
)

type Signer interface {
	GroupCover(context.Context, string) (string, string, error)
}
type Issuer struct{ Images Signer }

type Grant struct {
	URL, FileName string
	Err           error
}

func (s Issuer) Cover(ctx context.Context, owner string) Grant {
	url, name, err := s.Images.GroupCover(ctx, owner)
	return Grant{URL: url, FileName: name, Err: err}
}
