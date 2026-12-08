package config

import (
	"context"
	"testing"
)

type stubReader struct{ raw []byte }

func (r stubReader) GetRaw(_ context.Context, _ string) ([]byte, int64, bool, error) {
	if len(r.raw) == 0 {
		return nil, 0, false, nil
	}
	return r.raw, 1, true, nil
}

func TestSchemaSpecContainsAllRequiredFieldsAndSensitiveFlag(t *testing.T) {
	spec := SchemaSpec()
	if spec.Namespace != Namespace || spec.Owner != "domains.monetization" {
		t.Fatalf("unexpected schema header: %+v", spec)
	}
	wantKeys := map[string]bool{
		"enabled":                     false,
		"defaultCurrency":             false,
		"platformCommissionBps":       false,
		"minChargeCents":              false,
		"maxChargeCents":              false,
		"maxSponsorshipTiers":         false,
		"sponsorshipGraceDays":        false,
		"incentivePoolCentsPerPeriod": false,
		"incentiveWatchWeight":        false,
		"incentiveInteractionWeight":  false,
		"incentiveMinQualityScore":    false,
		"callbackSignatureRequired":        false,
		"callbackSecretKey":                false,
		"refundInsufficientEarningsPolicy": false,
	}
	secretSensitive := false
	for _, f := range spec.Fields {
		if _, ok := wantKeys[f.Key]; !ok {
			t.Errorf("unexpected schema key %q", f.Key)
		}
		wantKeys[f.Key] = true
		if f.Key == "callbackSecretKey" && f.Sensitive {
			secretSensitive = true
		}
	}
	for k, seen := range wantKeys {
		if !seen {
			t.Errorf("missing required schema key %q", k)
		}
	}
	if !secretSensitive {
		t.Fatal("callbackSecretKey must be marked Sensitive: true")
	}
}

func TestLoadNormalizesOverridesAndClampsOutOfRangeValues(t *testing.T) {
	def := Load(t.Context(), nil)
	if !def.Enabled || def.DefaultCurrency != "CNY" || def.PlatformCommissionBps != 1500 || !def.CallbackSignatureRequired || def.RefundInsufficientEarningsPolicy != RefundPolicyAllowNegative {
		t.Fatalf("unexpected defaults: %+v", def)
	}

	raw := []byte(`{
		"enabled": false,
		"defaultCurrency": "usd",
		"platformCommissionBps": 25000,
		"minChargeCents": 200,
		"maxChargeCents": 100,
		"maxSponsorshipTiers": 99,
		"sponsorshipGraceDays": -5,
		"incentivePoolCentsPerPeriod": 500000,
		"incentiveWatchWeight": 2.5,
		"incentiveInteractionWeight": 30.0,
		"incentiveMinQualityScore": 15.0,
		"callbackSignatureRequired": false,
		"callbackSecretKey": "  top-secret  ",
		"refundInsufficientEarningsPolicy": "manual_review"
	}`)
	got := Load(t.Context(), stubReader{raw: raw})
	if got.Enabled {
		t.Fatal("expected enabled=false")
	}
	if got.DefaultCurrency != "USD" {
		t.Fatalf("expected normalized USD, got %q", got.DefaultCurrency)
	}
	if got.PlatformCommissionBps != DefaultPlatformCommissionBps {
		t.Fatalf("expected out-of-range commission reset to default, got %d", got.PlatformCommissionBps)
	}
	if got.MinChargeCents != 200 || got.MaxChargeCents < got.MinChargeCents {
		t.Fatalf("invalid charge bounds: min=%d max=%d", got.MinChargeCents, got.MaxChargeCents)
	}
	if got.MaxSponsorshipTiers != MaxSponsorshipTiersCap {
		t.Fatalf("expected clamped tiers=%d, got %d", MaxSponsorshipTiersCap, got.MaxSponsorshipTiers)
	}
	if got.SponsorshipGraceDays != DefaultSponsorshipGraceDays {
		t.Fatalf("expected negative grace days reset to default, got %d", got.SponsorshipGraceDays)
	}
	if got.IncentivePoolCentsPerPeriod != 500000 || got.CallbackSignatureRequired || got.CallbackSecretKey != "top-secret" || got.RefundInsufficientEarningsPolicy != RefundPolicyManualReview {
		t.Fatalf("unexpected parsed overrides: %+v", got)
	}
}
