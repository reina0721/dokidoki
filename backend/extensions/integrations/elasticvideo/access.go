package elasticvideo

import (
	"context"
	"net/http"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/elasticvideo/api"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/elasticvideo/internal/transport"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

// AccessSettings binds independent credentials to the same video index.
type AccessSettings struct {
	read, write Settings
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
		shared, err := Load(ctx, section)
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
		read:  Settings{Hosts: hosts, Index: name, User: readUser, Password: readPass},
		write: Settings{Hosts: hosts, Index: name, User: writeUser, Password: writePass}, split: true, budget: budget,
	}, nil
}

type readView struct{ api.Reader }
type writeView struct{ api.Writer }

func BindAccess(cfg AccessSettings, client *http.Client, channels dependency.Channels) (api.Reader, api.Writer, error) {
	return bindAccess(nil, cfg, client, legacyGate(channels))
}

type Inputs struct {
	Units    spi.UnitSink
	Settings AccessSettings
	Client   *http.Client
	Gates    dependency.Factory
}

type Outputs struct {
	Reader api.Reader
	Writer api.Writer
}

func BindManaged(in Inputs) (result Outputs, err error) {
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "video.index", LegacyMetric: "elasticvideo"}, in.Settings.budget)
	if err != nil {
		return Outputs{}, err
	}
	r, w, err := bindAccess(in.Units, in.Settings, in.Client, gate)
	return Outputs{Reader: r, Writer: w}, err
}

func bindAccess(out spi.UnitSink, cfg AccessSettings, client *http.Client, gate dependency.Gate) (api.Reader, api.Writer, error) {
	r, err := bindIndex(cfg.read, client, gate)
	if err != nil {
		return nil, nil, err
	}
	w := r
	if cfg.split {
		s := cfg.write
		w = r.WithWriteTransport(transport.New(s.Hosts, s.User, s.Password, client.Transport))
	}
	if out != nil && r.Enabled() && cfg.read.Index == "" {
		if err := out.Add(host.Unit{ID: "integrations.elasticvideo.index", Quiesce: r.StopDiscovery, Init: func(_ context.Context, scope host.ResourceScope, _ host.TaskScope) error {
			return scope.Defer("video index discovery", r.StopDiscovery)
		}}); err != nil {
			return nil, nil, err
		}
	}
	return readView{r}, writeView{w}, nil
}

type SearchPorts struct {
	Candidates  api.CandidateReader
	Projections api.ProjectionWriter
}

// BindSearch shares the same credential separation and discovery lifetime as BindManaged.
func BindSearch(in Inputs) (ports SearchPorts, err error) {
	bound, err := BindManaged(in)
	if err != nil {
		return SearchPorts{}, err
	}
	return SearchPorts{Candidates: candidateView{reader: bound.Reader}, Projections: projectionView{writer: bound.Writer}}, nil
}

type candidateView struct{ reader api.Reader }

func (v candidateView) Enabled() bool { return v.reader.Enabled() }
func (v candidateView) Candidates(ctx context.Context, in api.Query) (api.Candidates, error) {
	ids, err := v.reader.Search(ctx, in.Keyword)
	return api.Candidates{IDs: ids}, err
}

type projectionView struct{ writer api.Writer }

func (v projectionView) Enabled() bool                              { return v.writer.Enabled() }
func (v projectionView) Delete(ctx context.Context, id int64) error { return v.writer.Delete(ctx, id) }
func (v projectionView) Publish(ctx context.Context, p api.Projection) error {
	doc := map[string]any{"kvid": p.VideoID}
	if p.Title != nil {
		doc["title"] = p.Title
	}
	if p.Description != nil {
		doc["description"] = p.Description
	}
	if p.Category != nil {
		doc["videoCategory"] = p.Category
	}
	if p.Tags != nil {
		doc["videoTagList"] = p.Tags
	}
	return v.writer.Put(ctx, p.VideoID, doc)
}
