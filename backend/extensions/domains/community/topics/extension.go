// Package topics binds the #Topic# entity auto-creation and management, host
// governance, event progress timeline curation, hot aggregated work feed, and
// trending topics domain extension leaf.
package topics

import (
	"io"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/contentfilter"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/topics/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/topics/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/topics/internal/contributions"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/topics/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/topics/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type Guard = httpapi.Guard
type AccountDirectory = httpapi.AccountDirectory
type ProfileCards = httpapi.ProfileCards
type PurposeUpload = httpapi.PurposeUploadSigner
type WorkLookup = httpapi.WorkLookup
type ContentPolicy = httpapi.ContentPolicy
type AssetReferences = store.AssetReferences

type SetupInputs struct {
	Setups docconn.Preparations
}

func RegisterSetup(in SetupInputs) error {
	return in.Setups.AddSetup(store.Preparation())
}

type StoreInputs struct {
	Database     docconn.Connection
	Transactions transaction.Transactor
	Clock        clock.Source
	Random       io.Reader
	RuntimeCfg   runtimecfg.Reader
	References   AssetReferences
}

type StoreOutputs struct {
	Store  api.Store
	Ensure api.Ensurer
}

func BindStore(in StoreInputs) (out StoreOutputs, err error) {
	st := &store.TopicStore{
		DB:         in.Database,
		Tx:         in.Transactions,
		Clock:      in.Clock,
		Random:     in.Random,
		RuntimeCfg: in.RuntimeCfg,
		References: in.References,
	}
	return StoreOutputs{
		Store:  st,
		Ensure: st,
	}, nil
}

type SchemaInputs struct {
	Schemas runtimecfg.SchemaSink
}

func RegisterSchema(in SchemaInputs) error {
	return in.Schemas.AddSchema(config.SchemaSpec())
}

type RouteInputs struct {
	Routes        transport.Routes
	Store         api.Store
	Guard         Guard
	Responder     transport.Responder
	RuntimeCfg    runtimecfg.Reader
	HotCache      hotcache.Factory
	ContentFilter contentfilter.Checker
	ContentPolicy ContentPolicy
	Works         WorkLookup
	Accounts      AccountDirectory
	Profiles      ProfileCards
	PurposeUpload PurposeUpload
	Audit         audit.Recorder
	Admission     admission.Policy
	Clock         clock.Source
}

func RegisterHTTP(in RouteInputs) error {
	return httpapi.Handlers{
		Store:         in.Store,
		Guard:         in.Guard,
		Responder:     in.Responder,
		RuntimeCfg:    in.RuntimeCfg,
		HotCache:      in.HotCache,
		ContentFilter: in.ContentFilter,
		ContentPolicy: in.ContentPolicy,
		Works:         in.Works,
		Accounts:      in.Accounts,
		Profiles:      in.Profiles,
		PurposeUpload: in.PurposeUpload,
		Audit:         in.Audit,
		Admission:     in.Admission,
		Clock:         in.Clock,
	}.Register(in.Routes)
}

type EmbedMetadataInputs struct {
	Store    api.Store
	Metadata content.EmbedMetadataSink
}

func RegisterEmbedMetadata(in EmbedMetadataInputs) error {
	return in.Metadata.AddEmbedMetadataProvider(contributions.NewTopicEmbedMetadataProvider(in.Store))
}

type SearchSourceInputs struct {
	Store   api.Store
	Sources content.SearchSink
}

func RegisterSearchSource(in SearchSourceInputs) error {
	return in.Sources.AddSearchSource(contributions.NewSearchSource(in.Store))
}

type AssetInputs struct {
	Database docconn.Connection
	Out      media.SourceSink
}

func RegisterAssets(in AssetInputs) error {
	return in.Out.AddSource(media.Source{
		ID:     "topics",
		Reader: store.AssetReader{Database: in.Database},
	})
}
