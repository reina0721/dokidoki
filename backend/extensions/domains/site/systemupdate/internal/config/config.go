// Package config declares the dynamic runtimecfg schema for namespace "systemupdate"
// and loads hot-reloadable automation, maintenance window, rollout, lease, and notification policies.
package config

import (
	"context"
	"net/url"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/robfig/cron/v3"
)

const (
	Namespace = "systemupdate"

	AutomationManual         = "manual"
	AutomationPrestageOnly   = "prestage_only"
	AutomationAutoPatch      = "auto_patch"
	AutomationAutoCompatible = "auto_compatible"

	DefaultAutomationMode                   = AutomationManual
	DefaultAutoCheckIntervalSeconds         = 0
	DefaultAutoCheckJitterSeconds           = 30
	DefaultMaintenanceWindowCron            = ""
	DefaultMaintenanceWindowDurationMinutes = 120
	DefaultRespectRolloutPolicy             = true
	DefaultRequireFeedExpiry                = false
	DefaultBundleRetainGenerations          = 3
	DefaultScriptTimeoutSeconds             = 120
	DefaultWebhookTimeoutSeconds            = 15
	DefaultPhaseLeaseSeconds                = 300
	DefaultConvergenceTimeoutSeconds        = 180
	DefaultConvergencePollIntervalSeconds   = 5
	DefaultRollbackOnTargetFailure          = true
	DefaultNotifyWebhookURL                 = ""

	MaxAutoCheckIntervalSeconds         = 86400
	MaxAutoCheckJitterSeconds           = 3600
	MinMaintenanceWindowDurationMinutes = 5
	MaxMaintenanceWindowDurationMinutes = 1440
	MaxBundleRetainGenerations          = 20
	MinScriptTimeoutSeconds             = 5
	MaxScriptTimeoutSeconds             = 3600
	MinWebhookTimeoutSeconds            = 2
	MaxWebhookTimeoutSeconds            = 120
	MinPhaseLeaseSeconds                = 15
	MaxPhaseLeaseSeconds                = 7200
	MinConvergenceTimeoutSeconds        = 10
	MaxConvergenceTimeoutSeconds        = 3600
	MinConvergencePollIntervalSeconds   = 1
	MaxConvergencePollIntervalSeconds   = 300
)

// Settings holds effective dynamic runtime policies for domains.systemupdate.
// Exported field names match camelCase runtimecfg keys case-insensitively without json tags.
type Settings struct {
	AutomationMode                   string
	AutoCheckIntervalSeconds         int
	AutoCheckJitterSeconds           int
	MaintenanceWindowCron            string
	MaintenanceWindowDurationMinutes int
	RespectRolloutPolicy             bool
	RequireFeedExpiry                bool
	DefaultBundleRetainGenerations   int
	DefaultScriptTimeoutSeconds      int
	WebhookTimeoutSeconds            int
	DefaultPhaseLeaseSeconds         int
	ConvergenceTimeoutSeconds        int
	ConvergencePollIntervalSeconds   int
	RollbackOnTargetFailure          bool
	NotifyWebhookURL                 string
	NotifyEvents                     []string
}

// DefaultNotifyEvents returns the baseline lifecycle events forwarded to NotifyWebhookURL.
func DefaultNotifyEvents() []string {
	return []string{"started", "handover_restarting", "succeeded", "rolled_back", "failed"}
}

// Defaults returns the baseline system update configuration when no runtimecfg override exists.
func Defaults() Settings {
	return Settings{
		AutomationMode:                   DefaultAutomationMode,
		AutoCheckIntervalSeconds:         DefaultAutoCheckIntervalSeconds,
		AutoCheckJitterSeconds:           DefaultAutoCheckJitterSeconds,
		MaintenanceWindowCron:            DefaultMaintenanceWindowCron,
		MaintenanceWindowDurationMinutes: DefaultMaintenanceWindowDurationMinutes,
		RespectRolloutPolicy:             DefaultRespectRolloutPolicy,
		RequireFeedExpiry:                DefaultRequireFeedExpiry,
		DefaultBundleRetainGenerations:   DefaultBundleRetainGenerations,
		DefaultScriptTimeoutSeconds:      DefaultScriptTimeoutSeconds,
		WebhookTimeoutSeconds:            DefaultWebhookTimeoutSeconds,
		DefaultPhaseLeaseSeconds:         DefaultPhaseLeaseSeconds,
		ConvergenceTimeoutSeconds:        DefaultConvergenceTimeoutSeconds,
		ConvergencePollIntervalSeconds:   DefaultConvergencePollIntervalSeconds,
		RollbackOnTargetFailure:          DefaultRollbackOnTargetFailure,
		NotifyWebhookURL:                 DefaultNotifyWebhookURL,
		NotifyEvents:                     DefaultNotifyEvents(),
	}
}

// Load reads namespace "systemupdate" from reader and normalizes values to safe bounds.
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
	switch strings.ToLower(strings.TrimSpace(s.AutomationMode)) {
	case AutomationManual, AutomationPrestageOnly, AutomationAutoPatch, AutomationAutoCompatible:
		s.AutomationMode = strings.ToLower(strings.TrimSpace(s.AutomationMode))
	default:
		s.AutomationMode = def.AutomationMode
	}

	if s.AutoCheckIntervalSeconds < 0 {
		s.AutoCheckIntervalSeconds = 0
	} else if s.AutoCheckIntervalSeconds > MaxAutoCheckIntervalSeconds {
		s.AutoCheckIntervalSeconds = MaxAutoCheckIntervalSeconds
	}
	if s.AutoCheckJitterSeconds < 0 {
		s.AutoCheckJitterSeconds = 0
	} else if s.AutoCheckJitterSeconds > MaxAutoCheckJitterSeconds {
		s.AutoCheckJitterSeconds = MaxAutoCheckJitterSeconds
	}

	cronExpr := strings.TrimSpace(s.MaintenanceWindowCron)
	if cronExpr != "" {
		if _, err := cron.ParseStandard(cronExpr); err == nil {
			s.MaintenanceWindowCron = cronExpr
		} else {
			s.MaintenanceWindowCron = ""
		}
	} else {
		s.MaintenanceWindowCron = ""
	}

	if s.MaintenanceWindowDurationMinutes < MinMaintenanceWindowDurationMinutes || s.MaintenanceWindowDurationMinutes > MaxMaintenanceWindowDurationMinutes {
		s.MaintenanceWindowDurationMinutes = def.MaintenanceWindowDurationMinutes
	}
	if s.DefaultBundleRetainGenerations < 1 || s.DefaultBundleRetainGenerations > MaxBundleRetainGenerations {
		s.DefaultBundleRetainGenerations = def.DefaultBundleRetainGenerations
	}
	if s.DefaultScriptTimeoutSeconds < MinScriptTimeoutSeconds || s.DefaultScriptTimeoutSeconds > MaxScriptTimeoutSeconds {
		s.DefaultScriptTimeoutSeconds = def.DefaultScriptTimeoutSeconds
	}
	if s.WebhookTimeoutSeconds < MinWebhookTimeoutSeconds || s.WebhookTimeoutSeconds > MaxWebhookTimeoutSeconds {
		s.WebhookTimeoutSeconds = def.WebhookTimeoutSeconds
	}
	if s.DefaultPhaseLeaseSeconds < MinPhaseLeaseSeconds || s.DefaultPhaseLeaseSeconds > MaxPhaseLeaseSeconds {
		s.DefaultPhaseLeaseSeconds = def.DefaultPhaseLeaseSeconds
	}
	if s.ConvergenceTimeoutSeconds < MinConvergenceTimeoutSeconds || s.ConvergenceTimeoutSeconds > MaxConvergenceTimeoutSeconds {
		s.ConvergenceTimeoutSeconds = def.ConvergenceTimeoutSeconds
	}
	if s.ConvergencePollIntervalSeconds < MinConvergencePollIntervalSeconds || s.ConvergencePollIntervalSeconds > MaxConvergencePollIntervalSeconds {
		s.ConvergencePollIntervalSeconds = def.ConvergencePollIntervalSeconds
	}

	notifyURL := strings.TrimSpace(s.NotifyWebhookURL)
	if notifyURL != "" {
		if u, err := url.Parse(notifyURL); err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" && u.User == nil && u.Fragment == "" {
			s.NotifyWebhookURL = notifyURL
		} else {
			s.NotifyWebhookURL = ""
		}
	} else {
		s.NotifyWebhookURL = ""
	}

	if len(s.NotifyEvents) == 0 {
		s.NotifyEvents = DefaultNotifyEvents()
	} else {
		cleaned := make([]string, 0, len(s.NotifyEvents))
		for _, ev := range s.NotifyEvents {
			tok := strings.ToLower(strings.TrimSpace(ev))
			switch tok {
			case "started", "handover_restarting", "succeeded", "rolled_back", "failed":
				cleaned = append(cleaned, tok)
			}
		}
		if len(cleaned) == 0 {
			s.NotifyEvents = DefaultNotifyEvents()
		} else {
			s.NotifyEvents = cleaned
		}
	}
	return s
}

// WithinMaintenanceWindow reports whether now falls inside an active cron maintenance window.
// An empty MaintenanceWindowCron permits automated operations at any time.
func (s Settings) WithinMaintenanceWindow(now time.Time) bool {
	expr := strings.TrimSpace(s.MaintenanceWindowCron)
	if expr == "" {
		return true
	}
	sched, err := cron.ParseStandard(expr)
	if err != nil {
		return false
	}
	dur := time.Duration(s.MaintenanceWindowDurationMinutes) * time.Minute
	if dur <= 0 {
		dur = time.Duration(DefaultMaintenanceWindowDurationMinutes) * time.Minute
	}
	t := now.UTC()
	cursor := sched.Next(t.Add(-dur - time.Minute))
	for steps := 0; steps < 1500 && !cursor.After(t); steps++ {
		if !t.Before(cursor) && t.Before(cursor.Add(dur)) {
			return true
		}
		next := sched.Next(cursor)
		if !next.After(cursor) {
			break
		}
		cursor = next
	}
	return false
}

// NotifyEnabledFor reports whether lifecycle event kind should be posted to NotifyWebhookURL.
func (s Settings) NotifyEnabledFor(event string) bool {
	if strings.TrimSpace(s.NotifyWebhookURL) == "" {
		return false
	}
	for _, ev := range s.NotifyEvents {
		if ev == event {
			return true
		}
	}
	return false
}

// SchemaSpec declares the runtimecfg.schemas@1 specification for namespace "systemupdate".
func SchemaSpec() runtimecfg.SchemaSpec {
	minZero := 0.0
	minOne := 1.0
	minTwo := 2.0
	minFive := 5.0
	minTen := 10.0
	minFifteen := 15.0
	maxInterval := float64(MaxAutoCheckIntervalSeconds)
	maxJitter := float64(MaxAutoCheckJitterSeconds)
	maxWindowDur := float64(MaxMaintenanceWindowDurationMinutes)
	maxRetain := float64(MaxBundleRetainGenerations)
	maxScriptTimeout := float64(MaxScriptTimeoutSeconds)
	maxWebhookTimeout := float64(MaxWebhookTimeoutSeconds)
	maxLease := float64(MaxPhaseLeaseSeconds)
	maxConvTimeout := float64(MaxConvergenceTimeoutSeconds)
	maxConvPoll := float64(MaxConvergencePollIntervalSeconds)

	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     "domains.systemupdate",
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "automationMode",
				Type:           runtimecfg.TypeString,
				Default:        DefaultAutomationMode,
				Enum:           []string{AutomationManual, AutomationPrestageOnly, AutomationAutoPatch, AutomationAutoCompatible},
				Group:          "automation",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "systemupdate.cfg_automation_mode",
			},
			{
				Key:            "autoCheckIntervalSeconds",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultAutoCheckIntervalSeconds,
				Min:            &minZero,
				Max:            &maxInterval,
				Group:          "automation",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "systemupdate.cfg_auto_check_interval_seconds",
			},
			{
				Key:            "autoCheckJitterSeconds",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultAutoCheckJitterSeconds,
				Min:            &minZero,
				Max:            &maxJitter,
				Group:          "automation",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "systemupdate.cfg_auto_check_jitter_seconds",
			},
			{
				Key:            "maintenanceWindowCron",
				Type:           runtimecfg.TypeString,
				Default:        DefaultMaintenanceWindowCron,
				Group:          "automation",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "systemupdate.cfg_maintenance_window_cron",
			},
			{
				Key:            "maintenanceWindowDurationMinutes",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMaintenanceWindowDurationMinutes,
				Min:            &minFive,
				Max:            &maxWindowDur,
				Group:          "automation",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "systemupdate.cfg_maintenance_window_duration_minutes",
			},
			{
				Key:            "respectRolloutPolicy",
				Type:           runtimecfg.TypeBool,
				Default:        DefaultRespectRolloutPolicy,
				Group:          "policy",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "systemupdate.cfg_respect_rollout_policy",
			},
			{
				Key:            "requireFeedExpiry",
				Type:           runtimecfg.TypeBool,
				Default:        DefaultRequireFeedExpiry,
				Group:          "policy",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "systemupdate.cfg_require_feed_expiry",
			},
			{
				Key:            "defaultBundleRetainGenerations",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultBundleRetainGenerations,
				Min:            &minOne,
				Max:            &maxRetain,
				Group:          "targets",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "systemupdate.cfg_default_bundle_retain_generations",
			},
			{
				Key:            "defaultScriptTimeoutSeconds",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultScriptTimeoutSeconds,
				Min:            &minFive,
				Max:            &maxScriptTimeout,
				Group:          "targets",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "systemupdate.cfg_default_script_timeout_seconds",
			},
			{
				Key:            "webhookTimeoutSeconds",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultWebhookTimeoutSeconds,
				Min:            &minTwo,
				Max:            &maxWebhookTimeout,
				Group:          "remote",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "systemupdate.cfg_webhook_timeout_seconds",
			},
			{
				Key:            "defaultPhaseLeaseSeconds",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultPhaseLeaseSeconds,
				Min:            &minFifteen,
				Max:            &maxLease,
				Group:          "remote",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "systemupdate.cfg_default_phase_lease_seconds",
			},
			{
				Key:            "convergenceTimeoutSeconds",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultConvergenceTimeoutSeconds,
				Min:            &minTen,
				Max:            &maxConvTimeout,
				Group:          "remote",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "systemupdate.cfg_convergence_timeout_seconds",
			},
			{
				Key:            "convergencePollIntervalSeconds",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultConvergencePollIntervalSeconds,
				Min:            &minOne,
				Max:            &maxConvPoll,
				Group:          "remote",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "systemupdate.cfg_convergence_poll_interval_seconds",
			},
			{
				Key:            "rollbackOnTargetFailure",
				Type:           runtimecfg.TypeBool,
				Default:        DefaultRollbackOnTargetFailure,
				Group:          "policy",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "systemupdate.cfg_rollback_on_target_failure",
			},
			{
				Key:            "notifyWebhookUrl",
				Type:           runtimecfg.TypeString,
				Default:        DefaultNotifyWebhookURL,
				Group:          "notification",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "systemupdate.cfg_notify_webhook_url",
			},
			{
				Key:            "notifyEvents",
				Type:           runtimecfg.TypeStringList,
				Default:        DefaultNotifyEvents(),
				Group:          "notification",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "systemupdate.cfg_notify_events",
			},
		},
	}
}
