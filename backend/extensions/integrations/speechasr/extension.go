// Package speechasr provides vendor-neutral automatic speech recognition subtitle transcription.
package speechasr

import (
	"context"
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/asr"
	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/speechasr/internal/client"
)

type Settings = client.Settings

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	return client.Load(ctx, s)
}

type Inputs struct {
	Settings Settings
	Client   *http.Client
	Gates    dependency.Factory
}

func Bind(in Inputs) (transcriber asr.Transcriber, err error) {
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "media.asr"}, in.Settings.Budget)
	if err != nil {
		return nil, err
	}
	return client.New(in.Settings, in.Client, gate), nil
}
