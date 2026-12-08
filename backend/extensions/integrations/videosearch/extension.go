package videosearch

import (
	"context"
	"errors"
	"net/http"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch/api"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch/internal/deployment"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch/internal/index"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch/internal/transport"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type AccessSettings = deployment.AccessSettings

func LoadAccess(ctx context.Context, section configport.Section) (AccessSettings, error) {
	return deployment.LoadAccess(ctx, section)
}

type Inputs struct {
	Units    spi.UnitSink
	Settings AccessSettings
	Client   *http.Client
	Gates    dependency.Factory
	Topology storage.Router
}

type SearchPorts struct {
	Candidates  api.CandidateReader
	Projections api.ProjectionWriter
}

func BindSearch(in Inputs) (ports SearchPorts, err error) {
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "video.index"}, in.Settings.Budget)
	if err != nil {
		return SearchPorts{}, err
	}
	if in.Topology != nil {
		dyn, err := index.NewDynamic(in.Settings, in.Client, gate, in.Topology)
		if err != nil {
			return SearchPorts{}, err
		}
		if in.Units != nil {
			if err := in.Units.Add(host.Unit{
				ID:      "integrations.videosearch.index",
				Quiesce: dyn.Quiesce,
				Init: func(ctx context.Context, scope host.ResourceScope, _ host.TaskScope) error {
					if err := dyn.Open(ctx); err != nil {
						return err
					}
					if err := scope.Defer("video index discovery", dyn.Close); err != nil {
						return errors.Join(err, dyn.Close(ctx))
					}
					return nil
				},
			}); err != nil {
				return SearchPorts{}, err
			}
		}
		return SearchPorts{Candidates: dyn.CandidateReader(), Projections: dyn.ProjectionWriter()}, nil
	}

	cfg := in.Settings
	if !index.HasExplicitStaticConfig(cfg) {
		emb := index.NewEmbeddedVideoIndex()
		return SearchPorts{Candidates: emb.CandidateReader(), Projections: emb.ProjectionWriter()}, nil
	}

	r, err := index.Bind(cfg.Read, in.Client, gate)
	if err != nil {
		return SearchPorts{}, err
	}
	w := r
	if cfg.Split {
		s := cfg.Write
		w = r.WithWriteTransport(transport.New(s.Hosts, s.User, s.Password, in.Client.Transport))
	}
	if in.Units != nil && r.Enabled() && cfg.Read.Index == "" {
		if err := in.Units.Add(host.Unit{ID: "integrations.videosearch.index", Quiesce: r.StopDiscovery, Init: func(_ context.Context, scope host.ResourceScope, _ host.TaskScope) error {
			return scope.Defer("video index discovery", r.StopDiscovery)
		}}); err != nil {
			return SearchPorts{}, err
		}
	}
	return SearchPorts{Candidates: r.CandidateReader(), Projections: w.ProjectionWriter()}, nil
}
