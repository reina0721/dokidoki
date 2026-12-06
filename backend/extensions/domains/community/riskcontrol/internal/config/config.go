// Package config declares the dynamic runtimecfg schema for namespace "riskcontrol"
// and loads normalized adaptive captcha and anti-fraud thresholds.
package config

import (
	"context"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

const (
	Namespace = "riskcontrol"

	DefaultEnabled                  = true
	DefaultRegisterMaxPerWindow     = 5
	DefaultLoginFailMaxPerWindow    = 5
	DefaultCommentBurstMaxPerWindow = 20
	DefaultRiskScoreThreshold       = 0.70
	DefaultVelocityWindowSeconds    = 300
	DefaultChallengeTTLSeconds      = 300
	DefaultPassTicketTTLSeconds     = 600

	DefaultAntifraudWindowMinutes = 60
	DefaultViewSpikeMultiplier    = 5.0
	DefaultAutoRollbackEnabled    = false
	DefaultAutoRollbackConfidence = 0.85
	DefaultMinSpikeEvents         = 30
	DefaultMinBotClusterSize      = 5
	DefaultTelemetryRetentionDays = 14
	DefaultQuarantineTTLHours     = 24

	MaxRegisterPerWindowCap     = 1000
	MaxLoginFailPerWindowCap    = 1000
	MaxCommentBurstPerWindowCap = 5000
	MaxVelocityWindowSecondsCap = 3600
	MaxChallengeTTLSecondsCap   = 1800
	MaxPassTicketTTLSecondsCap  = 3600
	MaxAntifraudWindowMinCap    = 1440
	MaxViewSpikeMultiplierCap   = 100.0
	MaxMinSpikeEventsCap        = 100000
	MaxMinBotClusterSizeCap     = 1000
	MaxTelemetryRetentionCap    = 90
	MaxQuarantineTTLHoursCap    = 720
)

// Settings holds effective dynamic risk-control policies for domains.riskcontrol.
// Exported field names match camelCase runtimecfg keys case-insensitively without json tags.
type Settings struct {
	Enabled                  bool
	RegisterMaxPerWindow     int
	LoginFailMaxPerWindow    int
	CommentBurstMaxPerWindow int
	AlwaysRequireActions     []string
	RiskScoreThreshold       float64
	VelocityWindowSeconds    int
	ChallengeTTLSeconds      int
	PassTicketTTLSeconds     int
	AntifraudWindowMinutes   int
	ViewSpikeMultiplier      float64
	AutoRollbackEnabled      bool
	AutoRollbackConfidence   float64
	MinSpikeEvents           int
	MinBotClusterSize        int
	TelemetryRetentionDays   int
	QuarantineTTLHours       int
}

// Defaults returns the baseline riskcontrol configuration used when no runtimecfg override exists.
func Defaults() Settings {
	return Settings{
		Enabled:                  DefaultEnabled,
		RegisterMaxPerWindow:     DefaultRegisterMaxPerWindow,
		LoginFailMaxPerWindow:    DefaultLoginFailMaxPerWindow,
		CommentBurstMaxPerWindow: DefaultCommentBurstMaxPerWindow,
		AlwaysRequireActions:     []string{},
		RiskScoreThreshold:       DefaultRiskScoreThreshold,
		VelocityWindowSeconds:    DefaultVelocityWindowSeconds,
		ChallengeTTLSeconds:      DefaultChallengeTTLSeconds,
		PassTicketTTLSeconds:     DefaultPassTicketTTLSeconds,
		AntifraudWindowMinutes:   DefaultAntifraudWindowMinutes,
		ViewSpikeMultiplier:      DefaultViewSpikeMultiplier,
		AutoRollbackEnabled:      DefaultAutoRollbackEnabled,
		AutoRollbackConfidence:   DefaultAutoRollbackConfidence,
		MinSpikeEvents:           DefaultMinSpikeEvents,
		MinBotClusterSize:        DefaultMinBotClusterSize,
		TelemetryRetentionDays:   DefaultTelemetryRetentionDays,
		QuarantineTTLHours:       DefaultQuarantineTTLHours,
	}
}

// Load reads namespace "riskcontrol" from reader and normalizes out-of-range values to safe bounds.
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
	if s.RegisterMaxPerWindow < 1 {
		s.RegisterMaxPerWindow = def.RegisterMaxPerWindow
	}
	if s.RegisterMaxPerWindow > MaxRegisterPerWindowCap {
		s.RegisterMaxPerWindow = MaxRegisterPerWindowCap
	}
	if s.LoginFailMaxPerWindow < 1 {
		s.LoginFailMaxPerWindow = def.LoginFailMaxPerWindow
	}
	if s.LoginFailMaxPerWindow > MaxLoginFailPerWindowCap {
		s.LoginFailMaxPerWindow = MaxLoginFailPerWindowCap
	}
	if s.CommentBurstMaxPerWindow < 1 {
		s.CommentBurstMaxPerWindow = def.CommentBurstMaxPerWindow
	}
	if s.CommentBurstMaxPerWindow > MaxCommentBurstPerWindowCap {
		s.CommentBurstMaxPerWindow = MaxCommentBurstPerWindowCap
	}
	if s.RiskScoreThreshold < 0.05 {
		s.RiskScoreThreshold = def.RiskScoreThreshold
	}
	if s.RiskScoreThreshold > 1.0 {
		s.RiskScoreThreshold = 1.0
	}
	if s.VelocityWindowSeconds < 10 {
		s.VelocityWindowSeconds = def.VelocityWindowSeconds
	}
	if s.VelocityWindowSeconds > MaxVelocityWindowSecondsCap {
		s.VelocityWindowSeconds = MaxVelocityWindowSecondsCap
	}
	if s.ChallengeTTLSeconds < 30 {
		s.ChallengeTTLSeconds = def.ChallengeTTLSeconds
	}
	if s.ChallengeTTLSeconds > MaxChallengeTTLSecondsCap {
		s.ChallengeTTLSeconds = MaxChallengeTTLSecondsCap
	}
	if s.PassTicketTTLSeconds < 30 {
		s.PassTicketTTLSeconds = def.PassTicketTTLSeconds
	}
	if s.PassTicketTTLSeconds > MaxPassTicketTTLSecondsCap {
		s.PassTicketTTLSeconds = MaxPassTicketTTLSecondsCap
	}
	if s.AntifraudWindowMinutes < 5 {
		s.AntifraudWindowMinutes = def.AntifraudWindowMinutes
	}
	if s.AntifraudWindowMinutes > MaxAntifraudWindowMinCap {
		s.AntifraudWindowMinutes = MaxAntifraudWindowMinCap
	}
	if s.ViewSpikeMultiplier < 1.5 {
		s.ViewSpikeMultiplier = def.ViewSpikeMultiplier
	}
	if s.ViewSpikeMultiplier > MaxViewSpikeMultiplierCap {
		s.ViewSpikeMultiplier = MaxViewSpikeMultiplierCap
	}
	if s.AutoRollbackConfidence < 0.50 {
		s.AutoRollbackConfidence = def.AutoRollbackConfidence
	}
	if s.AutoRollbackConfidence > 1.0 {
		s.AutoRollbackConfidence = 1.0
	}
	if s.MinSpikeEvents < 5 {
		s.MinSpikeEvents = def.MinSpikeEvents
	}
	if s.MinSpikeEvents > MaxMinSpikeEventsCap {
		s.MinSpikeEvents = MaxMinSpikeEventsCap
	}
	if s.MinBotClusterSize < 3 {
		s.MinBotClusterSize = def.MinBotClusterSize
	}
	if s.MinBotClusterSize > MaxMinBotClusterSizeCap {
		s.MinBotClusterSize = MaxMinBotClusterSizeCap
	}
	if s.TelemetryRetentionDays < 1 {
		s.TelemetryRetentionDays = def.TelemetryRetentionDays
	}
	if s.TelemetryRetentionDays > MaxTelemetryRetentionCap {
		s.TelemetryRetentionDays = MaxTelemetryRetentionCap
	}
	if s.QuarantineTTLHours < 1 {
		s.QuarantineTTLHours = def.QuarantineTTLHours
	}
	if s.QuarantineTTLHours > MaxQuarantineTTLHoursCap {
		s.QuarantineTTLHours = MaxQuarantineTTLHoursCap
	}
	s.AlwaysRequireActions = normalizeActionList(s.AlwaysRequireActions)
	return s
}

func normalizeActionList(raw []string) []string {
	if len(raw) == 0 {
		return []string{}
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		v := strings.ToLower(strings.TrimSpace(item))
		if v == "" {
			continue
		}
		if _, dup := seen[v]; dup {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

// SchemaSpec declares the runtimecfg.schemas@1 specification for namespace "riskcontrol".
func SchemaSpec() runtimecfg.SchemaSpec {
	minOne := 1.0
	minThree := 3.0
	minFive := 5.0
	minTen := 10.0
	minThirty := 30.0
	minRisk := 0.05
	minConf := 0.50
	minMult := 1.5
	maxOne := 1.0
	maxReg := float64(MaxRegisterPerWindowCap)
	maxLogin := float64(MaxLoginFailPerWindowCap)
	maxComment := float64(MaxCommentBurstPerWindowCap)
	maxVelWin := float64(MaxVelocityWindowSecondsCap)
	maxChallengeTTL := float64(MaxChallengeTTLSecondsCap)
	maxPassTTL := float64(MaxPassTicketTTLSecondsCap)
	maxAFWin := float64(MaxAntifraudWindowMinCap)
	maxMult := MaxViewSpikeMultiplierCap
	maxMinSpike := float64(MaxMinSpikeEventsCap)
	maxMinCluster := float64(MaxMinBotClusterSizeCap)
	maxRetention := float64(MaxTelemetryRetentionCap)
	maxQuarantine := float64(MaxQuarantineTTLHoursCap)

	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     "domains.riskcontrol",
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "enabled",
				Type:           runtimecfg.TypeBool,
				Default:        DefaultEnabled,
				HotReload:      true,
				DescriptionKey: "riskcontrol.cfg_enabled",
			},
			{
				Key:            "registerMaxPerWindow",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultRegisterMaxPerWindow,
				Min:            &minOne,
				Max:            &maxReg,
				HotReload:      true,
				DescriptionKey: "riskcontrol.cfg_register_max_per_window",
			},
			{
				Key:            "loginFailMaxPerWindow",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultLoginFailMaxPerWindow,
				Min:            &minOne,
				Max:            &maxLogin,
				HotReload:      true,
				DescriptionKey: "riskcontrol.cfg_login_fail_max_per_window",
			},
			{
				Key:            "commentBurstMaxPerWindow",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultCommentBurstMaxPerWindow,
				Min:            &minOne,
				Max:            &maxComment,
				HotReload:      true,
				DescriptionKey: "riskcontrol.cfg_comment_burst_max_per_window",
			},
			{
				Key:            "alwaysRequireActions",
				Type:           runtimecfg.TypeStringList,
				Default:        []string{},
				HotReload:      true,
				DescriptionKey: "riskcontrol.cfg_always_require_actions",
			},
			{
				Key:            "riskScoreThreshold",
				Type:           runtimecfg.TypeFloat,
				Default:        DefaultRiskScoreThreshold,
				Min:            &minRisk,
				Max:            &maxOne,
				HotReload:      true,
				DescriptionKey: "riskcontrol.cfg_risk_score_threshold",
			},
			{
				Key:            "velocityWindowSeconds",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultVelocityWindowSeconds,
				Min:            &minTen,
				Max:            &maxVelWin,
				HotReload:      true,
				DescriptionKey: "riskcontrol.cfg_velocity_window_seconds",
			},
			{
				Key:            "challengeTTLSeconds",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultChallengeTTLSeconds,
				Min:            &minThirty,
				Max:            &maxChallengeTTL,
				HotReload:      true,
				DescriptionKey: "riskcontrol.cfg_challenge_ttl_seconds",
			},
			{
				Key:            "passTicketTTLSeconds",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultPassTicketTTLSeconds,
				Min:            &minThirty,
				Max:            &maxPassTTL,
				HotReload:      true,
				DescriptionKey: "riskcontrol.cfg_pass_ticket_ttl_seconds",
			},
			{
				Key:            "antifraudWindowMinutes",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultAntifraudWindowMinutes,
				Min:            &minFive,
				Max:            &maxAFWin,
				HotReload:      true,
				DescriptionKey: "riskcontrol.cfg_antifraud_window_minutes",
			},
			{
				Key:            "viewSpikeMultiplier",
				Type:           runtimecfg.TypeFloat,
				Default:        DefaultViewSpikeMultiplier,
				Min:            &minMult,
				Max:            &maxMult,
				HotReload:      true,
				DescriptionKey: "riskcontrol.cfg_view_spike_multiplier",
			},
			{
				Key:            "autoRollbackEnabled",
				Type:           runtimecfg.TypeBool,
				Default:        DefaultAutoRollbackEnabled,
				HotReload:      true,
				DescriptionKey: "riskcontrol.cfg_auto_rollback_enabled",
			},
			{
				Key:            "autoRollbackConfidence",
				Type:           runtimecfg.TypeFloat,
				Default:        DefaultAutoRollbackConfidence,
				Min:            &minConf,
				Max:            &maxOne,
				HotReload:      true,
				DescriptionKey: "riskcontrol.cfg_auto_rollback_confidence",
			},
			{
				Key:            "minSpikeEvents",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMinSpikeEvents,
				Min:            &minFive,
				Max:            &maxMinSpike,
				HotReload:      true,
				DescriptionKey: "riskcontrol.cfg_min_spike_events",
			},
			{
				Key:            "minBotClusterSize",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMinBotClusterSize,
				Min:            &minThree,
				Max:            &maxMinCluster,
				HotReload:      true,
				DescriptionKey: "riskcontrol.cfg_min_bot_cluster_size",
			},
			{
				Key:            "telemetryRetentionDays",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultTelemetryRetentionDays,
				Min:            &minOne,
				Max:            &maxRetention,
				HotReload:      true,
				DescriptionKey: "riskcontrol.cfg_telemetry_retention_days",
			},
			{
				Key:            "quarantineTTLHours",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultQuarantineTTLHours,
				Min:            &minOne,
				Max:            &maxQuarantine,
				HotReload:      true,
				DescriptionKey: "riskcontrol.cfg_quarantine_ttl_hours",
			},
		},
	}
}
