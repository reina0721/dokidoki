package bookmarks

import (
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

const LibraryConfigNamespace = "library"

// LibrarySchemaSpec declares the runtimecfg.schemas@1 specification for the shared "library" namespace.
func LibrarySchemaSpec() runtimecfg.SchemaSpec {
	minQueue := 10.0
	maxQueue := 2000.0
	minPct := 50.0
	maxPct := 100.0
	minFolder := 10.0
	maxFolder := 10000.0
	minExport := 10.0
	maxExport := 10000.0
	return runtimecfg.SchemaSpec{
		Namespace: LibraryConfigNamespace,
		Owner:     "domains.bookmarks",
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "watchLaterMaxItems",
				Type:           runtimecfg.TypeInt,
				Default:        200,
				Min:            &minQueue,
				Max:            &maxQueue,
				HotReload:      true,
				DescriptionKey: "library.watch_later_max_items",
			},
			{
				Key:            "autoRemovePercent",
				Type:           runtimecfg.TypeFloat,
				Default:        90.0,
				Min:            &minPct,
				Max:            &maxPct,
				HotReload:      true,
				DescriptionKey: "library.auto_remove_percent",
			},
			{
				Key:            "autoRemoveFromWatchLater",
				Type:           runtimecfg.TypeBool,
				Default:        true,
				HotReload:      true,
				DescriptionKey: "library.auto_remove_from_watch_later",
			},
			{
				Key:            "favoriteMaxItems",
				Type:           runtimecfg.TypeInt,
				Default:        1000,
				Min:            &minFolder,
				Max:            &maxFolder,
				HotReload:      true,
				DescriptionKey: "library.favorite_max_items",
			},
			{
				Key:            "bookmarksMaxExport",
				Type:           runtimecfg.TypeInt,
				Default:        2000,
				Min:            &minExport,
				Max:            &maxExport,
				HotReload:      true,
				DescriptionKey: "library.bookmarks_max_export",
			},
		},
	}
}

type SchemaInputs struct {
	Schemas runtimecfg.SchemaSink
}

func RegisterRuntimeCfgSchema(in SchemaInputs) error {
	if in.Schemas == nil {
		return errors.New("domains.bookmarks.runtimecfg-schema requires schemas sink")
	}
	return in.Schemas.AddSchema(LibrarySchemaSpec())
}
