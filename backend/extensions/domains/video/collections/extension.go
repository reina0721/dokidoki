package collections

import (
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/collections/api"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/video/collections/internal/http"
	persistence "github.com/reina0721/dokidoki/backend/extensions/domains/video/collections/internal/store"
)

type SetupInputs struct {
	Schemas datastore.SchemaSink
}

func RegisterSetup(in SetupInputs) error {
	if in.Schemas == nil {
		return errors.New("domains.collections.setup requires datastore schema sink")
	}
	return in.Schemas.AddSchema(persistence.Schema())
}

type StoreInputs struct {
	Store      datastore.Store
	References persistence.AssetReferences
	Clock      clock.Source
}

func BindStore(in StoreInputs) (result api.Store, err error) {
	if in.Store == nil {
		return nil, errors.New("domains.collections.store requires datastore.store")
	}
	return &persistence.CollectionStore{
		Store:      in.Store,
		References: in.References,
		Clock:      in.Clock,
	}, nil
}

type RouteInputs struct {
	Routes        transport.Routes
	Store         api.Store
	VideoAccess   httpapi.VideoAccessReader
	VideoCards    httpapi.VideoCards
	Profiles      httpapi.ProfileCards
	PurposeUpload httpapi.PurposeUploadSigner
	Guard         httpapi.Guard
	Responder     transport.Responder
	Admission     admission.Policy
	Clock         clock.Source
}

func RegisterHTTP(in RouteInputs) error {
	return httpapi.Handlers{
		Store:         in.Store,
		VideoAccess:   in.VideoAccess,
		VideoCards:    in.VideoCards,
		Profiles:      in.Profiles,
		PurposeUpload: in.PurposeUpload,
		Guard:         in.Guard,
		Responder:     in.Responder,
		Admission:     in.Admission,
		Clock:         in.Clock,
	}.Register(in.Routes)
}

type AssetUseInputs struct {
	Store datastore.Store
	Out   media.SourceSink
}

func RegisterAssetUses(in AssetUseInputs) error {
	return in.Out.AddSource(media.Source{
		ID:     "collections",
		Reader: persistence.AssetReader{Store: in.Store},
	})
}

type EmbedInputs struct {
	Store  api.Store
	Embeds content.EmbedSink
}

func RegisterEmbeds(in EmbedInputs) error {
	if in.Store == nil || in.Embeds == nil {
		return errors.New("collections embed registration requires store and sink")
	}
	return in.Embeds.AddEmbedResolver(content.EmbedResolver{
		Kind:         "collection",
		BatchResolve: in.Store.BatchResolveEmbeds,
	})
}

type ExportInputs struct {
	Store api.Store
	Out   content.ExportSink
}

func RegisterExport(in ExportInputs) error {
	if in.Store == nil || in.Out == nil {
		return errors.New("collections export registration requires store and sink")
	}
	return in.Out.AddExportSource(content.ExportSource{
		ID:       "collections",
		Filename: "collections-export.json",
		Export:   in.Store.ExportAccountData,
	})
}
