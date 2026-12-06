// Package config declares the dynamic runtimecfg schema for namespace "operations"
// and loads normalized placement, contest, support, and health-sampler parameters.
package config

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

const (
	Namespace = "operations"

	DefaultPlacementsCacheTTLSeconds   = 60
	DefaultMaxActivePopups             = 3
	DefaultMaxSupportTicketsPerDay     = 10
	DefaultHealthSampleIntervalSeconds = 300
	DefaultStatusDegradedLatencyMs     = 500
	DefaultContestMaxEntriesPerUser    = 5
)

// Settings holds effective dynamic parameters for domains.operations.
// Exported field names match camelCase runtimecfg keys case-insensitively without json tags.
type Settings struct {
	PlacementsCacheTTLSeconds   int
	MaxActivePopups             int
	MaxSupportTicketsPerDay     int
	HealthSampleIntervalSeconds int
	StatusDegradedLatencyMs     int64
	ContestMaxEntriesPerUser    int
}

// Defaults returns baseline site-operations parameters.
func Defaults() Settings {
	return Settings{
		PlacementsCacheTTLSeconds:   DefaultPlacementsCacheTTLSeconds,
		MaxActivePopups:             DefaultMaxActivePopups,
		MaxSupportTicketsPerDay:     DefaultMaxSupportTicketsPerDay,
		HealthSampleIntervalSeconds: DefaultHealthSampleIntervalSeconds,
		StatusDegradedLatencyMs:     DefaultStatusDegradedLatencyMs,
		ContestMaxEntriesPerUser:    DefaultContestMaxEntriesPerUser,
	}
}

// Load reads namespace "operations" from reader and normalizes values into safe operational bounds.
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
	if s.PlacementsCacheTTLSeconds < 5 || s.PlacementsCacheTTLSeconds > 3600 {
		s.PlacementsCacheTTLSeconds = def.PlacementsCacheTTLSeconds
	}
	if s.MaxActivePopups < 1 || s.MaxActivePopups > 20 {
		s.MaxActivePopups = def.MaxActivePopups
	}
	if s.MaxSupportTicketsPerDay < 1 || s.MaxSupportTicketsPerDay > 100 {
		s.MaxSupportTicketsPerDay = def.MaxSupportTicketsPerDay
	}
	if s.HealthSampleIntervalSeconds < 30 || s.HealthSampleIntervalSeconds > 3600 {
		s.HealthSampleIntervalSeconds = def.HealthSampleIntervalSeconds
	}
	if s.StatusDegradedLatencyMs < 10 || s.StatusDegradedLatencyMs > 30000 {
		s.StatusDegradedLatencyMs = def.StatusDegradedLatencyMs
	}
	if s.ContestMaxEntriesPerUser < 1 || s.ContestMaxEntriesPerUser > 50 {
		s.ContestMaxEntriesPerUser = def.ContestMaxEntriesPerUser
	}
	return s
}

// SchemaSpec declares the runtimecfg.schemas@1 specification for namespace "operations".
func SchemaSpec() runtimecfg.SchemaSpec {
	minOne := 1.0
	minFive := 5.0
	minTen := 10.0
	minThirty := 30.0
	max20 := 20.0
	max50 := 50.0
	max100 := 100.0
	max3600 := 3600.0
	max30000 := 30000.0

	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     "domains.operations",
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "placementsCacheTTLSeconds",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultPlacementsCacheTTLSeconds,
				Min:            &minFive,
				Max:            &max3600,
				HotReload:      true,
				DescriptionKey: "operations.cfg_placements_cache_ttl_seconds",
			},
			{
				Key:            "maxActivePopups",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMaxActivePopups,
				Min:            &minOne,
				Max:            &max20,
				HotReload:      true,
				DescriptionKey: "operations.cfg_max_active_popups",
			},
			{
				Key:            "maxSupportTicketsPerDay",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMaxSupportTicketsPerDay,
				Min:            &minOne,
				Max:            &max100,
				HotReload:      true,
				DescriptionKey: "operations.cfg_max_support_tickets_per_day",
			},
			{
				Key:            "healthSampleIntervalSeconds",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultHealthSampleIntervalSeconds,
				Min:            &minThirty,
				Max:            &max3600,
				HotReload:      true,
				DescriptionKey: "operations.cfg_health_sample_interval_seconds",
			},
			{
				Key:            "statusDegradedLatencyMs",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultStatusDegradedLatencyMs,
				Min:            &minTen,
				Max:            &max30000,
				HotReload:      true,
				DescriptionKey: "operations.cfg_status_degraded_latency_ms",
			},
			{
				Key:            "contestMaxEntriesPerUser",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultContestMaxEntriesPerUser,
				Min:            &minOne,
				Max:            &max50,
				HotReload:      true,
				DescriptionKey: "operations.cfg_contest_max_entries_per_user",
			},
		},
	}
}
