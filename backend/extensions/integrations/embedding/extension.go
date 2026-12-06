// Package embedding provides deterministic local and remote semantic text embeddings.
package embedding

import (
	"context"
	"net/http"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/search"
	providerimpl "github.com/reina0721/dokidoki/backend/extensions/integrations/embedding/internal/provider"
)

type Settings = providerimpl.Settings

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	return providerimpl.Load(ctx, s)
}

type Inputs struct {
	Settings Settings
	Client   *http.Client
	Gates    dependency.Factory
}

func Bind(in Inputs) (embedder search.Embedder, err error) {
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "search.embedding"}, dependency.Policy{})
	if err != nil {
		return nil, err
	}
	return providerimpl.New(in.Settings, in.Client).WithGate(gate), nil
}
