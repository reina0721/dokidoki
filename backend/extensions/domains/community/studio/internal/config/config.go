// Package config declares the dynamic runtimecfg schema for namespace "studio"
// and loads normalized creator-studio operational limits.
package config

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

const (
	Namespace = "studio"

	DefaultMaxDraftVersions            = 30
	DefaultBatchMaxItems               = 50
	DefaultMaxBlockedWords             = 200
	DefaultFingerprintMaxHamming       = 10
	DefaultExperimentTargetSampleSize  = 1000
	DefaultExportDownloadTTLMinutes    = 60
	DefaultMaxInteractionBatchItems    = 100

	MaxDraftVersionsCap           = 200
	MaxBatchItemsCap              = 200
	MaxBlockedWordsCap            = 2000
	MaxFingerprintHammingCap      = 32
	MaxExperimentSampleSizeCap    = 1000000
	MaxExportDownloadTTLMinutes   = 1440
	MaxInteractionBatchItemsCap   = 500
)

// Settings holds effective dynamic limits for domains.studio.
// Exported field names match camelCase runtimecfg keys case-insensitively without json tags.
type Settings struct {
	MaxDraftVersions           int
	BatchMaxItems              int
	MaxBlockedWords            int
	FingerprintMaxHamming      int
	DefaultExperimentSampleSize int
	ExportDownloadTTLMinutes   int
	MaxInteractionBatchItems   int
}

// Defaults returns the baseline studio configuration used when no runtimecfg override exists.
func Defaults() Settings {
	return Settings{
		MaxDraftVersions:            DefaultMaxDraftVersions,
		BatchMaxItems:               DefaultBatchMaxItems,
		MaxBlockedWords:             DefaultMaxBlockedWords,
		FingerprintMaxHamming:       DefaultFingerprintMaxHamming,
		DefaultExperimentSampleSize: DefaultExperimentTargetSampleSize,
		ExportDownloadTTLMinutes:    DefaultExportDownloadTTLMinutes,
		MaxInteractionBatchItems:    DefaultMaxInteractionBatchItems,
	}
}

// Load reads namespace "studio" from reader and normalizes out-of-range values to safe bounds.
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
	if s.MaxDraftVersions < 1 {
		s.MaxDraftVersions = def.MaxDraftVersions
	}
	if s.MaxDraftVersions > MaxDraftVersionsCap {
		s.MaxDraftVersions = MaxDraftVersionsCap
	}
	if s.BatchMaxItems < 1 {
		s.BatchMaxItems = def.BatchMaxItems
	}
	if s.BatchMaxItems > MaxBatchItemsCap {
		s.BatchMaxItems = MaxBatchItemsCap
	}
	if s.MaxBlockedWords < 1 {
		s.MaxBlockedWords = def.MaxBlockedWords
	}
	if s.MaxBlockedWords > MaxBlockedWordsCap {
		s.MaxBlockedWords = MaxBlockedWordsCap
	}
	if s.FingerprintMaxHamming < 0 {
		s.FingerprintMaxHamming = def.FingerprintMaxHamming
	}
	if s.FingerprintMaxHamming > MaxFingerprintHammingCap {
		s.FingerprintMaxHamming = MaxFingerprintHammingCap
	}
	if s.DefaultExperimentSampleSize < 10 {
		s.DefaultExperimentSampleSize = def.DefaultExperimentSampleSize
	}
	if s.DefaultExperimentSampleSize > MaxExperimentSampleSizeCap {
		s.DefaultExperimentSampleSize = MaxExperimentSampleSizeCap
	}
	if s.ExportDownloadTTLMinutes < 5 {
		s.ExportDownloadTTLMinutes = def.ExportDownloadTTLMinutes
	}
	if s.ExportDownloadTTLMinutes > MaxExportDownloadTTLMinutes {
		s.ExportDownloadTTLMinutes = MaxExportDownloadTTLMinutes
	}
	if s.MaxInteractionBatchItems < 1 {
		s.MaxInteractionBatchItems = def.MaxInteractionBatchItems
	}
	if s.MaxInteractionBatchItems > MaxInteractionBatchItemsCap {
		s.MaxInteractionBatchItems = MaxInteractionBatchItemsCap
	}
	return s
}

// SchemaSpec declares the runtimecfg.schemas@1 specification for namespace "studio".
func SchemaSpec() runtimecfg.SchemaSpec {
	minZero := 0.0
	minOne := 1.0
	minFive := 5.0
	minTen := 10.0
	maxDrafts := float64(MaxDraftVersionsCap)
	maxBatch := float64(MaxBatchItemsCap)
	maxWords := float64(MaxBlockedWordsCap)
	maxHamming := float64(MaxFingerprintHammingCap)
	maxSample := float64(MaxExperimentSampleSizeCap)
	maxTTL := float64(MaxExportDownloadTTLMinutes)
	maxIntBatch := float64(MaxInteractionBatchItemsCap)

	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     "domains.studio",
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "maxDraftVersions",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMaxDraftVersions,
				Min:            &minOne,
				Max:            &maxDrafts,
				HotReload:      true,
				DescriptionKey: "studio.cfg_max_draft_versions",
			},
			{
				Key:            "batchMaxItems",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultBatchMaxItems,
				Min:            &minOne,
				Max:            &maxBatch,
				HotReload:      true,
				DescriptionKey: "studio.cfg_batch_max_items",
			},
			{
				Key:            "maxBlockedWords",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMaxBlockedWords,
				Min:            &minOne,
				Max:            &maxWords,
				HotReload:      true,
				DescriptionKey: "studio.cfg_max_blocked_words",
			},
			{
				Key:            "fingerprintMaxHamming",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultFingerprintMaxHamming,
				Min:            &minZero,
				Max:            &maxHamming,
				HotReload:      true,
				DescriptionKey: "studio.cfg_fingerprint_max_hamming",
			},
			{
				Key:            "defaultExperimentSampleSize",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultExperimentTargetSampleSize,
				Min:            &minTen,
				Max:            &maxSample,
				HotReload:      true,
				DescriptionKey: "studio.cfg_default_experiment_sample_size",
			},
			{
				Key:            "exportDownloadTTLMinutes",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultExportDownloadTTLMinutes,
				Min:            &minFive,
				Max:            &maxTTL,
				HotReload:      true,
				DescriptionKey: "studio.cfg_export_download_ttl_minutes",
			},
			{
				Key:            "maxInteractionBatchItems",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMaxInteractionBatchItems,
				Min:            &minOne,
				Max:            &maxIntBatch,
				HotReload:      true,
				DescriptionKey: "studio.cfg_max_interaction_batch_items",
			},
		},
	}
}
