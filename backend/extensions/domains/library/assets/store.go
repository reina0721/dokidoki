package assets

import (
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/quota"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
	storage "github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/internal/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/internal/store"
)

type StoreInputs struct {
	Store        datastore.Store
	Objects      objectstore.Store
	RuntimeCfg   runtimecfg.Reader
	Accounts     api.AccountDirectory
	Entitlements entitlement.Evaluator
}

type StoreOutputs struct {
	Journal    api.Journal
	References api.References
	Metadata   api.MetadataStore
}

func BindStore(in StoreInputs) (out StoreOutputs, err error) {
	repository := store.New(in.Store).WithDirectUploadVerifier(
		in.Objects,
		quota.BindUploadPolicy(in.RuntimeCfg),
		api.TierResolver{Accounts: in.Accounts, Entitlements: in.Entitlements},
	)
	return StoreOutputs{repository, repository, repository}, nil
}

type SetupInputs struct{ Schemas datastore.SchemaSink }

func RegisterSetups(in SetupInputs) error {
	if in.Schemas == nil {
		return errors.New("domains.assets.setup requires datastore schema sink")
	}
	return in.Schemas.AddSchema(store.Schema())
}

type InspectionInputs struct {
	Store datastore.Store
	Out   port.InspectionSink
}

func RegisterIndexInspections(in InspectionInputs) error {
	return in.Out.AddInspection(storage.Inspection(in.Store))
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
	Store   datastore.Store
	Reports port.RetentionSink
}

func RegisterReport(in ReportInputs) error {
	var sources []media.Source
	if in.Sources != nil {
		sources = in.Sources.sources
	}
	return in.Reports.AddReport(store.New(in.Store).Inventory(sources))
}
