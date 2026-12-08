// Package config declares the dynamic runtimecfg schema for namespace "monetization"
// and loads normalized commerce settlement, charging, sponsorship, incentive, and callback policies.
package config

import (
	"context"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/billing"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

const (
	Namespace = "monetization"

	DefaultEnabled                     = true
	DefaultCurrency                    = "CNY"
	DefaultPlatformCommissionBps       = 1500
	DefaultMinChargeCents              = int64(100)
	DefaultMaxChargeCents              = int64(500000)
	DefaultMaxSponsorshipTiers         = 6
	DefaultSponsorshipGraceDays        = 7
	DefaultIncentivePoolCentsPerPeriod = int64(1000000)
	DefaultIncentiveWatchWeight        = 1.0
	DefaultIncentiveInteractionWeight  = 25.0
	DefaultIncentiveMinQualityScore    = 10.0
	DefaultCallbackSignatureRequired        = true
	DefaultCallbackSecretKey                = ""
	RefundPolicyAllowNegative               = "allow_negative"
	RefundPolicyManualReview                = "manual_review"
	DefaultRefundInsufficientEarningsPolicy = RefundPolicyAllowNegative

	MaxCommissionBpsCap       = billing.BasisPointsFull
	MaxChargeCentsCap         = int64(100000000)
	MaxSponsorshipTiersCap    = 20
	MaxSponsorshipGraceDays   = 90
	MaxIncentivePoolCentsCap  = int64(100000000000)
	MaxIncentiveWeightCap     = 10000.0
	MaxIncentiveMinScoreCap   = 1000000.0
)

// Settings holds effective dynamic runtime policies for domains.monetization.
// Exported field names match camelCase runtimecfg keys case-insensitively without json tags.
type Settings struct {
	Enabled                     bool
	DefaultCurrency             string
	PlatformCommissionBps       int
	MinChargeCents              int64
	MaxChargeCents              int64
	MaxSponsorshipTiers         int
	SponsorshipGraceDays        int
	IncentivePoolCentsPerPeriod int64
	IncentiveWatchWeight        float64
	IncentiveInteractionWeight  float64
	IncentiveMinQualityScore    float64
	CallbackSignatureRequired        bool
	CallbackSecretKey                string
	RefundInsufficientEarningsPolicy string
}

// Defaults returns the baseline monetization configuration used when no runtimecfg override exists.
func Defaults() Settings {
	return Settings{
		Enabled:                          DefaultEnabled,
		DefaultCurrency:                  DefaultCurrency,
		PlatformCommissionBps:            DefaultPlatformCommissionBps,
		MinChargeCents:                   DefaultMinChargeCents,
		MaxChargeCents:                   DefaultMaxChargeCents,
		MaxSponsorshipTiers:              DefaultMaxSponsorshipTiers,
		SponsorshipGraceDays:             DefaultSponsorshipGraceDays,
		IncentivePoolCentsPerPeriod:      DefaultIncentivePoolCentsPerPeriod,
		IncentiveWatchWeight:             DefaultIncentiveWatchWeight,
		IncentiveInteractionWeight:       DefaultIncentiveInteractionWeight,
		IncentiveMinQualityScore:         DefaultIncentiveMinQualityScore,
		CallbackSignatureRequired:        DefaultCallbackSignatureRequired,
		CallbackSecretKey:                DefaultCallbackSecretKey,
		RefundInsufficientEarningsPolicy: DefaultRefundInsufficientEarningsPolicy,
	}
}

// Load reads namespace "monetization" from reader and normalizes values to safe bounds.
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
	if cur, err := billing.NormalizeCurrency(s.DefaultCurrency); err == nil {
		s.DefaultCurrency = cur
	} else {
		s.DefaultCurrency = def.DefaultCurrency
	}
	if s.PlatformCommissionBps < 0 || s.PlatformCommissionBps > MaxCommissionBpsCap {
		s.PlatformCommissionBps = def.PlatformCommissionBps
	}
	if s.MinChargeCents < 1 {
		s.MinChargeCents = def.MinChargeCents
	}
	if s.MinChargeCents > MaxChargeCentsCap {
		s.MinChargeCents = MaxChargeCentsCap
	}
	if s.MaxChargeCents < s.MinChargeCents {
		s.MaxChargeCents = max(def.MaxChargeCents, s.MinChargeCents)
	}
	if s.MaxChargeCents > MaxChargeCentsCap {
		s.MaxChargeCents = MaxChargeCentsCap
	}
	if s.MaxSponsorshipTiers < 1 {
		s.MaxSponsorshipTiers = def.MaxSponsorshipTiers
	}
	if s.MaxSponsorshipTiers > MaxSponsorshipTiersCap {
		s.MaxSponsorshipTiers = MaxSponsorshipTiersCap
	}
	if s.SponsorshipGraceDays < 0 {
		s.SponsorshipGraceDays = def.SponsorshipGraceDays
	}
	if s.SponsorshipGraceDays > MaxSponsorshipGraceDays {
		s.SponsorshipGraceDays = MaxSponsorshipGraceDays
	}
	if s.IncentivePoolCentsPerPeriod < 0 {
		s.IncentivePoolCentsPerPeriod = def.IncentivePoolCentsPerPeriod
	}
	if s.IncentivePoolCentsPerPeriod > MaxIncentivePoolCentsCap {
		s.IncentivePoolCentsPerPeriod = MaxIncentivePoolCentsCap
	}
	if s.IncentiveWatchWeight < 0 || s.IncentiveWatchWeight > MaxIncentiveWeightCap {
		s.IncentiveWatchWeight = def.IncentiveWatchWeight
	}
	if s.IncentiveInteractionWeight < 0 || s.IncentiveInteractionWeight > MaxIncentiveWeightCap {
		s.IncentiveInteractionWeight = def.IncentiveInteractionWeight
	}
	if s.IncentiveMinQualityScore < 0 || s.IncentiveMinQualityScore > MaxIncentiveMinScoreCap {
		s.IncentiveMinQualityScore = def.IncentiveMinQualityScore
	}
	s.CallbackSecretKey = strings.TrimSpace(s.CallbackSecretKey)
	switch strings.ToLower(strings.TrimSpace(s.RefundInsufficientEarningsPolicy)) {
	case RefundPolicyManualReview:
		s.RefundInsufficientEarningsPolicy = RefundPolicyManualReview
	default:
		s.RefundInsufficientEarningsPolicy = RefundPolicyAllowNegative
	}
	return s
}

// SchemaSpec declares the runtimecfg.schemas@1 specification for namespace "monetization".
func SchemaSpec() runtimecfg.SchemaSpec {
	minZero := 0.0
	minOne := 1.0
	maxBps := float64(MaxCommissionBpsCap)
	maxCharge := float64(MaxChargeCentsCap)
	maxTiers := float64(MaxSponsorshipTiersCap)
	maxGrace := float64(MaxSponsorshipGraceDays)
	maxPool := float64(MaxIncentivePoolCentsCap)
	maxWeight := MaxIncentiveWeightCap
	maxMinScore := MaxIncentiveMinScoreCap

	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     "domains.monetization",
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "enabled",
				Type:           runtimecfg.TypeBool,
				Default:        DefaultEnabled,
				HotReload:      true,
				DescriptionKey: "monetization.cfg_enabled",
			},
			{
				Key:            "defaultCurrency",
				Type:           runtimecfg.TypeString,
				Default:        DefaultCurrency,
				HotReload:      true,
				DescriptionKey: "monetization.cfg_default_currency",
			},
			{
				Key:            "platformCommissionBps",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultPlatformCommissionBps,
				Min:            &minZero,
				Max:            &maxBps,
				HotReload:      true,
				DescriptionKey: "monetization.cfg_platform_commission_bps",
			},
			{
				Key:            "minChargeCents",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMinChargeCents,
				Min:            &minOne,
				Max:            &maxCharge,
				HotReload:      true,
				DescriptionKey: "monetization.cfg_min_charge_cents",
			},
			{
				Key:            "maxChargeCents",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMaxChargeCents,
				Min:            &minOne,
				Max:            &maxCharge,
				HotReload:      true,
				DescriptionKey: "monetization.cfg_max_charge_cents",
			},
			{
				Key:            "maxSponsorshipTiers",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMaxSponsorshipTiers,
				Min:            &minOne,
				Max:            &maxTiers,
				HotReload:      true,
				DescriptionKey: "monetization.cfg_max_sponsorship_tiers",
			},
			{
				Key:            "sponsorshipGraceDays",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultSponsorshipGraceDays,
				Min:            &minZero,
				Max:            &maxGrace,
				HotReload:      true,
				DescriptionKey: "monetization.cfg_sponsorship_grace_days",
			},
			{
				Key:            "incentivePoolCentsPerPeriod",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultIncentivePoolCentsPerPeriod,
				Min:            &minZero,
				Max:            &maxPool,
				HotReload:      true,
				DescriptionKey: "monetization.cfg_incentive_pool_cents_per_period",
			},
			{
				Key:            "incentiveWatchWeight",
				Type:           runtimecfg.TypeFloat,
				Default:        DefaultIncentiveWatchWeight,
				Min:            &minZero,
				Max:            &maxWeight,
				HotReload:      true,
				DescriptionKey: "monetization.cfg_incentive_watch_weight",
			},
			{
				Key:            "incentiveInteractionWeight",
				Type:           runtimecfg.TypeFloat,
				Default:        DefaultIncentiveInteractionWeight,
				Min:            &minZero,
				Max:            &maxWeight,
				HotReload:      true,
				DescriptionKey: "monetization.cfg_incentive_interaction_weight",
			},
			{
				Key:            "incentiveMinQualityScore",
				Type:           runtimecfg.TypeFloat,
				Default:        DefaultIncentiveMinQualityScore,
				Min:            &minZero,
				Max:            &maxMinScore,
				HotReload:      true,
				DescriptionKey: "monetization.cfg_incentive_min_quality_score",
			},
			{
				Key:            "callbackSignatureRequired",
				Type:           runtimecfg.TypeBool,
				Default:        DefaultCallbackSignatureRequired,
				HotReload:      true,
				DescriptionKey: "monetization.cfg_callback_signature_required",
			},
			{
				Key:            "callbackSecretKey",
				Type:           runtimecfg.TypeString,
				Default:        DefaultCallbackSecretKey,
				Sensitive:      true,
				HotReload:      true,
				DescriptionKey: "monetization.cfg_callback_secret_key",
			},
			{
				Key:            "refundInsufficientEarningsPolicy",
				Type:           runtimecfg.TypeString,
				Default:        DefaultRefundInsufficientEarningsPolicy,
				Enum:           []string{RefundPolicyAllowNegative, RefundPolicyManualReview},
				HotReload:      true,
				DescriptionKey: "monetization.cfg_refund_insufficient_earnings_policy",
			},
		},
	}
}
