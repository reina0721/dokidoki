package store_test

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/passkeys/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/passkeys/internal/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/passkeys/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestPasskeyStoreMongoIndexesAtomicChallengeCASAndLifecycle(t *testing.T) {
	ctx := t.Context()
	ds := datastoretest.NewStore(t, "domains.passkeys", store.Schema())

	// 1. Verify maintenance inspection reports zero missing definitions.
	insp := maintenance.Inspection(ds)
	findings, err := insp.Inspect(ctx)
	if err != nil {
		t.Fatalf("maintenance.Inspection: %v", err)
	}
	for _, f := range findings {
		if f.Class == "index.missing-definition" && f.Count > 0 {
			t.Fatalf("unexpected missing index finding: %+v", f)
		}
	}

	st := store.NewPasskeyStore(ds, nil, nil)
	now := time.Now().UTC().Truncate(time.Millisecond)

	// 2. Atomic single-use CAS race across 20 concurrent goroutines.
	ch, err := st.CreateChallenge(ctx, api.ChallengeKindLogin, "acct-race", `{"challenge":"abc"}`, now.Add(5*time.Minute), now.UnixMilli())
	if err != nil {
		t.Fatalf("CreateChallenge: %v", err)
	}
	var wins atomic.Int32
	var invalidCount atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			got, cerr := st.ConsumeChallenge(ctx, ch.ChallengeID, api.ChallengeKindLogin, "", now.Add(time.Second))
			if cerr == nil && got.Used {
				wins.Add(1)
			} else if errors.Is(cerr, api.ErrChallengeInvalid) {
				invalidCount.Add(1)
			} else {
				t.Errorf("unexpected consume error: %v", cerr)
			}
		}()
	}
	close(start)
	wg.Wait()
	if wins.Load() != 1 || invalidCount.Load() != 19 {
		t.Fatalf("atomic CAS expected 1 winner and 19 rejections, got wins=%d invalid=%d", wins.Load(), invalidCount.Load())
	}

	// 3. Expired, wrong-kind, and wrong-account challenges must be rejected.
	regCh, err := st.CreateChallenge(ctx, api.ChallengeKindRegistration, "acct-1", `{"challenge":"xyz"}`, now.Add(time.Minute), now.UnixMilli())
	if err != nil {
		t.Fatalf("CreateChallenge(reg): %v", err)
	}
	if _, err := st.ConsumeChallenge(ctx, regCh.ChallengeID, api.ChallengeKindLogin, "", now); !errors.Is(err, api.ErrChallengeInvalid) {
		t.Fatalf("expected ErrChallengeInvalid for wrong kind, got %v", err)
	}
	if _, err := st.ConsumeChallenge(ctx, regCh.ChallengeID, api.ChallengeKindRegistration, "acct-other", now); !errors.Is(err, api.ErrChallengeInvalid) {
		t.Fatalf("expected ErrChallengeInvalid for wrong account, got %v", err)
	}
	if _, err := st.ConsumeChallenge(ctx, regCh.ChallengeID, api.ChallengeKindRegistration, "acct-1", now.Add(2*time.Minute)); !errors.Is(err, api.ErrChallengeInvalid) {
		t.Fatalf("expected ErrChallengeInvalid for expired challenge, got %v", err)
	}
	if consumed, err := st.ConsumeChallenge(ctx, regCh.ChallengeID, api.ChallengeKindRegistration, "acct-1", now.Add(30*time.Second)); err != nil || !consumed.Used {
		t.Fatalf("expected valid challenge consume, got %+v err=%v", consumed, err)
	}

	// 4. Credential CRUD, duplicate key, quota, assertion update, clone warning, and cleanup.
	c1 := api.CredentialRecord{
		CredentialID:    "cred-id-1",
		AccountID:       "acct-1",
		RawID:           []byte{1, 2, 3},
		PublicKey:       []byte{4, 5, 6},
		AttestationType: "none",
		Transports:      []string{"internal"},
		AAGUID:          "00000000-0000-0000-0000-000000000000",
		SignCount:       1,
		BackupEligible:  true,
		BackupState:     true,
		UserPresent:     true,
		UserVerified:    true,
		Label:           "Key One",
		CreatedAt:       now.UnixMilli(),
	}
	if _, err := st.CreateCredential(ctx, api.CreateCredentialInput{Credential: c1, MaxPerUser: 2}); err != nil {
		t.Fatalf("CreateCredential(c1): %v", err)
	}
	if _, err := st.CreateCredential(ctx, api.CreateCredentialInput{Credential: c1, MaxPerUser: 2}); !errors.Is(err, api.ErrDuplicateCredential) {
		t.Fatalf("expected ErrDuplicateCredential, got %v", err)
	}

	c2 := c1
	c2.CredentialID = "cred-id-2"
	c2.RawID = []byte{7, 8, 9}
	c2.CreatedAt = now.Add(time.Second).UnixMilli()
	if _, err := st.CreateCredential(ctx, api.CreateCredentialInput{Credential: c2, MaxPerUser: 2}); err != nil {
		t.Fatalf("CreateCredential(c2): %v", err)
	}
	c3 := c1
	c3.CredentialID = "cred-id-3"
	if _, err := st.CreateCredential(ctx, api.CreateCredentialInput{Credential: c3, MaxPerUser: 2}); !errors.Is(err, api.ErrLimitReached) {
		t.Fatalf("expected ErrLimitReached, got %v", err)
	}

	list, err := st.ListCredentialsByAccount(ctx, "acct-1")
	if err != nil || len(list) != 2 || list[0].CredentialID != "cred-id-2" {
		t.Fatalf("expected 2 credentials sorted createdAt desc, got %+v err=%v", list, err)
	}

	renamed, err := st.RenameCredential(ctx, "acct-1", "cred-id-1", "Renamed Key")
	if err != nil || renamed.Label != "Renamed Key" {
		t.Fatalf("RenameCredential: %+v err=%v", renamed, err)
	}
	if _, err := st.RenameCredential(ctx, "acct-other", "cred-id-1", "Nope"); !errors.Is(err, api.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for cross-account rename, got %v", err)
	}

	usedAt := now.Add(10 * time.Second).UnixMilli()
	if err := st.RecordAssertion(ctx, api.AssertionUpdate{
		CredentialID: "cred-id-1",
		SignCount:    7,
		CloneWarning: true,
		BackupState:  true,
		UserPresent:  true,
		UserVerified: true,
		LastUsedAt:   usedAt,
	}); err != nil {
		t.Fatalf("RecordAssertion: %v", err)
	}
	fetched, found, err := st.FindCredentialByID(ctx, "cred-id-1")
	if err != nil || !found || fetched.SignCount != 7 || !fetched.CloneWarning || fetched.LastUsedAt != usedAt {
		t.Fatalf("unexpected fetched credential after RecordAssertion: %+v found=%v err=%v", fetched, found, err)
	}

	if err := st.DeleteCredential(ctx, "acct-1", "cred-id-2"); err != nil {
		t.Fatalf("DeleteCredential: %v", err)
	}
	if err := st.DeleteCredential(ctx, "acct-1", "cred-id-2"); !errors.Is(err, api.ErrNotFound) {
		t.Fatalf("expected ErrNotFound on repeat delete, got %v", err)
	}

	// Cleanup deletes both remaining credentials and challenges for acct-1.
	_, _ = st.CreateChallenge(ctx, api.ChallengeKindRegistration, "acct-1", `{}`, now.Add(time.Minute), now.UnixMilli())
	if err := st.CleanupAccountData(ctx, "acct-1"); err != nil {
		t.Fatalf("CleanupAccountData: %v", err)
	}
	after, err := st.ListCredentialsByAccount(ctx, "acct-1")
	if err != nil || len(after) != 0 {
		t.Fatalf("expected 0 credentials after cleanup, got %d err=%v", len(after), err)
	}
}
