// Package wiki binds the crowdsourced community wiki domain extension leaf,
// including entry creation, collaborator edit proposals with semantic diff and
// optimistic concurrency merge, append-only revision history and rollback,
// moderator locking, and hotcache-backed batch glossary card resolution.
package wiki

import (
	"io"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/contentfilter"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/wiki/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/wiki/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/wiki/internal/contributions"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/wiki/internal/http"
	wikimaint "github.com/reina0721/dokidoki/backend/extensions/domains/community/wiki/internal/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/wiki/internal/richtext"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/wiki/internal/store"
)

type Guard = httpapi.Guard
type TagResolver = httpapi.TagResolver
type PermissionChecker = httpapi.PermissionChecker
type ProfileCards = httpapi.ProfileCards
type PurposeUpload = httpapi.PurposeUploadSigner
type AssetReferences = store.AssetReferences

type SetupInputs struct {
	Schemas datastore.SchemaSink
}

func RegisterSetup(in SetupInputs) error {
	return in.Schemas.AddSchema(store.Schema())
}

type SchemaInputs struct {
	Schemas runtimecfg.SchemaSink
}

func RegisterSchema(in SchemaInputs) error {
	return in.Schemas.AddSchema(config.SchemaSpec())
}

type StoreInputs struct {
	Store      datastore.Store
	Clock      clock.Source
	Random     io.Reader
	RuntimeCfg runtimecfg.Reader
	HotCache   hotcache.Factory
	References AssetReferences
}

type StoreOutputs struct {
	Store    api.Store
	Glossary api.GlossaryReader
}

func BindStore(in StoreInputs) (out StoreOutputs, err error) {
	st := &store.WikiStore{
		Store:      in.Store,
		Clock:      in.Clock,
		Random:     in.Random,
		RuntimeCfg: in.RuntimeCfg,
		References: in.References,
	}
	if err := st.InitCache(in.HotCache); err != nil {
		return StoreOutputs{}, err
	}
	return StoreOutputs{
		Store:    st,
		Glossary: st,
	}, nil
}

type RouteInputs struct {
	Routes        transport.Routes
	Store         api.Store
	Guard         Guard
	Responder     transport.Responder
	RuntimeCfg    runtimecfg.Reader
	Tags          TagResolver
	Permissions   PermissionChecker
	Profiles      ProfileCards
	PurposeUpload PurposeUpload
	ContentFilter contentfilter.Checker
	Audit         audit.Recorder
	Admission     admission.Policy
	Clock         clock.Source
}

func RegisterHTTP(in RouteInputs) error {
	return httpapi.Handlers{
		Store:         in.Store,
		Richtext:      richtext.New(),
		Guard:         in.Guard,
		Responder:     in.Responder,
		RuntimeCfg:    in.RuntimeCfg,
		Tags:          in.Tags,
		Permissions:   in.Permissions,
		Profiles:      in.Profiles,
		PurposeUpload: in.PurposeUpload,
		ContentFilter: in.ContentFilter,
		Audit:         in.Audit,
		Admission:     in.Admission,
		Clock:         in.Clock,
	}.Register(in.Routes)
}

type ContributionInputs struct {
	Store             api.Store
	Targets           content.TargetSink
	Embeds            content.EmbedSink
	SearchSources     content.SearchSink
	TagSources        content.TagContentSink
	ModerationTargets content.ModerationSink
	EmbedMetadata     content.EmbedMetadataSink
}

func RegisterContributions(in ContributionInputs) error {
	if in.Targets != nil {
		if err := in.Targets.AddTargetResolver(contributions.NewCommentTargetResolver(in.Store)); err != nil {
			return err
		}
	}
	if in.Embeds != nil {
		if err := in.Embeds.AddEmbedResolver(contributions.NewEmbedResolver(in.Store)); err != nil {
			return err
		}
	}
	if in.SearchSources != nil {
		if err := in.SearchSources.AddSearchSource(contributions.NewSearchSource(in.Store)); err != nil {
			return err
		}
	}
	if in.TagSources != nil {
		if err := in.TagSources.AddTagContentSource(contributions.NewTagContentSource(in.Store)); err != nil {
			return err
		}
	}
	if in.ModerationTargets != nil {
		if err := in.ModerationTargets.AddModerationTarget(contributions.NewModerationTarget(in.Store)); err != nil {
			return err
		}
	}
	if in.EmbedMetadata != nil {
		if err := in.EmbedMetadata.AddEmbedMetadataProvider(contributions.NewEmbedMetadataProvider(in.Store)); err != nil {
			return err
		}
	}
	return nil
}

type AssetInputs struct {
	Store datastore.Store
	Out   media.SourceSink
}

func RegisterAssets(in AssetInputs) error {
	return in.Out.AddSource(media.Source{
		ID:     "wiki",
		Reader: store.AssetReader{Store: in.Store},
	})
}

type ExportInputs struct {
	Store   api.Store
	Sources content.ExportSink
}

func RegisterExport(in ExportInputs) error {
	return in.Sources.AddExportSource(contributions.NewExportSource(in.Store))
}

type CleanupInputs struct {
	Store api.Store
	Hooks content.CleanupSink
}

func RegisterCleanup(in CleanupInputs) error {
	return in.Hooks.AddCleanupHook(contributions.NewCleanupHook(in.Store))
}

type InspectionInputs struct {
	Store datastore.Store
	Out   port.InspectionSink
}

func RegisterIndexInspections(in InspectionInputs) error {
	return in.Out.AddInspection(wikimaint.Inspection(in.Store))
}
