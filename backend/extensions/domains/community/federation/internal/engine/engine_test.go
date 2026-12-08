package engine

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/federation/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/federation/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

type fakeRuntimeCfg struct {
	raw []byte
}

func (f fakeRuntimeCfg) GetRaw(_ context.Context, ns string) ([]byte, int64, bool, error) {
	if ns != "federation" || len(f.raw) == 0 {
		return nil, 0, false, nil
	}
	return f.raw, 1, true, nil
}

type fakeJobs struct {
	mu       sync.Mutex
	enqueued []jobs.Request
}

func (f *fakeJobs) Enqueue(_ context.Context, req jobs.Request) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.enqueued = append(f.enqueued, req)
	return "job-1", nil
}
func (f *fakeJobs) CancelByDedupe(context.Context, string) error { return nil }
func (f *fakeJobs) GetStatus(context.Context, string) (jobs.Record, bool, error) {
	return jobs.Record{}, false, nil
}

func TestDisabledByDefaultAndDomainPolicies(t *testing.T) {
	st := &store.FederationStore{Store: datastoretest.NewStore(t, "domains.federation", store.Schema())}
	svc := New(Options{Store: st})

	// Disabled by default -> zero impact.
	if _, err := svc.OptInOrUpdate(t.Context(), "acct-1", 1, true, "alice", "Alice", ""); !errors.Is(err, api.ErrDisabled) {
		t.Fatalf("expected ErrDisabled by default, got %v", err)
	}

	// Enable with blockedDomains & allowedDomains.
	svcEnabled := New(Options{
		Store:      st,
		RuntimeCfg: fakeRuntimeCfg{raw: []byte(`{"enabled":true,"instanceDomain":"doki.example","blockedDomains":"spam.example","allowedDomains":"good.example,partner.example"}`)},
	})
	if dec, _ := svcEnabled.EvaluateDomain(t.Context(), "spam.example"); dec.Allowed {
		t.Fatalf("expected spam.example blocked, got %+v", dec)
	}
	if dec, _ := svcEnabled.EvaluateDomain(t.Context(), "unknown.example"); dec.Allowed {
		t.Fatalf("expected non-allowlisted domain blocked, got %+v", dec)
	}
	if dec, _ := svcEnabled.EvaluateDomain(t.Context(), "good.example"); !dec.Allowed {
		t.Fatalf("expected good.example allowed, got %+v", dec)
	}

	// Admin DB block policy overrides allowlist.
	_, _ = st.UpsertDomainPolicy(t.Context(), api.DomainPolicy{Domain: "good.example", Action: api.DomainActionBlock})
	if dec, _ := svcEnabled.EvaluateDomain(t.Context(), "good.example"); dec.Allowed {
		t.Fatalf("expected DB block policy to reject good.example, got %+v", dec)
	}
}

func TestOptInFollowAcceptUndoAndPublishDelivery(t *testing.T) {
	st := &store.FederationStore{Store: datastoretest.NewStore(t, "domains.federation", store.Schema())}
	jq := &fakeJobs{}
	var deliveredTo string
	svc := New(Options{
		Store:      st,
		Jobs:       jq,
		RuntimeCfg: fakeRuntimeCfg{raw: []byte(`{"enabled":true,"instanceDomain":"doki.example","blockedDomains":"bad.example"}`)},
		SignedDeliver: func(_ context.Context, inboxURL, _, _ string, _ []byte, _ time.Time) (int, error) {
			deliveredTo = inboxURL
			return 202, nil
		},
	})

	actor, err := svc.OptInOrUpdate(t.Context(), "acct-1", 10, true, "alice", "Alice", "Anime creator")
	if err != nil {
		t.Fatalf("OptInOrUpdate: %v", err)
	}
	if !strings.Contains(actor.PublicKeyPEM, "BEGIN PUBLIC KEY") || !strings.Contains(actor.PrivateKeyPEM, "BEGIN PRIVATE KEY") {
		t.Fatalf("expected RSA PEM keypair generated")
	}
	if actor.DID != "did:web:doki.example:users:alice" {
		t.Fatalf("unexpected DID: %s", actor.DID)
	}

	// Inbound Follow from blocked domain is rejected.
	if _, err := svc.ProcessInboxActivity(t.Context(), api.InboxActivityInput{
		LocalHandle:   "alice",
		ActivityID:    "https://bad.example/follows/1",
		ActivityType:  "Follow",
		RemoteActorID: "https://bad.example/users/troll",
		RemoteDomain:  "bad.example",
	}); !errors.Is(err, api.ErrDomainBlocked) {
		t.Fatalf("expected ErrDomainBlocked, got %v", err)
	}

	// Inbound Follow from allowed domain records follower & enqueues Accept job.
	if _, err := svc.ProcessInboxActivity(t.Context(), api.InboxActivityInput{
		LocalHandle:    "alice",
		ActivityID:     "https://masto.example/follows/1",
		ActivityType:   "Follow",
		ObjectID:       ActorURI("doki.example", "alice"),
		RemoteActorID:  "https://masto.example/users/bob",
		RemoteInboxURL: "https://masto.example/users/bob/inbox",
		RemoteDomain:   "masto.example",
	}); err != nil {
		t.Fatalf("ProcessInboxActivity Follow: %v", err)
	}
	if len(jq.enqueued) != 1 || jq.enqueued[0].Kind != JobKindDeliverActivity {
		t.Fatalf("expected queued Accept delivery job, got %+v", jq.enqueued)
	}

	// Execute queued delivery job -> calls SignedDeliver.
	if err := svc.DeliverJob(t.Context(), jq.enqueued[0].Payload); err != nil {
		t.Fatalf("DeliverJob: %v", err)
	}
	if deliveredTo != "https://masto.example/users/bob/inbox" {
		t.Fatalf("expected delivery to bob inbox, got %q", deliveredTo)
	}

	// Publish outbound Note -> queues delivery to bob.
	rec, queued, err := svc.PublishNote(t.Context(), api.PublishNoteInput{
		AccountID: "acct-1",
		Content:   "Hello Fediverse!",
	})
	if err != nil || queued != 1 || rec.ActivityType != "Create" {
		t.Fatalf("PublishNote: rec=%+v queued=%d err=%v", rec, queued, err)
	}

	// Undo removes follower.
	if _, err := svc.ProcessInboxActivity(t.Context(), api.InboxActivityInput{
		LocalHandle:  "alice",
		ActivityID:   "https://masto.example/undo/1",
		ActivityType: "Undo",
		ObjectType:   "Follow", ObjectID: "https://masto.example/follows/1", ObjectActor: "https://masto.example/users/bob", ObjectTarget: ActorURI("doki.example", "alice"),
		RemoteActorID: "https://masto.example/users/bob",
		RemoteDomain:  "masto.example",
	}); err != nil {
		t.Fatalf("ProcessInboxActivity Undo: %v", err)
	}
	cnt, _ := st.CountFollowers(t.Context(), "alice")
	if cnt != 0 {
		t.Fatalf("expected 0 followers after Undo, got %d", cnt)
	}
}
