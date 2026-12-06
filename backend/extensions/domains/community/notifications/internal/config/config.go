// Package config declares the dynamic runtimecfg schema for namespace "notifications"
// and loads normalized runtime delivery settings.
package config

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

const (
	Namespace = "notifications"

	DefaultFoldWindowSeconds = 900
	DefaultFoldRecentActors  = 5
	DefaultFanoutChunkSize   = 200
	DefaultDigestMaxItems    = 20
	DefaultAsyncBufferSize   = 2048
)

// Settings holds dynamic runtime tuning knobs for domains.notifications.
// Exported field names match camelCase runtimecfg keys case-insensitively without json tags.
type Settings struct {
	FoldWindowSeconds int
	FoldRecentActors  int
	FanoutChunkSize   int
	DigestMaxItems    int
	AsyncBufferSize   int
}

// Defaults returns safe baseline tuning values when no console override is stored.
func Defaults() Settings {
	return Settings{
		FoldWindowSeconds: DefaultFoldWindowSeconds,
		FoldRecentActors:  DefaultFoldRecentActors,
		FanoutChunkSize:   DefaultFanoutChunkSize,
		DigestMaxItems:    DefaultDigestMaxItems,
		AsyncBufferSize:   DefaultAsyncBufferSize,
	}
}

// Load reads namespace "notifications" from reader, falling back to normalized defaults.
func Load(ctx context.Context, reader runtimecfg.Reader) Settings {
	def := Defaults()
	loaded, _, err := runtimecfg.Load(ctx, reader, Namespace, def)
	if err != nil {
		return def
	}
	return normalize(loaded)
}

func normalize(s Settings) Settings {
	def := Defaults()
	if s.FoldWindowSeconds < 10 {
		s.FoldWindowSeconds = def.FoldWindowSeconds
	}
	if s.FoldWindowSeconds > 86400 {
		s.FoldWindowSeconds = 86400
	}
	if s.FoldRecentActors < 1 {
		s.FoldRecentActors = def.FoldRecentActors
	}
	if s.FoldRecentActors > 20 {
		s.FoldRecentActors = 20
	}
	if s.FanoutChunkSize < 10 {
		s.FanoutChunkSize = def.FanoutChunkSize
	}
	if s.FanoutChunkSize > 1000 {
		s.FanoutChunkSize = 1000
	}
	if s.DigestMaxItems < 1 {
		s.DigestMaxItems = def.DigestMaxItems
	}
	if s.DigestMaxItems > 100 {
		s.DigestMaxItems = 100
	}
	if s.AsyncBufferSize < 64 {
		s.AsyncBufferSize = def.AsyncBufferSize
	}
	if s.AsyncBufferSize > 32768 {
		s.AsyncBufferSize = 32768
	}
	return s
}

// SchemaSpec declares the runtimecfg.schemas@1 specification for namespace "notifications".
func SchemaSpec() runtimecfg.SchemaSpec {
	minFoldWindow := 10.0
	maxFoldWindow := 86400.0
	minRecentActors := 1.0
	maxRecentActors := 20.0
	minChunkSize := 10.0
	maxChunkSize := 1000.0
	minDigestItems := 1.0
	maxDigestItems := 100.0
	minBufferSize := 64.0
	maxBufferSize := 32768.0

	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     "domains.notifications",
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "foldWindowSeconds",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultFoldWindowSeconds,
				Min:            &minFoldWindow,
				Max:            &maxFoldWindow,
				HotReload:      true,
				DescriptionKey: "notifications.cfg_fold_window_seconds",
			},
			{
				Key:            "foldRecentActors",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultFoldRecentActors,
				Min:            &minRecentActors,
				Max:            &maxRecentActors,
				HotReload:      true,
				DescriptionKey: "notifications.cfg_fold_recent_actors",
			},
			{
				Key:            "fanoutChunkSize",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultFanoutChunkSize,
				Min:            &minChunkSize,
				Max:            &maxChunkSize,
				HotReload:      true,
				DescriptionKey: "notifications.cfg_fanout_chunk_size",
			},
			{
				Key:            "digestMaxItems",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultDigestMaxItems,
				Min:            &minDigestItems,
				Max:            &maxDigestItems,
				HotReload:      true,
				DescriptionKey: "notifications.cfg_digest_max_items",
			},
			{
				Key:            "asyncBufferSize",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultAsyncBufferSize,
				Min:            &minBufferSize,
				Max:            &maxBufferSize,
				HotReload:      false,
				DescriptionKey: "notifications.cfg_async_buffer_size",
			},
		},
	}
}
