package store

import (
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestSettingsExplicitFieldsTrackPatchedPreferencesOnly(t *testing.T) {
	ctx := t.Context()
	ds := datastoretest.NewStore(t, "domains.profiles", Schema())
	reg := Registration{Store: ds}
	if err := reg.Seed(ctx, "acc-1", 101, "alice", nil, 1000); err != nil {
		t.Fatal(err)
	}
	profiles := &Profiles{Store: ds}

	initial, err := profiles.GetSettings(ctx, "acc-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(initial.ExplicitFields) != 0 {
		t.Fatalf("expected empty explicitFields on fresh seed, got %v", initial.ExplicitFields)
	}

	if _, err := profiles.CompleteOnboarding(ctx, "acc-1", 101, []int64{7}, nil, 2000); err != nil {
		t.Fatal(err)
	}
	afterOnboarding, err := profiles.GetSettings(ctx, "acc-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(afterOnboarding.ExplicitFields) != 0 {
		t.Fatalf("CompleteOnboarding must not pollute explicitFields, got %v", afterOnboarding.ExplicitFields)
	}

	first, err := profiles.UpdateSettings(ctx, "acc-1", 101, map[string]any{
		"locale":            "zh-Hans",
		"privacy.favorites": "private",
	}, 3000)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(first.ExplicitFields, []string{"locale"}) {
		t.Fatalf("expected [locale], got %v", first.ExplicitFields)
	}

	second, err := profiles.UpdateSettings(ctx, "acc-1", 101, map[string]any{
		"timezone": "Asia/Shanghai",
		"locale":   "ja",
	}, 4000)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(second.ExplicitFields, []string{"locale", "timezone"}) {
		t.Fatalf("expected deduplicated sorted [locale timezone], got %v", second.ExplicitFields)
	}
}
