// Package videogateway reserves resumable destinations and checks immutable
// completion receipts with a separately deployed HTTP media service.
package videogateway

import (
	"context"

	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/videogateway/internal/gateway"
)

type Settings struct {
	Endpoint, Token string
	Budget          dependency.Policy
}

func Load(ctx context.Context, s config.Section) (Settings, error) {
	endpoint, _ := s.Lookup("VIDEO_GATEWAY_ENDPOINT")
	token, _ := s.Lookup("VIDEO_GATEWAY_BEARER_TOKEN")
	budget, err := dependency.LoadPolicy(s, "VIDEO_UPLOAD_DEPENDENCY_POLICY", "")
	if err != nil {
		return Settings{}, err
	}
	return Settings{endpoint, token, budget}, ctx.Err()
}

type Inputs struct {
	Settings Settings
	Client   *http.Client
	Gates    dependency.Factory
}
type Outputs struct {
	Reservations media.ResumableUpload
	Completion   media.CompletionVerifier
}

func Bind(in Inputs) (out Outputs, err error) {
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "video.upload"}, in.Settings.Budget)
	if err != nil {
		return out, err
	}
	source := gateway.Service{Endpoint: in.Settings.Endpoint, Token: in.Settings.Token, Client: in.Client, Gate: gate}
	return Outputs{source, source}, nil
}
