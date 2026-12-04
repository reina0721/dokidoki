package sqlite

import (
	"testing"
	"time"
)

func TestMaintenanceCountsOnlyProjectedChallengeAndDeviceFacts(t *testing.T) {
	db, r := setupDB(t)
	at := time.Date(2026, 12, 3, 0, 2, 0, 0, time.FixedZone("fixture", 19800))
	for _, s := range []struct {
		kind, owner string
		stamp       int64
		used        bool
	}{
		{"general", "a", at.Add(-time.Millisecond).UnixMilli(), false},
		{"general", "b", at.Add(-time.Hour).UnixMilli(), false},
		{"factor", "c", at.Add(-time.Minute).UnixMilli(), true},
	} {
		_, err := db.Exec("INSERT INTO verification_email_challenges(kind,owner,id,purpose,code,created_ms,sends,attempts,used,generation,email,actor) VALUES(?,?,?,'login','private',?,1,1,?,'generation',?,'actor')", s.kind, s.owner, newID(), s.stamp, s.used, s.owner)
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := r.SavePendingTOTP(t.Context(), "secret-owner", "secret-key", "secret-uri", at.UnixMilli()); err != nil {
		t.Fatal(err)
	}
	f, err := Inspection(db).Inspect(t.Context())
	if err != nil || len(f) != 7 {
		t.Fatal(f, err)
	}
	for _, item := range f {
		if !item.Valid() || item.Count != 1 {
			t.Fatal(item)
		}
	}
	counts, err := Retention(db, time.Minute, time.Minute, nil).Count(t.Context(), at)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int64{"general.records": 2, "general.expiredWithCode": 1, "general.unusedInsideTTL": 1, "general.createQuotaToday": 1, "general.attemptUsesIssueTime": 2, "factor.usedWithCode": 1, "totp.pending": 1, "totp.secretPresent": 1, "totp.uriPresent": 1, "totp.backupMaterialPresent": 0}
	for _, v := range counts {
		if !v.Valid() {
			t.Fatal(v)
		}
		key := v.Group[len("retention-verification-"):] + "." + v.Class
		if n, ok := want[key]; ok {
			if n != v.Count {
				t.Fatal(key, n, v.Count)
			}
			delete(want, key)
		}
	}
	if len(want) != 0 {
		t.Fatal(want)
	}
}
