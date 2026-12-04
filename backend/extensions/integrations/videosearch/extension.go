package videosearch

import (
	"context"
	"errors"
	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	search "github.com/reina0721/dokidoki/backend/contracts/infra/videosearch"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch/internal/index"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch/internal/transport"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"net/http"
)

type AccessSettings struct {
	access transport.Access
	budget dependency.Policy
}

func LoadAccess(ctx context.Context, s configport.Section) (AccessSettings, error) {
	if err := ctx.Err(); err != nil {
		return AccessSettings{}, err
	}
	budget, err := dependency.LoadPolicy(s, "VIDEO_INDEX_DEPENDENCY_POLICY", "DEPENDENCY_ELASTICVIDEO_POLICY")
	if err != nil {
		return AccessSettings{}, err
	}
	access, err := transport.Load(s)
	return AccessSettings{access: access, budget: budget}, err
}

type Inputs struct {
	Units    spi.UnitSink
	Settings AccessSettings
	Client   *http.Client
	Gates    dependency.Factory
	Sources  telemetry.Sources
}

type SearchPorts struct {
	Candidates  search.CandidateReader
	Projections search.ProjectionWriter
}

func BindSearch(in Inputs) (ports SearchPorts, err error) {
	telemetry.SelectSource(in.Sources, "integrations.video-search.index")
	if in.Client == nil {
		return ports, errors.New("video search HTTP client is not configured")
	}
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "video.index"}, in.Settings.budget)
	if err != nil {
		return ports, err
	}
	cfg := in.Settings.access
	cfgRead := cfg.Read
	r := index.NewGated(cfgRead.Index, transport.New(cfgRead.Hosts, cfgRead.User, cfgRead.Password, in.Client.Transport), gate)
	w := r
	if cfg.Split {
		c := cfg.Write
		w = r.WithWriteTransport(transport.New(c.Hosts, c.User, c.Password, in.Client.Transport))
	}
	if in.Units != nil && r.Enabled() && cfgRead.Index == "" {
		err = in.Units.Add(host.Unit{ID: "integrations.video-search.index", Quiesce: r.StopDiscovery, Init: func(_ context.Context, scope host.ResourceScope, _ host.TaskScope) error {
			return scope.Defer("video index discovery", r.StopDiscovery)
		}})
		if err != nil {
			return ports, err
		}
	}
	return SearchPorts{Candidates: index.Candidates{Source: r}, Projections: index.Publisher{Source: w}}, nil
}
