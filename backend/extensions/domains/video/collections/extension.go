package collections

import (
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/collections/api"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/video/collections/internal/http"
	persistence "github.com/reina0721/dokidoki/backend/extensions/domains/video/collections/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type SetupInputs struct {
	Setups docconn.Preparations
}

func RegisterSetup(in SetupInputs) error {
	return in.Setups.AddSetup(persistence.Preparation())
}

type StoreInputs struct {
	Connection   docconn.Connection
	Transactions transaction.Transactor
	References   persistence.AssetReferences
	Clock        clock.Source
}

func BindStore(in StoreInputs) (result api.Store, err error) {
	return &persistence.CollectionStore{
		DB:         in.Connection,
		Tx:         in.Transactions,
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
	Database docconn.Connection
	Out      media.SourceSink
}

func RegisterAssetUses(in AssetUseInputs) error {
	return in.Out.AddSource(media.Source{
		ID:     "collections",
		Reader: persistence.AssetReader{Database: in.Database},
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
