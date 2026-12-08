package imageupload

import (
	"context"
	"net/http"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/imageupload/api"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/imageupload/internal/client"
)

type Settings = client.Settings

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	return client.Load(ctx, s)
}

func SchemaSpec() runtimecfg.SchemaSpec {
	return client.SchemaSpec()
}

type Inputs struct {
	Settings   Settings
	Client     *http.Client
	Gates      dependency.Factory
	RuntimeCfg runtimecfg.Reader
	Schemas    runtimecfg.SchemaSink
}

func Bind(in Inputs) (signer api.Signer, err error) {
	if in.Schemas != nil {
		if err := in.Schemas.AddSchema(client.SchemaSpec()); err != nil {
			return nil, err
		}
	}
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "image.sign"}, in.Settings.Budget)
	if err != nil {
		return nil, err
	}
	return client.NewWithGate(in.Settings, in.Client, gate).WithRuntimeCfg(in.RuntimeCfg), nil
}
