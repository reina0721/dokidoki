package assets

import (
	"errors"

	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
	storage "github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/internal/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type StoreOutputs struct {
	Journal    api.Journal
	References api.References
	Metadata   api.MetadataStore
}

func BindStore(db docconn.Connection) (out StoreOutputs, err error) {
	repository := store.New(db)
	return StoreOutputs{repository, repository, repository}, nil
}

type SetupInputs struct{ Setups docconn.Preparations }

func RegisterSetups(in SetupInputs) error {
	return in.Setups.AddSetup(store.Preparation())
}

type InspectionInputs struct {
	Connection docconn.Connection
	Out        port.InspectionSink
}

func RegisterIndexInspections(in InspectionInputs) error {
	return in.Out.AddInspection(storage.Inspection(in.Connection))
}

// SourceRegistry collects asset-use readers contributed via the multi-provider assets.uses@1 slot.
type SourceRegistry struct {
	seen    map[string]bool
	sources []media.Source
}

func NewSources() *SourceRegistry {
	return &SourceRegistry{seen: map[string]bool{}}
}

func (*SourceRegistry) Identity(src media.Source) string { return src.ID }

func (r *SourceRegistry) AddSource(src media.Source) error {
	if src.ID == "" || src.Reader == nil {
		return errors.New("invalid asset use source")
	}
	if r.seen[src.ID] {
		return errors.New("duplicate asset use source: " + src.ID)
	}
	r.seen[src.ID] = true
	r.sources = append(r.sources, src)
	return nil
}

type ReportInputs struct {
	Sources *SourceRegistry
	Pool    docconn.Connection
	Reports port.RetentionSink
}

func RegisterReport(in ReportInputs) error {
	var sources []media.Source
	if in.Sources != nil {
		sources = in.Sources.sources
	}
	return in.Reports.AddReport(store.New(in.Pool).Inventory(sources))
}
