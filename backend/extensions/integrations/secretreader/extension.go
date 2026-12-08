package secretreader

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/secretreader/internal/deployment"
	"net/http"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/infra/secrets"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/secretreader/internal/client"
)

type Config = deployment.Config

func Load(ctx context.Context, s configport.Section) (Config, error) { return deployment.Load(ctx, s) }

func SchemaSpec() runtimecfg.SchemaSpec { return client.SchemaSpec() }

type Reader = secrets.Reader

type Inputs struct {
	Settings   Config
	Client     *http.Client
	Gates      dependency.Factory
	RuntimeCfg runtimecfg.Reader
	Schemas    runtimecfg.SchemaSink
}

func Bind(in Inputs) (secrets Reader, err error) {
	if in.Schemas != nil {
		if err := in.Schemas.AddSchema(client.SchemaSpec()); err != nil {
			return nil, err
		}
	}
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "secret.read"}, in.Settings.Budget)
	if err != nil {
		return nil, err
	}
	return client.NewReaderWithRuntimeCfg(in.Settings.Region, in.Settings.KeyID, in.Settings.KeySecret, in.Settings.Resources, in.Client, gate, in.RuntimeCfg), nil
}
