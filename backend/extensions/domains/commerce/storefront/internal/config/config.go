// Package config declares the dynamic runtimecfg schema for namespace
// "storefront" and loads normalized VIP, paid content, mall, and showcase policies.
package config

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/billing"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

const (
	Namespace = "storefront"

	DefaultEnabled                       = true
	DefaultVIPGracePeriodDays            = 7
	DefaultVIPMonthlyCoins               = int64(5)
	DefaultVIPMonthlyCouponCents         = int64(500)
	DefaultVIPHighBitrateMinHeight       = 1080
	DefaultVIPHighBitrateMinFps          = 60
	DefaultVIPRequiresHdr                = true
	DefaultPaidContentCommissionBps      = 1500
	DefaultMallDefaultCoBrandSplitBps    = 3000
	DefaultMerchReservationTTLMinutes    = 30
	DefaultMaxShowcaseProductsPerCreator = 100
	DefaultDigitalDownloadTTLSeconds     = 300
)

// Settings holds effective dynamic parameters for domains.storefront.
// Exported field names match camelCase runtimecfg keys case-insensitively without json tags.
type Settings struct {
	Enabled                       bool
	VIPGracePeriodDays            int
	VIPMonthlyCoins               int64
	VIPMonthlyCouponCents         int64
	VIPHighBitrateMinHeight       int
	VIPHighBitrateMinFps          int
	VIPRequiresHdr                bool
	PaidContentCommissionBps      int
	MallDefaultCoBrandSplitBps    int
	MerchReservationTTLMinutes    int
	MaxShowcaseProductsPerCreator int
	DigitalDownloadTTLSeconds     int
}

// Defaults returns baseline storefront runtime settings.
func Defaults() Settings {
	return Settings{
		Enabled:                       DefaultEnabled,
		VIPGracePeriodDays:            DefaultVIPGracePeriodDays,
		VIPMonthlyCoins:               DefaultVIPMonthlyCoins,
		VIPMonthlyCouponCents:         DefaultVIPMonthlyCouponCents,
		VIPHighBitrateMinHeight:       DefaultVIPHighBitrateMinHeight,
		VIPHighBitrateMinFps:          DefaultVIPHighBitrateMinFps,
		VIPRequiresHdr:                DefaultVIPRequiresHdr,
		PaidContentCommissionBps:      DefaultPaidContentCommissionBps,
		MallDefaultCoBrandSplitBps:    DefaultMallDefaultCoBrandSplitBps,
		MerchReservationTTLMinutes:    DefaultMerchReservationTTLMinutes,
		MaxShowcaseProductsPerCreator: DefaultMaxShowcaseProductsPerCreator,
		DigitalDownloadTTLSeconds:     DefaultDigitalDownloadTTLSeconds,
	}
}

// Load reads namespace "storefront" from reader and normalizes values into safe operational bounds.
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
	if s.VIPGracePeriodDays < 1 || s.VIPGracePeriodDays > 30 {
		s.VIPGracePeriodDays = def.VIPGracePeriodDays
	}
	if s.VIPMonthlyCoins < 0 || s.VIPMonthlyCoins > 1000 {
		s.VIPMonthlyCoins = def.VIPMonthlyCoins
	}
	if s.VIPMonthlyCouponCents < 0 || s.VIPMonthlyCouponCents > 100000 {
		s.VIPMonthlyCouponCents = def.VIPMonthlyCouponCents
	}
	if s.VIPHighBitrateMinHeight < 360 || s.VIPHighBitrateMinHeight > 4320 {
		s.VIPHighBitrateMinHeight = def.VIPHighBitrateMinHeight
	}
	if s.VIPHighBitrateMinFps < 24 || s.VIPHighBitrateMinFps > 240 {
		s.VIPHighBitrateMinFps = def.VIPHighBitrateMinFps
	}
	if s.PaidContentCommissionBps < 0 || s.PaidContentCommissionBps > billing.BasisPointsFull {
		s.PaidContentCommissionBps = def.PaidContentCommissionBps
	}
	if s.MallDefaultCoBrandSplitBps < 0 || s.MallDefaultCoBrandSplitBps > billing.BasisPointsFull {
		s.MallDefaultCoBrandSplitBps = def.MallDefaultCoBrandSplitBps
	}
	if s.MerchReservationTTLMinutes < 1 || s.MerchReservationTTLMinutes > 1440 {
		s.MerchReservationTTLMinutes = def.MerchReservationTTLMinutes
	}
	if s.MaxShowcaseProductsPerCreator < 1 || s.MaxShowcaseProductsPerCreator > 1000 {
		s.MaxShowcaseProductsPerCreator = def.MaxShowcaseProductsPerCreator
	}
	if s.DigitalDownloadTTLSeconds < 30 || s.DigitalDownloadTTLSeconds > 3600 {
		s.DigitalDownloadTTLSeconds = def.DigitalDownloadTTLSeconds
	}
	return s
}

// SchemaSpec declares the runtimecfg.schemas@1 specification for namespace "storefront".
func SchemaSpec() runtimecfg.SchemaSpec {
	minZero := 0.0
	minOne := 1.0
	min24 := 24.0
	min30 := 30.0
	min360 := 360.0
	max30 := 30.0
	max240 := 240.0
	max1000 := 1000.0
	max1440 := 1440.0
	max3600 := 3600.0
	max4320 := 4320.0
	maxBps := float64(billing.BasisPointsFull)
	max100000 := 100000.0

	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     "domains.storefront",
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "enabled",
				Type:           runtimecfg.TypeBool,
				Default:        DefaultEnabled,
				HotReload:      true,
				DescriptionKey: "storefront.cfg_enabled",
			},
			{
				Key:            "vipGracePeriodDays",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultVIPGracePeriodDays,
				Min:            &minOne,
				Max:            &max30,
				HotReload:      true,
				DescriptionKey: "storefront.cfg_vip_grace_period_days",
			},
			{
				Key:            "vipMonthlyCoins",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultVIPMonthlyCoins,
				Min:            &minZero,
				Max:            &max1000,
				HotReload:      true,
				DescriptionKey: "storefront.cfg_vip_monthly_coins",
			},
			{
				Key:            "vipMonthlyCouponCents",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultVIPMonthlyCouponCents,
				Min:            &minZero,
				Max:            &max100000,
				HotReload:      true,
				DescriptionKey: "storefront.cfg_vip_monthly_coupon_cents",
			},
			{
				Key:            "vipHighBitrateMinHeight",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultVIPHighBitrateMinHeight,
				Min:            &min360,
				Max:            &max4320,
				HotReload:      true,
				DescriptionKey: "storefront.cfg_vip_high_bitrate_min_height",
			},
			{
				Key:            "vipHighBitrateMinFps",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultVIPHighBitrateMinFps,
				Min:            &min24,
				Max:            &max240,
				HotReload:      true,
				DescriptionKey: "storefront.cfg_vip_high_bitrate_min_fps",
			},
			{
				Key:            "vipRequiresHdr",
				Type:           runtimecfg.TypeBool,
				Default:        DefaultVIPRequiresHdr,
				HotReload:      true,
				DescriptionKey: "storefront.cfg_vip_requires_hdr",
			},
			{
				Key:            "paidContentCommissionBps",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultPaidContentCommissionBps,
				Min:            &minZero,
				Max:            &maxBps,
				HotReload:      true,
				DescriptionKey: "storefront.cfg_paid_content_commission_bps",
			},
			{
				Key:            "mallDefaultCoBrandSplitBps",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMallDefaultCoBrandSplitBps,
				Min:            &minZero,
				Max:            &maxBps,
				HotReload:      true,
				DescriptionKey: "storefront.cfg_mall_default_co_brand_split_bps",
			},
			{
				Key:            "merchReservationTTLMinutes",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMerchReservationTTLMinutes,
				Min:            &minOne,
				Max:            &max1440,
				HotReload:      true,
				DescriptionKey: "storefront.cfg_merch_reservation_ttl_minutes",
			},
			{
				Key:            "maxShowcaseProductsPerCreator",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMaxShowcaseProductsPerCreator,
				Min:            &minOne,
				Max:            &max1000,
				HotReload:      true,
				DescriptionKey: "storefront.cfg_max_showcase_products_per_creator",
			},
			{
				Key:            "digitalDownloadTTLSeconds",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultDigitalDownloadTTLSeconds,
				Min:            &min30,
				Max:            &max3600,
				HotReload:      true,
				DescriptionKey: "storefront.cfg_digital_download_ttl_seconds",
			},
		},
	}
}
