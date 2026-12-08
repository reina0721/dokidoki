package maintenance

import (
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestInspectionOwnsItsIndexPlan(t *testing.T) {
	ds := datastoretest.NewStore(t, "domains.verification", store.Schema())
	ins := Inspection(ds)
	if ins.ID != "verification" || ins.Version != 1 {
		t.Fatalf("unexpected inspection metadata: %+v", ins)
	}
	findings, err := ins.Inspect(t.Context())
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	seenEmailLowerUnique := false
	for _, f := range findings {
		if f.Class == "collection.missing" || f.Class == "index.missing-definition" || f.Class == "constraint.no-full-unique" {
			t.Fatalf("unexpected missing/drift finding: %+v", f)
		}
		if f.ID == "verification.email-lower" && f.Class == "constraint.full-unique" && f.Count == 1 {
			seenEmailLowerUnique = true
		}
	}
	if !seenEmailLowerUnique {
		t.Fatalf("missing verification.email-lower constraint.full-unique finding in %+v", findings)
	}
}

func TestRetentionCountsChallengesAndTOTP(t *testing.T) {
	ctx := t.Context()
	ds := datastoretest.NewStore(t, "domains.verification", store.Schema())
	now := time.Now().UTC().Truncate(time.Second)

	if err := ds.Collection("general-email-verification-codes").InsertOne(ctx, map[string]any{
		"email":                   "a@example.test",
		"emailLowerCase":          "a@example.test",
		"used":                    false,
		"verificationCode":        "123456",
		"verificationCreatedDate": now.Add(-5 * time.Minute).UnixMilli(),
		"totalCreateTimesToday":   1,
		"totalVerifierTimesToday": 2,
	}); err != nil {
		t.Fatal(err)
	}
	if err := ds.Collection("user-totp-authenticators").InsertOne(ctx, map[string]any{
		"UUID":             "u-1",
		"enabled":          true,
		"secret":           "SECRET",
		"otpAuth":          "otpauth://example",
		"backupCodeHash":   []string{"h1"},
		"recoveryCodeHash": "rec1",
	}); err != nil {
		t.Fatal(err)
	}

	ret := Retention(ds, 30*time.Minute, 30*time.Minute, nil)
	tallies, err := ret.Count(ctx, now)
	if err != nil {
		t.Fatalf("Retention.Count: %v", err)
	}
	get := func(group, class string) int64 {
		for _, row := range tallies {
			if row.Group == group && row.Class == class {
				return row.Count
			}
		}
		t.Fatalf("missing tally %s/%s", group, class)
		return -1
	}
	if get("retention-verification-general", "records") != 1 ||
		get("retention-verification-general", "unusedInsideTTL") != 1 ||
		get("retention-verification-general", "createQuotaToday") != 1 ||
		get("retention-verification-general", "attemptQuotaToday") != 1 ||
		get("retention-verification-general", "attemptUsesIssueTime") != 1 {
		t.Fatalf("unexpected general retention tallies: %+v", tallies)
	}
	if get("retention-verification-totp", "records") != 1 ||
		get("retention-verification-totp", "enabled") != 1 ||
		get("retention-verification-totp", "backupMaterialPresent") != 1 ||
		get("retention-verification-totp", "recoveryMaterialPresent") != 1 {
		t.Fatalf("unexpected totp retention tallies: %+v", tallies)
	}
}
