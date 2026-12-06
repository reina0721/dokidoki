// Package searchindex provides a vendor-neutral federated search index adapter.
package searchindex

import (
	"context"
	"net/http"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/search"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/searchindex/internal/engine"
)

type Settings = engine.Settings

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	return engine.Load(ctx, s)
}

type Inputs struct {
	Settings Settings
	Client   *http.Client
	Gates    dependency.Factory
}

func Bind(in Inputs) (client search.IndexClient, err error) {
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "search.index"}, dependency.Policy{})
	if err != nil {
		return nil, err
	}
	return engine.New(in.Settings, in.Client, gate), nil
}
