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

type memStore struct {
	mu         sync.Mutex
	actors     map[string]api.ActorRecord
	byHandle   map[string]string
	followers  map[string]map[string]api.FollowerRecord
	activities map[string]api.ActivityRecord
	policies   map[string]api.DomainPolicy
}

func newMemStore() *memStore {
	return &memStore{
		actors:     make(map[string]api.ActorRecord),
		byHandle:   make(map[string]string),
		followers:  make(map[string]map[string]api.FollowerRecord),
		activities: make(map[string]api.ActivityRecord),
		policies:   make(map[string]api.DomainPolicy),
	}
}

func (s *memStore) UpsertActor(_ context.Context, in api.UpsertActorInput) (api.ActorRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	lower := strings.ToLower(in.Handle)
	if owner, ok := s.byHandle[lower]; ok && owner != in.AccountID {
		return api.ActorRecord{}, api.ErrHandleTaken
	}
	rec := api.ActorRecord{
		AccountID:     in.AccountID,
		UID:           in.UID,
		Handle:        in.Handle,
		DisplayName:   in.DisplayName,
		Summary:       in.Summary,
		Enabled:       in.Enabled,
		PublicKeyPEM:  in.PublicKeyPEM,
		PrivateKeyPEM: in.PrivateKeyPEM,
		DID:           in.DID,
		CreatedAt:     in.Now,
		UpdatedAt:     in.Now,
	}
	s.actors[in.AccountID] = rec
	s.byHandle[lower] = in.AccountID
	return rec, nil
}
func (s *memStore) GetActorByAccount(_ context.Context, accountID string) (api.ActorRecord, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.actors[accountID]
	return a, ok, nil
}
func (s *memStore) GetActorByHandle(_ context.Context, handle string) (api.ActorRecord, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	acctID, ok := s.byHandle[strings.ToLower(handle)]
	if !ok {
		return api.ActorRecord{}, false, nil
	}
	a, ok := s.actors[acctID]
	return a, ok, nil
}
func (s *memStore) UpsertFollower(_ context.Context, rec api.FollowerRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	lower := strings.ToLower(rec.LocalHandle)
	if s.followers[lower] == nil {
		s.followers[lower] = make(map[string]api.FollowerRecord)
	}
	s.followers[lower][rec.RemoteActorID] = rec
	return nil
}
func (s *memStore) RemoveFollower(_ context.Context, localHandle, remoteActorID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.followers[strings.ToLower(localHandle)], remoteActorID)
	return nil
}
func (s *memStore) ListFollowers(_ context.Context, localHandle string, _ int) ([]api.FollowerRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []api.FollowerRecord
	for _, f := range s.followers[strings.ToLower(localHandle)] {
		out = append(out, f)
	}
	return out, nil
}
func (s *memStore) CountFollowers(_ context.Context, localHandle string) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return int64(len(s.followers[strings.ToLower(localHandle)])), nil
}
func (s *memStore) SaveActivity(_ context.Context, rec api.ActivityRecord) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.activities[rec.ActivityID]; exists {
		return false, nil
	}
	s.activities[rec.ActivityID] = rec
	return true, nil
}
func (s *memStore) ListOutboxActivities(_ context.Context, localHandle string, _ int) ([]api.ActivityRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []api.ActivityRecord
	for _, a := range s.activities {
		if strings.EqualFold(a.LocalHandle, localHandle) && a.Direction == api.DirectionOutbound {
			out = append(out, a)
		}
	}
	return out, nil
}
func (s *memStore) CountOutboxActivities(ctx context.Context, localHandle string) (int64, error) {
	items, err := s.ListOutboxActivities(ctx, localHandle, 100)
	return int64(len(items)), err
}
func (s *memStore) ListDomainPolicies(_ context.Context) ([]api.DomainPolicy, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []api.DomainPolicy
	for _, p := range s.policies {
		out = append(out, p)
	}
	return out, nil
}
func (s *memStore) GetDomainPolicy(_ context.Context, domain string) (api.DomainPolicy, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.policies[strings.ToLower(domain)]
	return p, ok, nil
}
func (s *memStore) UpsertDomainPolicy(_ context.Context, p api.DomainPolicy) (api.DomainPolicy, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p.Domain = strings.ToLower(p.Domain)
	s.policies[p.Domain] = p
	return p, nil
}
func (s *memStore) DeleteDomainPolicy(_ context.Context, domain string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := strings.ToLower(domain)
	if _, ok := s.policies[d]; !ok {
		return api.ErrNotFound
	}
	delete(s.policies, d)
	return nil
}
func (s *memStore) ExportAccountData(context.Context, string) (api.ExportBundle, error) {
	return api.ExportBundle{}, nil
}
func (s *memStore) CleanupAccountData(context.Context, string) error { return nil }

func TestDisabledByDefaultAndDomainPolicies(t *testing.T) {
	st := newMemStore()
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
	st := newMemStore()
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
		LocalHandle:   "alice",
		ActivityID:    "https://masto.example/undo/1",
		ActivityType:  "Undo",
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
