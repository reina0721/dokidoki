// Package imagefixture grants three kinds of upload URL over an independent test protocol.
package imagefixture

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"net/http"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
)

type Inputs struct {
	Endpoint string
	Client   *http.Client
}

func Load(ctx context.Context, s config.Section) (string, error) {
	endpoint, _ := s.Lookup("IMAGE_FIXTURE_ENDPOINT")
	return endpoint, ctx.Err()
}
func Bind(in Inputs) (planned media.ImageIssuer, err error) {
	return in, nil
}

func (s Inputs) sign(ctx context.Context, kind, subject, name string) (string, string, error) {
	body, err := json.Marshal(struct{ Kind, Subject, Name string }{kind, subject, name})
	if err != nil {
		return "", "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.Endpoint+"/grant-image", bytes.NewReader(body))
	if err != nil {
		return "", "", err
	}
	resp, err := s.Client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", "", errors.New("image signing unavailable")
	}
	var grant struct{ URL, Filename string }
	err = json.NewDecoder(resp.Body).Decode(&grant)
	return grant.URL, grant.Filename, err
}

func (p Inputs) IssueImage(ctx context.Context, ticket media.ImageTicket) (string, error) {
	for _, item := range []struct{ prefix, kind string }{{"avatar-", "avatar"}, {"video-cover-", "video"}, {"feed-group-cover-", "group"}} {
		if raw, ok := strings.CutPrefix(ticket.AssetName, item.prefix); ok {
			before, _, _ := strings.Cut(raw, "-")
			url, received, err := p.sign(ctx, item.kind, before, ticket.AssetName)
			if err == nil && received != ticket.AssetName {
				return "", errors.New("unexpected provider name")
			}
			return url, err
		}
	}
	return "", errors.New("unknown test subject")
}
