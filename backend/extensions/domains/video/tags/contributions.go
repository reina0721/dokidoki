package tags

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/internal/contributions"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/internal/registry"
)

type ContentSources = registry.ContentSources

// NewContentSources constructs the passive receiver for slot tags.content-sources@1.
func NewContentSources() *ContentSources {
	return registry.NewContentSources()
}

type SchemaInputs struct {
	Schemas runtimecfg.SchemaSink
}

func RegisterSchema(in SchemaInputs) error {
	return in.Schemas.AddSchema(config.SchemaSpec())
}

type SyndicationInputs struct {
	Repository     api.Repository
	ContentSources *ContentSources
	Syndication    content.SyndicationSink
}

type SyndicationOutputs struct {
	Registry api.ContentRegistry
}

func BindSyndication(in SyndicationInputs) (out SyndicationOutputs, err error) {
	reg := in.ContentSources.Seal()
	if err := in.Syndication.AddSyndicationSource(contributions.NewSyndicationSource(in.Repository, reg)); err != nil {
		return SyndicationOutputs{}, err
	}
	return SyndicationOutputs{Registry: reg}, nil
}

type SearchSourceInputs struct {
	Repository api.Repository
	Sources    content.SearchSink
}

func RegisterSearchSource(in SearchSourceInputs) error {
	return in.Sources.AddSearchSource(contributions.NewSearchSource(in.Repository))
}

type EmbedMetadataInputs struct {
	Repository api.Repository
	Metadata   content.EmbedMetadataSink
}

func RegisterEmbedMetadata(in EmbedMetadataInputs) error {
	return in.Metadata.AddEmbedMetadataProvider(contributions.NewEmbedMetadataProvider(in.Repository))
}

type ExportInputs struct {
	Repository api.Repository
	Sources    content.ExportSink
}

func RegisterExport(in ExportInputs) error {
	return in.Sources.AddExportSource(contributions.NewExportSource(in.Repository))
}

type CleanupInputs struct {
	Repository api.Repository
	Hooks      content.CleanupSink
}

func RegisterCleanup(in CleanupInputs) error {
	return in.Hooks.AddCleanupHook(contributions.NewCleanupHook(in.Repository))
}
