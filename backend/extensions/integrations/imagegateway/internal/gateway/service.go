package gateway

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"net/http"
)

type Service struct {
	Endpoint, Token string
	Client          *http.Client
	Gate            dependency.Gate
}

func (p Service) IssueImage(ctx context.Context, ticket media.ImageTicket) (string, error) {
	var grant struct{ URL, Filename string }
	if err := transport.PostJSON(ctx, p.Client, p.Endpoint, "grant-image", p.Token, p.Gate, ticket, &grant, func() bool { return grant.Filename == ticket.AssetName && grant.URL != "" }); err != nil {
		return "", err
	}
	return grant.URL, nil
}
