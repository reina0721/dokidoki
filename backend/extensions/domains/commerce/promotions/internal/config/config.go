// Package config declares the dynamic runtimecfg schema for namespace "promotions"
// and loads normalized brand-deal escrow and native feed promotion settings.
package config

import (
	"context"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

const (
	Namespace = "promotions"
	OwnerID   = "domains.promotions"

	DefaultEnabled                          = true
	DefaultBrandDealCommissionBps           = 1000
	DefaultBrandDealAutoAcceptDays          = 7
	DefaultNativeAdsEnabled                 = true
	DefaultRequireCampaignReview            = true
	DefaultAdInjectEveryNOrganic            = 5
	DefaultMaxAdsPerPage                    = 2
	DefaultViewerDailyCapPerCampaign        = 3
	DefaultViewerDailyTotalCap              = 20
	DefaultSuppressAdsInYouthMode           = true
	DefaultSuppressAdsForVip                = true
	DefaultMinCampaignBudgetCents     int64 = 1000
	DefaultMinCpmCents                int64 = 500
)

// Settings holds effective dynamic parameters for domains.promotions.
// Exported field names match camelCase runtimecfg keys case-insensitively without json tags.
type Settings struct {
	Enabled                          bool
	BrandDealCommissionBps           int
	BrandDealAutoAcceptDays          int
	NativeAdsEnabled                 bool
	RequireCampaignReview            bool
	AdInjectEveryNOrganic            int
	MaxAdsPerPage                    int
	DefaultViewerDailyCapPerCampaign int
	DefaultViewerDailyTotalCap       int
	SuppressAdsInYouthMode           bool
	SuppressAdsForVip                bool
	MinCampaignBudgetCents           int64
	MinCpmCents                      int64
	ImpressionSigningSecret          string
}

// Defaults returns fresh baseline settings for domains.promotions.
func Defaults() Settings {
	return Settings{
		Enabled:                          DefaultEnabled,
		BrandDealCommissionBps:           DefaultBrandDealCommissionBps,
		BrandDealAutoAcceptDays:          DefaultBrandDealAutoAcceptDays,
		NativeAdsEnabled:                 DefaultNativeAdsEnabled,
		RequireCampaignReview:            DefaultRequireCampaignReview,
		AdInjectEveryNOrganic:            DefaultAdInjectEveryNOrganic,
		MaxAdsPerPage:                    DefaultMaxAdsPerPage,
		DefaultViewerDailyCapPerCampaign: DefaultViewerDailyCapPerCampaign,
		DefaultViewerDailyTotalCap:       DefaultViewerDailyTotalCap,
		SuppressAdsInYouthMode:           DefaultSuppressAdsInYouthMode,
		SuppressAdsForVip:                DefaultSuppressAdsForVip,
		MinCampaignBudgetCents:           DefaultMinCampaignBudgetCents,
		MinCpmCents:                      DefaultMinCpmCents,
		ImpressionSigningSecret:          "",
	}
}

// Load reads namespace "promotions" from reader and clamps values into safe operational bounds.
func Load(ctx context.Context, reader runtimecfg.Reader) Settings {
	def := Defaults()
	loaded, _, err := runtimecfg.Load(ctx, reader, Namespace, def)
	if err != nil {
		return def
	}
	return normalize(loaded)
}

func normalize(s Settings) Settings {
	if s.BrandDealCommissionBps < 0 {
		s.BrandDealCommissionBps = 0
	} else if s.BrandDealCommissionBps > 5000 {
		s.BrandDealCommissionBps = 5000
	}
	if s.BrandDealAutoAcceptDays < 1 {
		s.BrandDealAutoAcceptDays = DefaultBrandDealAutoAcceptDays
	} else if s.BrandDealAutoAcceptDays > 90 {
		s.BrandDealAutoAcceptDays = 90
	}
	if s.AdInjectEveryNOrganic < 1 {
		s.AdInjectEveryNOrganic = DefaultAdInjectEveryNOrganic
	} else if s.AdInjectEveryNOrganic > 50 {
		s.AdInjectEveryNOrganic = 50
	}
	if s.MaxAdsPerPage < 0 {
		s.MaxAdsPerPage = 0
	} else if s.MaxAdsPerPage > 10 {
		s.MaxAdsPerPage = 10
	}
	if s.DefaultViewerDailyCapPerCampaign < 1 {
		s.DefaultViewerDailyCapPerCampaign = DefaultViewerDailyCapPerCampaign
	} else if s.DefaultViewerDailyCapPerCampaign > 100 {
		s.DefaultViewerDailyCapPerCampaign = 100
	}
	if s.DefaultViewerDailyTotalCap < 1 {
		s.DefaultViewerDailyTotalCap = DefaultViewerDailyTotalCap
	} else if s.DefaultViewerDailyTotalCap > 500 {
		s.DefaultViewerDailyTotalCap = 500
	}
	if s.MinCampaignBudgetCents < 100 {
		s.MinCampaignBudgetCents = DefaultMinCampaignBudgetCents
	} else if s.MinCampaignBudgetCents > 100000000 {
		s.MinCampaignBudgetCents = 100000000
	}
	if s.MinCpmCents < 100 {
		s.MinCpmCents = DefaultMinCpmCents
	} else if s.MinCpmCents > 10000000 {
		s.MinCpmCents = 10000000
	}
	s.ImpressionSigningSecret = strings.TrimSpace(s.ImpressionSigningSecret)
	return s
}

func f64Ptr(v float64) *float64 { return &v }

// SchemaSpec returns the declarative runtimecfg schema for namespace "promotions".
func SchemaSpec() runtimecfg.SchemaSpec {
	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     OwnerID,
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "enabled",
				Type:           runtimecfg.TypeBool,
				Default:        DefaultEnabled,
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				Group:          "general",
				DescriptionKey: "promotions.cfg_enabled",
			},
			{
				Key:            "brandDealCommissionBps",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultBrandDealCommissionBps,
				Min:            f64Ptr(0),
				Max:            f64Ptr(5000),
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				Group:          "brand_deals",
				DescriptionKey: "promotions.cfg_brand_deal_commission_bps",
			},
			{
				Key:            "brandDealAutoAcceptDays",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultBrandDealAutoAcceptDays,
				Min:            f64Ptr(1),
				Max:            f64Ptr(90),
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				Group:          "brand_deals",
				DescriptionKey: "promotions.cfg_brand_deal_auto_accept_days",
			},
			{
				Key:            "nativeAdsEnabled",
				Type:           runtimecfg.TypeBool,
				Default:        DefaultNativeAdsEnabled,
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				Group:          "native_ads",
				DescriptionKey: "promotions.cfg_native_ads_enabled",
			},
			{
				Key:            "requireCampaignReview",
				Type:           runtimecfg.TypeBool,
				Default:        DefaultRequireCampaignReview,
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				Group:          "native_ads",
				DescriptionKey: "promotions.cfg_require_campaign_review",
			},
			{
				Key:            "adInjectEveryNOrganic",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultAdInjectEveryNOrganic,
				Min:            f64Ptr(1),
				Max:            f64Ptr(50),
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				Group:          "native_ads",
				DescriptionKey: "promotions.cfg_ad_inject_every_n_organic",
			},
			{
				Key:            "maxAdsPerPage",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMaxAdsPerPage,
				Min:            f64Ptr(0),
				Max:            f64Ptr(10),
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				Group:          "native_ads",
				DescriptionKey: "promotions.cfg_max_ads_per_page",
			},
			{
				Key:            "defaultViewerDailyCapPerCampaign",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultViewerDailyCapPerCampaign,
				Min:            f64Ptr(1),
				Max:            f64Ptr(100),
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				Group:          "native_ads",
				DescriptionKey: "promotions.cfg_default_viewer_daily_cap_per_campaign",
			},
			{
				Key:            "defaultViewerDailyTotalCap",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultViewerDailyTotalCap,
				Min:            f64Ptr(1),
				Max:            f64Ptr(500),
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				Group:          "native_ads",
				DescriptionKey: "promotions.cfg_default_viewer_daily_total_cap",
			},
			{
				Key:            "suppressAdsInYouthMode",
				Type:           runtimecfg.TypeBool,
				Default:        DefaultSuppressAdsInYouthMode,
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				Group:          "native_ads",
				DescriptionKey: "promotions.cfg_suppress_ads_in_youth_mode",
			},
			{
				Key:            "suppressAdsForVip",
				Type:           runtimecfg.TypeBool,
				Default:        DefaultSuppressAdsForVip,
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				Group:          "native_ads",
				DescriptionKey: "promotions.cfg_suppress_ads_for_vip",
			},
			{
				Key:            "minCampaignBudgetCents",
				Type:           runtimecfg.TypeInt,
				Default:        int(DefaultMinCampaignBudgetCents),
				Min:            f64Ptr(100),
				Max:            f64Ptr(100000000),
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				Group:          "native_ads",
				DescriptionKey: "promotions.cfg_min_campaign_budget_cents",
			},
			{
				Key:            "minCpmCents",
				Type:           runtimecfg.TypeInt,
				Default:        int(DefaultMinCpmCents),
				Min:            f64Ptr(100),
				Max:            f64Ptr(10000000),
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				Group:          "native_ads",
				DescriptionKey: "promotions.cfg_min_cpm_cents",
			},
			{
				Key:            "impressionSigningSecret",
				Type:           runtimecfg.TypeString,
				Default:        "",
				Sensitive:      true,
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				Group:          "security",
				DescriptionKey: "promotions.cfg_impression_signing_secret",
			},
		},
	}
}
