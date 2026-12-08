package collections

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/collections/api"
)

type stubStore struct{ api.Store }
type captureSchemas struct{ items []datastore.SchemaSpec }

func (c *captureSchemas) AddSchema(s datastore.SchemaSpec) error {
	c.items = append(c.items, s)
	return nil
}

type captureAssets struct{ sources []media.Source }

func (c *captureAssets) AddSource(s media.Source) error { c.sources = append(c.sources, s); return nil }

type captureEmbed struct{ resolvers []content.EmbedResolver }

func (c *captureEmbed) AddEmbedResolver(r content.EmbedResolver) error {
	c.resolvers = append(c.resolvers, r)
	return nil
}

type captureExport struct{ sources []content.ExportSource }

func (c *captureExport) AddExportSource(s content.ExportSource) error {
	c.sources = append(c.sources, s)
	return nil
}

func TestCollectionsExtensionBindings(t *testing.T) {
	schemas := &captureSchemas{}
	if err := RegisterSetup(SetupInputs{Schemas: schemas}); err != nil || len(schemas.items) != 1 || schemas.items[0].ID != "video-collections" {
		t.Fatalf("RegisterSetup unexpected: %+v err=%v", schemas.items, err)
	}
	assets := &captureAssets{}
	if err := RegisterAssetUses(AssetUseInputs{Out: assets}); err != nil || len(assets.sources) != 1 || assets.sources[0].ID != "collections" {
		t.Fatalf("RegisterAssetUses unexpected: %+v err=%v", assets.sources, err)
	}
	embeds := &captureEmbed{}
	if err := RegisterEmbeds(EmbedInputs{Store: stubStore{}, Embeds: embeds}); err != nil || len(embeds.resolvers) != 1 || embeds.resolvers[0].Kind != "collection" {
		t.Fatalf("RegisterEmbeds unexpected: %+v err=%v", embeds.resolvers, err)
	}
	exp := &captureExport{}
	if err := RegisterExport(ExportInputs{Store: stubStore{}, Out: exp}); err != nil || len(exp.sources) != 1 || exp.sources[0].ID != "collections" || exp.sources[0].Filename != "collections-export.json" {
		t.Fatalf("RegisterExport unexpected: %+v err=%v", exp.sources, err)
	}
}
