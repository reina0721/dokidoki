package cover

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/http"
)

type Signer interface {
	GroupCover(context.Context, string) (string, string, error)
}
type Issuer struct{ Images Signer }

func (s Issuer) Cover(ctx context.Context, owner string) *httpapi.FeedGroupReply {
	url, name, err := s.Images.GroupCover(ctx, owner)
	if err != nil || url == "" {
		return nil
	}
	reply := httpapi.GroupCover.Reply(" 成功", true)
	reply.Result = map[string]string{"fileName": name, "signedUrl": url}
	return &reply
}
