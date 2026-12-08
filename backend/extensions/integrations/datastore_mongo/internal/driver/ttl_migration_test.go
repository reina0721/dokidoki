package driver

import (
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

func TestMongoTTLRulesCoercionAndExpiryDerivationWithoutSyntheticKeys(t *testing.T) {
	base := time.Date(2026, 12, 8, 12, 0, 0, 123000000, time.UTC)

	// 1. RetentionAt: "expiresAtDate" coerces only "expiresAtDate" and NEVER injects synthetic "expiresAt".
	specRet := datastore.CollectionSpec{
		Name:        "sessions",
		RetentionAt: "expiresAtDate",
	}
	rulesRet := extractMongoTTLRules(specRet)
	docRet := datastore.Document{
		"_id":           "sess-1",
		"expiresAtDate": base.Format(time.RFC3339Nano),
		"createdAt":     base.Add(-time.Hour).Format(time.RFC3339Nano),
	}
	coerceMongoTTLFields(docRet, rulesRet)
	if _, injected := docRet["expiresAt"]; injected {
		t.Fatalf("coerceMongoTTLFields must never inject synthetic expiresAt key: %+v", docRet)
	}
	if _, ok := docRet["expiresAtDate"].(time.Time); !ok {
		t.Fatalf("expected expiresAtDate coerced to time.Time, got %T", docRet["expiresAtDate"])
	}
	if _, ok := docRet["createdAt"].(string); !ok {
		t.Fatalf("expected non-TTL createdAt field left as string, got %T", docRet["createdAt"])
	}
	expRet := computeMongoExpiresAt(docRet, rulesRet)
	if expRet == nil || !expRet.Equal(base) {
		t.Fatalf("expected expiresAt=%v, got %v", base, expRet)
	}

	// 2. ExpireAfter > 0 derives ExpiresAt = createdAt + ExpireAfter without mutating keys.
	specAfter := datastore.CollectionSpec{
		Name: "ephemeral_tokens",
		Indexes: []datastore.IndexSpec{{
			Name:        "ttl_created",
			Keys:        []datastore.IndexKey{datastore.AscKey("createdAt")},
			ExpireAfter: 30 * time.Minute,
		}},
	}
	rulesAfter := extractMongoTTLRules(specAfter)
	docAfter := datastore.Document{
		"_id":       "tok-1",
		"createdAt": base.Format(time.RFC3339Nano),
	}
	coerceMongoTTLFields(docAfter, rulesAfter)
	if _, injected := docAfter["expiresAt"]; injected {
		t.Fatalf("ExpireAfter collection must not get synthetic expiresAt key: %+v", docAfter)
	}
	expAfter := computeMongoExpiresAt(docAfter, rulesAfter)
	wantAfter := base.Add(30 * time.Minute)
	if expAfter == nil || !expAfter.Equal(wantAfter) {
		t.Fatalf("expected expiresAt=%v, got %v", wantAfter, expAfter)
	}
}
