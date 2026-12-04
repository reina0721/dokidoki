// Package videosearchhttp binds the edition's asynchronous HTTP search gateway.
package videosearchhttp

import (
	"context"
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	search "github.com/reina0721/dokidoki/backend/contracts/infra/videosearch"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearchhttp/internal/gateway"
)

type Settings struct {
	access gateway.Settings
	budget dependency.Policy
}

func Load(ctx context.Context, s config.Section) (Settings, error) {
	if err := ctx.Err(); err != nil {
		return Settings{}, err
	}
	a, err := gateway.Load(s)
	if err != nil {
		return Settings{}, err
	}
	p, err := dependency.LoadPolicy(s, "VIDEO_INDEX_DEPENDENCY_POLICY", "")
	return Settings{a, p}, err
}

type Inputs struct {
	Settings Settings
	Client   *http.Client
	Gates    dependency.Factory
}
type SearchPorts struct {
	Candidates  search.CandidateReader
	Projections search.ProjectionWriter
}

func BindSearch(in Inputs) (ports SearchPorts, err error) {
	g, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "video.index"}, in.Settings.budget)
	if err != nil {
		return ports, err
	}
	read, write, err := gateway.New(in.Settings.access, in.Client, g)
	return SearchPorts{read, write}, err
}
