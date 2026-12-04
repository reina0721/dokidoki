package cfimages

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"io"
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/cfimages/api"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/cfimages/internal/client"
)

type Settings = client.Settings

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	cfg, err := client.Load(ctx, s)
	if err == nil {
		cfg.Budget, err = dependency.LoadPolicy(s, "IMAGE_SIGNING_DEPENDENCY_POLICY", "DEPENDENCY_CFIMAGES_POLICY")
	}
	return cfg, err
}

type Inputs struct {
	Settings Settings
	Client   *http.Client
	Gates    dependency.Factory
	Clock    clock.Source
	Random   io.Reader
}

type Outputs struct {
	Planned    api.Planned
	Avatar     api.Avatar
	VideoCover api.VideoCover
	GroupCover api.GroupCover
}

// Register preserves the embedding API that uses the system clock and entropy.
func Register(settings Settings, transport *http.Client) (api.Avatar, api.VideoCover, api.GroupCover, error) {
	return Bind(settings, transport, nil)
}

func Bind(settings Settings, transport *http.Client, channels dependency.Channels) (api.Avatar, api.VideoCover, api.GroupCover, error) {
	var gate dependency.Gate
	if channels != nil {
		gate = channels.Channel("cfimages")
	}
	signer := client.NewWithSources(settings, transport, gate, nil, nil)
	return signer, signer, signer, nil
}

func BindSources(in Inputs) (result Outputs, err error) {
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "image.sign", LegacyMetric: "cfimages"}, in.Settings.Budget)
	if err != nil {
		return Outputs{}, err
	}
	signer := client.NewWithSources(in.Settings, in.Client, gate, in.Clock, in.Random)
	return Outputs{Planned: signer, Avatar: signer, VideoCover: signer, GroupCover: signer}, nil
}

type SigningInputs struct {
	Settings Settings
	Client   *http.Client
	Gates    dependency.Factory
}

// BindPlanned signs the asset owner's already committed ticket.
func BindPlanned(in SigningInputs) (planned media.ImageIssuer, err error) {
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "image.sign", LegacyMetric: "cfimages"}, in.Settings.Budget)
	if err != nil {
		return nil, err
	}
	return client.NewWithGate(in.Settings, in.Client, gate), nil
}
