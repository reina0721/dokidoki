package videosearch

import (
	"context"
	"net/http"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch/api"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch/internal/transport"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

// AccessSettings binds independent credentials to the same video index.
type AccessSettings struct {
	read, write transport.Settings
	split       bool
	budget      dependency.Policy
}

func LoadAccess(ctx context.Context, section configport.Section) (AccessSettings, error) {
	budget, err := dependency.LoadPolicy(section, "VIDEO_INDEX_DEPENDENCY_POLICY", "DEPENDENCY_ELASTICVIDEO_POLICY")
	if err != nil {
		return AccessSettings{}, err
	}
	if err := ctx.Err(); err != nil {
		return AccessSettings{}, err
	}
	readUser, _ := section.Lookup("ELASTICSEARCH_READ_USERNAME")
	readPass, _ := section.Lookup("ELASTICSEARCH_READ_PASSWORD")
	writeUser, _ := section.Lookup("ELASTICSEARCH_WRITE_USERNAME")
	writePass, _ := section.Lookup("ELASTICSEARCH_WRITE_PASSWORD")
	if readUser == "" && readPass == "" && writeUser == "" && writePass == "" {
		shared, err := transport.Load(ctx, section)
		return AccessSettings{read: shared, budget: budget}, err
	}
	for _, field := range []struct{ key, value string }{
		{"ELASTICSEARCH_READ_USERNAME", readUser}, {"ELASTICSEARCH_READ_PASSWORD", readPass}, {"ELASTICSEARCH_WRITE_USERNAME", writeUser}, {"ELASTICSEARCH_WRITE_PASSWORD", writePass},
	} {
		if field.value == "" {
			return AccessSettings{}, &configport.FieldError{Field: field.key}
		}
	}
	hosts, _ := section.Lookup("ELASTICSEARCH_CLUSTER_HOST")
	name, _ := section.Lookup("ELASTICSEARCH_VIDEO_INDEX")
	if err := transport.ValidateIndex(name); err != nil {
		return AccessSettings{}, err
	}
	return AccessSettings{
		read:  transport.Settings{Hosts: hosts, Index: name, User: readUser, Password: readPass},
		write: transport.Settings{Hosts: hosts, Index: name, User: writeUser, Password: writePass}, split: true, budget: budget,
	}, nil
}

type Inputs struct {
	Units    spi.UnitSink
	Settings AccessSettings
	Client   *http.Client
	Gates    dependency.Factory
}

type SearchPorts struct {
	Candidates  api.CandidateReader
	Projections api.ProjectionWriter
}

func BindSearch(in Inputs) (ports SearchPorts, err error) {
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "video.index"}, in.Settings.budget)
	if err != nil {
		return SearchPorts{}, err
	}
	cfg := in.Settings
	r, err := bindIndex(cfg.read, in.Client, gate)
	if err != nil {
		return SearchPorts{}, err
	}
	w := r
	if cfg.split {
		s := cfg.write
		w = r.WithWriteTransport(transport.New(s.Hosts, s.User, s.Password, in.Client.Transport))
	}
	if in.Units != nil && r.Enabled() && cfg.read.Index == "" {
		if err := in.Units.Add(host.Unit{ID: "integrations.videosearch.index", Quiesce: r.StopDiscovery, Init: func(_ context.Context, scope host.ResourceScope, _ host.TaskScope) error {
			return scope.Defer("video index discovery", r.StopDiscovery)
		}}); err != nil {
			return SearchPorts{}, err
		}
	}
	return SearchPorts{Candidates: r.CandidateReader(), Projections: w.ProjectionWriter()}, nil
}
