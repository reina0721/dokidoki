package gc

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
)

type fixedClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fixedClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fixedClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type fakeRuntimeCfg struct {
	mu     sync.Mutex
	policy Policy
}

func (f *fakeRuntimeCfg) GetRaw(_ context.Context, namespace string) ([]byte, int64, bool, error) {
	if namespace != Namespace {
		return nil, 0, false, nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	raw, err := json.Marshal(policyJSON{
		Enabled:           f.policy.Enabled,
		DryRun:            f.policy.DryRun,
		GraceHours:        f.policy.GraceHours,
		BatchLimit:        f.policy.BatchLimit,
		MinObjectAgeHours: f.policy.MinObjectAgeHours,
	})
	return raw, 1, true, err
}

type fakeSource struct {
	mu   sync.Mutex
	keys []string
	err  error
}

func (s *fakeSource) SetKeys(keys ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.keys = slices.Clone(keys)
}

func (s *fakeSource) AssetUses(ctx context.Context, limit int, visit media.Visit) error {
	s.mu.Lock()
	keys := slices.Clone(s.keys)
	err := s.err
	s.mu.Unlock()
	if err != nil {
		return err
	}
	return media.ReadPages(ctx, limit, visit, func(emit func(media.Use) error) error {
		for i, k := range keys {
			if err := emit(media.Use{
				Entity:      "entity/" + k,
				Slot:        "slot/" + string(rune('a'+i%26)),
				Fingerprint: media.Fingerprint(k),
			}); err != nil {
				return err
			}
		}
		return nil
	})
}

type memRepo struct {
	mu           sync.Mutex
	reservations []string
	multiparts   []string
	candidates   map[string]Candidate
	ledger       []LedgerEntry
}

func newMemRepo() *memRepo {
	return &memRepo{candidates: map[string]Candidate{}}
}

func (r *memRepo) ActiveReservationFingerprints(context.Context, time.Time) ([]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.reservations), nil
}

func (r *memRepo) ActiveMultipartFingerprints(context.Context, time.Time) ([]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.multiparts), nil
}

func (r *memRepo) UpsertOrphanCandidate(_ context.Context, cand Candidate) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if prev, exists := r.candidates[cand.ObjectKey]; exists {
		prev.LastSeenAt = cand.LastSeenAt
		prev.Size = cand.Size
		r.candidates[cand.ObjectKey] = prev
		return nil
	}
	r.candidates[cand.ObjectKey] = cand
	return nil
}

func (r *memRepo) DeleteOrphanCandidate(_ context.Context, objectKey string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.candidates, objectKey)
	return nil
}

func (r *memRepo) MarkOrphanCandidateRound(_ context.Context, objectKey string, round int, seenAt time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if c, exists := r.candidates[objectKey]; exists {
		c.Round = round
		c.LastSeenAt = seenAt
		r.candidates[objectKey] = c
	}
	return nil
}

func (r *memRepo) ListAllOrphanCandidates(_ context.Context, limit int) ([]Candidate, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Candidate, 0, len(r.candidates))
	for _, c := range r.candidates {
		out = append(out, c)
	}
	slices.SortFunc(out, func(a, b Candidate) int { return a.FirstSeenAt.Compare(b.FirstSeenAt) })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (r *memRepo) ListMaturedOrphanCandidates(_ context.Context, cutoff time.Time, limit int) ([]Candidate, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []Candidate
	for _, c := range r.candidates {
		if !c.FirstSeenAt.After(cutoff) {
			out = append(out, c)
		}
	}
	slices.SortFunc(out, func(a, b Candidate) int { return a.FirstSeenAt.Compare(b.FirstSeenAt) })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (r *memRepo) AppendOrphanGCLedger(_ context.Context, entry LedgerEntry) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ledger = append(r.ledger, entry)
	return nil
}

type memObjectStore struct {
	mu      sync.Mutex
	objects map[string]objectstore.ObjectInfo
	deleted []string
}

func newMemObjectStore(items ...objectstore.ObjectInfo) *memObjectStore {
	m := &memObjectStore{objects: map[string]objectstore.ObjectInfo{}}
	for _, item := range items {
		m.objects[item.Key] = item
	}
	return m
}

func (*memObjectStore) DriverName() string { return "memtest" }
func (*memObjectStore) PutObject(context.Context, objectstore.PutInput) (objectstore.ObjectInfo, error) {
	return objectstore.ObjectInfo{}, errors.New("not implemented")
}
func (*memObjectStore) GetObject(context.Context, objectstore.GetInput) (objectstore.GetOutput, error) {
	return objectstore.GetOutput{}, errors.New("not implemented")
}
func (m *memObjectStore) HeadObject(_ context.Context, key string) (objectstore.ObjectInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	info, ok := m.objects[key]
	if !ok {
		return objectstore.ObjectInfo{}, objectstore.ErrNotFound
	}
	return info, nil
}
func (m *memObjectStore) DeleteObject(_ context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.objects[key]; !ok {
		return objectstore.ErrNotFound
	}
	delete(m.objects, key)
	m.deleted = append(m.deleted, key)
	return nil
}
func (m *memObjectStore) ListPrefix(_ context.Context, prefix string, maxKeys int, _ string) (objectstore.ListOutput, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var list []objectstore.ObjectInfo
	for _, info := range m.objects {
		if prefix == "" || strings.HasPrefix(info.Key, prefix) {
			list = append(list, info)
		}
	}
	slices.SortFunc(list, func(a, b objectstore.ObjectInfo) int { return strings.Compare(a.Key, b.Key) })
	if maxKeys > 0 && len(list) > maxKeys {
		list = list[:maxKeys]
	}
	return objectstore.ListOutput{Objects: list}, nil
}
func (*memObjectStore) PresignPut(context.Context, objectstore.PresignInput) (objectstore.PresignGrant, error) {
	return objectstore.PresignGrant{}, errors.New("not implemented")
}
func (*memObjectStore) PresignGet(context.Context, objectstore.PresignInput) (objectstore.PresignGrant, error) {
	return objectstore.PresignGrant{}, errors.New("not implemented")
}
func (*memObjectStore) InitMultipart(context.Context, string, string) (objectstore.MultipartInit, error) {
	return objectstore.MultipartInit{}, errors.New("not implemented")
}
func (*memObjectStore) PresignUploadPart(context.Context, string, string, int32, time.Duration) (objectstore.PresignGrant, error) {
	return objectstore.PresignGrant{}, errors.New("not implemented")
}
func (*memObjectStore) CompleteMultipart(context.Context, string, string, []objectstore.CompletedPart) (objectstore.ObjectInfo, error) {
	return objectstore.ObjectInfo{}, errors.New("not implemented")
}
func (*memObjectStore) AbortMultipart(context.Context, string, string) error {
	return errors.New("not implemented")
}

func TestTwoRoundOrphanGCLifecycle(t *testing.T) {
	t0 := time.Date(2026, 12, 6, 3, 0, 0, 0, time.UTC)
	oldTime := t0.Add(-5 * time.Hour)
	youngTime := t0.Add(-30 * time.Minute)

	clk := &fixedClock{now: t0}
	repo := newMemRepo()
	repo.reservations = []string{media.Fingerprint("reserved-in-flight.png")}
	repo.multiparts = []string{media.Fingerprint("multipart-in-flight.mp4")}

	src := &fakeSource{}
	src.SetKeys("live-cover.jpg")

	objects := newMemObjectStore(
		objectstore.ObjectInfo{Key: "live-cover.jpg", Size: 100, LastModified: oldTime},
		objectstore.ObjectInfo{Key: "variants/live-cover.jpg/thumb.webp", Size: 40, LastModified: oldTime},
		objectstore.ObjectInfo{Key: "variants/live-cover.jpg/scrubbed.jpg", Size: 95, LastModified: oldTime},
		objectstore.ObjectInfo{Key: "reserved-in-flight.png", Size: 200, LastModified: oldTime},
		objectstore.ObjectInfo{Key: "multipart-in-flight.mp4", Size: 5000, LastModified: oldTime},
		objectstore.ObjectInfo{Key: "young-orphan.png", Size: 80, LastModified: youngTime},
		objectstore.ObjectInfo{Key: "rescued-orphan.png", Size: 150, LastModified: oldTime},
		objectstore.ObjectInfo{Key: "true-orphan.png", Size: 300, LastModified: oldTime},
	)
	cfg := &fakeRuntimeCfg{
		policy: Policy{
			Enabled:           true,
			DryRun:            false, // Even with dryRun=false, Round 1 MUST NEVER delete!
			GraceHours:        24,
			BatchLimit:        200,
			MinObjectAgeHours: 2,
		},
	}

	sweeper := Sweeper{
		Repo:       repo,
		Objects:    objects,
		Sources:    []media.Source{{ID: "test-domain", Reader: src}},
		RuntimeCfg: cfg,
		Clock:      clk,
	}

	// 1. Round 1 (T0): marks ONLY old unreferenced objects ("rescued-orphan.png", "true-orphan.png"); NEVER deletes!
	sum1, err := sweeper.Run(t.Context(), nil)
	if err != nil {
		t.Fatalf("round 1 failed: %v", err)
	}
	if sum1.Deleted != 0 || len(objects.deleted) != 0 {
		t.Fatalf("Round 1 MUST NEVER delete objects! summary=%+v deleted=%v", sum1, objects.deleted)
	}
	if sum1.MarkedCandidates != 2 {
		t.Fatalf("expected exactly 2 candidates marked in Round 1, got %+v (candidates=%v)", sum1, repo.candidates)
	}
	for _, protected := range []string{
		"live-cover.jpg",
		"variants/live-cover.jpg/thumb.webp",
		"variants/live-cover.jpg/scrubbed.jpg",
		"reserved-in-flight.png",
		"multipart-in-flight.mp4",
		"young-orphan.png",
	} {
		if _, suspect := repo.candidates[protected]; suspect {
			t.Fatalf("protected object %q was falsely marked as orphan candidate", protected)
		}
	}
	if repo.candidates["true-orphan.png"].Round != 1 || repo.candidates["rescued-orphan.png"].Round != 1 {
		t.Fatalf("expected round 1 candidates, got %+v", repo.candidates)
	}

	// 2. Object referenced before Round 2 ("rescued-orphan.png") is cleared and NOT deleted.
	src.SetKeys("live-cover.jpg", "rescued-orphan.png")
	clk.Advance(12 * time.Hour)
	sumRescue, err := sweeper.Run(t.Context(), nil)
	if err != nil {
		t.Fatalf("rescue pass failed: %v", err)
	}
	if sumRescue.Rescued != 1 || sumRescue.Deleted != 0 {
		t.Fatalf("expected 1 rescued and 0 deleted, got %+v", sumRescue)
	}
	if _, stillSuspect := repo.candidates["rescued-orphan.png"]; stillSuspect {
		t.Fatal("rescued-orphan.png should have been removed from orphan-asset-candidates")
	}

	// 3. Advance past graceHours (total +25h) with dryRun=true -> records dry_run_confirmed WITHOUT deleting!
	cfg.policy.DryRun = true
	clk.Advance(13 * time.Hour) // T0 + 25h > 24h graceHours
	sumDry, err := sweeper.Run(t.Context(), nil)
	if err != nil {
		t.Fatalf("dry-run round 2 failed: %v", err)
	}
	if sumDry.Deleted != 0 || len(objects.deleted) != 0 || sumDry.DryRunConfirmed != 1 {
		t.Fatalf("expected dryRun=true to confirm 1 without deleting, got summary=%+v deleted=%v", sumDry, objects.deleted)
	}
	if _, stillExists := objects.objects["true-orphan.png"]; !stillExists {
		t.Fatal("dryRun=true must NOT delete object from storage")
	}
	if len(repo.ledger) != 1 || repo.ledger[0].Action != ActionDryRun || repo.ledger[0].ObjectKey != "true-orphan.png" {
		t.Fatalf("expected dry_run_confirmed ledger entry, got %+v", repo.ledger)
	}

	// 4. Flip enabled=true, dryRun=false -> Round 2 deletes true-orphan.png, removes candidate, records deleted in ledger!
	cfg.policy.Enabled = true
	cfg.policy.DryRun = false
	sumLive, err := sweeper.Run(t.Context(), nil)
	if err != nil {
		t.Fatalf("live round 2 failed: %v", err)
	}
	if sumLive.Deleted != 1 {
		t.Fatalf("expected 1 deletion in live round 2, got %+v", sumLive)
	}
	if _, stillExists := objects.objects["true-orphan.png"]; stillExists {
		t.Fatal("expected true-orphan.png to be deleted from object storage")
	}
	if _, stillExists := objects.objects["rescued-orphan.png"]; !stillExists {
		t.Fatal("rescued-orphan.png must remain intact in object storage")
	}
	if _, stillCand := repo.candidates["true-orphan.png"]; stillCand {
		t.Fatal("deleted object must be removed from orphan-asset-candidates")
	}
	lastLedger := repo.ledger[len(repo.ledger)-1]
	if lastLedger.Action != ActionDeleted || lastLedger.ObjectKey != "true-orphan.png" || lastLedger.Round != 2 {
		t.Fatalf("expected deleted ledger record for true-orphan.png, got %+v", lastLedger)
	}
}

func TestOrphanGCFailsClosedOnReferenceScanError(t *testing.T) {
	t0 := time.Date(2026, 12, 6, 3, 0, 0, 0, time.UTC)
	clk := &fixedClock{now: t0}
	repo := newMemRepo()
	repo.candidates["mature-orphan.png"] = Candidate{
		ObjectKey:   "mature-orphan.png",
		Size:        128,
		Round:       1,
		FirstSeenAt: t0.Add(-48 * time.Hour),
		LastSeenAt:  t0.Add(-24 * time.Hour),
	}
	objects := newMemObjectStore(
		objectstore.ObjectInfo{Key: "mature-orphan.png", Size: 128, LastModified: t0.Add(-72 * time.Hour)},
	)
	brokenSrc := &fakeSource{err: errors.New("mongodb cursor timeout")}
	sweeper := Sweeper{
		Repo:    repo,
		Objects: objects,
		Sources: []media.Source{{ID: "broken", Reader: brokenSrc}},
		RuntimeCfg: &fakeRuntimeCfg{
			policy: Policy{Enabled: true, DryRun: false, GraceHours: 24, BatchLimit: 200, MinObjectAgeHours: 2},
		},
		Clock: clk,
	}

	if _, err := sweeper.Run(t.Context(), nil); err == nil {
		t.Fatal("expected error when asset-use source fails")
	}
	if len(objects.deleted) != 0 {
		t.Fatalf("fail-closed violation: deleted objects despite reference scan error: %v", objects.deleted)
	}
}

func TestOrphanGCNeverDeletesSystemBackupsAuditArchivesDataExportsOrTranscodedMedia(t *testing.T) {
	t0 := time.Date(2026, 12, 10, 3, 0, 0, 0, time.UTC)
	oldTime := t0.Add(-72 * time.Hour)
	inFlightTime := t0.Add(-6 * time.Hour) // < 24h derived-media safety grace window

	clk := &fixedClock{now: t0}
	repo := newMemRepo()
	// Even if a pre-upgrade candidate table mistakenly contained a live transcoded segment matured past graceHours,
	// Round 1 & Round 2 MUST rescue it via assets.uses@1 prefix matching rather than deleting it!
	repo.candidates["renditions/vid-legacy/main/720p/seg_0001.m4s"] = Candidate{
		ObjectKey:   "renditions/vid-legacy/main/720p/seg_0001.m4s",
		Size:        4096,
		Round:       1,
		FirstSeenAt: oldTime,
		LastSeenAt:  oldTime,
	}

	protectedAndLiveKeys := []string{
		"renditions/vid-legacy/main/720p/seg_0001.m4s",
		"renditions/vid-0194/main/master.m3u8",
		"renditions/vid-0194/main/1080p/seg_0000.ts",
		"sprites/vid-0194/main/timeline.vtt",
		"sprites/vid-0194/main/sheet_0.jpg",
		"covers/vid-0194/main/candidate_0.jpg",
		"backups/bkp-1765000000-abcd/backup-manifest.json",
		"audit-archives/2026/12/events-001.jsonl.zst",
		"data-exports/acc-01/export-99.zip",
		"_cas_blobs/deadbeef.blob",
	}
	inFlightTranscodeKey := "renditions/vid-inflight/main/720p/seg_0000.m4s"
	orphanedDerivedKeys := []string{
		"renditions/vid-deleted/main/1080p/seg_0001.m4s",
		"sprites/vid-deleted/main/sheet_0.jpg",
		"covers/vid-deleted/main/candidate_0.jpg",
	}

	items := make([]objectstore.ObjectInfo, 0, len(protectedAndLiveKeys)+len(orphanedDerivedKeys)+3)
	for _, k := range protectedAndLiveKeys {
		items = append(items, objectstore.ObjectInfo{Key: k, Size: 2048, LastModified: oldTime})
	}
	items = append(items, objectstore.ObjectInfo{Key: inFlightTranscodeKey, Size: 2048, LastModified: inFlightTime})
	for _, k := range orphanedDerivedKeys {
		items = append(items, objectstore.ObjectInfo{Key: k, Size: 4096, LastModified: oldTime})
	}
	items = append(items,
		objectstore.ObjectInfo{Key: "avatar/acc-live/current.webp", Size: 512, LastModified: oldTime},
		objectstore.ObjectInfo{Key: "avatar/acc-abandoned/stale-upload.webp", Size: 768, LastModified: oldTime},
	)

	objects := newMemObjectStore(items...)
	profileSrc := &fakeSource{}
	profileSrc.SetKeys("avatar/acc-live/current.webp")

	// Live transcode contributor emits directory-prefix fingerprints matching video/transcode/internal/store/asset_uses.go.
	transcodeSrc := &fakeSource{}
	transcodeSrc.SetKeys(
		"renditions/vid-legacy/",
		"renditions/vid-0194/",
		"sprites/vid-0194/",
		"covers/vid-0194/",
	)

	sweeper := Sweeper{
		Repo:    repo,
		Objects: objects,
		Sources: []media.Source{
			{ID: "profiles", Reader: profileSrc},
			{ID: "transcode", Reader: transcodeSrc},
		},
		RuntimeCfg: &fakeRuntimeCfg{
			policy: Policy{
				Enabled:           true,
				DryRun:            false,
				GraceHours:        24,
				BatchLimit:        200,
				MinObjectAgeHours: 2,
			},
		},
		Clock: clk,
	}

	// Pass 1: marks ONLY genuine unreferenced old objects (1 stale avatar + 3 >24h orphaned vid-deleted derived objects),
	// rescues pre-existing live candidate, and leaves <24h in-flight transcode segments untouched!
	sum1, err := sweeper.Run(t.Context(), nil)
	if err != nil {
		t.Fatalf("pass 1 failed: %v", err)
	}
	if sum1.Deleted != 0 || len(objects.deleted) != 0 {
		t.Fatalf("pass 1 must not delete anything: summary=%+v deleted=%v", sum1, objects.deleted)
	}
	if sum1.MarkedCandidates != 4 {
		t.Fatalf("expected 4 genuine orphans marked (1 stale upload + 3 orphaned vid-deleted objects), got %d (candidates=%+v)", sum1.MarkedCandidates, repo.candidates)
	}
	for _, pk := range protectedAndLiveKeys {
		if _, exists := repo.candidates[pk]; exists {
			t.Fatalf("protected/live key %q must never remain in orphan candidates", pk)
		}
	}
	if _, exists := repo.candidates[inFlightTranscodeKey]; exists {
		t.Fatalf("in-flight (<24h) transcode key %q must not be marked as orphan candidate", inFlightTranscodeKey)
	}

	// Advance past 24h grace window and run Pass 2 with DryRun=false:
	// ONLY the 4 genuine unreferenced old orphans are deleted; all system archives, live HLS/DASH renditions,
	// and live avatars survive 100%!
	clk.Advance(26 * time.Hour)
	sum2, err := sweeper.Run(t.Context(), nil)
	if err != nil {
		t.Fatalf("pass 2 failed: %v", err)
	}
	wantDeleted := append(slices.Clone(orphanedDerivedKeys), "avatar/acc-abandoned/stale-upload.webp")
	slices.Sort(wantDeleted)
	gotDeleted := slices.Clone(objects.deleted)
	slices.Sort(gotDeleted)
	if sum2.Deleted != 4 || !slices.Equal(gotDeleted, wantDeleted) {
		t.Fatalf("expected orphaned renditions/sprites/covers + stale upload deleted, got summary=%+v deleted=%v want=%v", sum2, gotDeleted, wantDeleted)
	}
	for _, pk := range protectedAndLiveKeys {
		if _, ok := objects.objects[pk]; !ok {
			t.Fatalf("CRITICAL DATA LOSS: protected or live transcoded object %q was deleted by orphan_gc!", pk)
		}
	}
	if _, ok := objects.objects["avatar/acc-live/current.webp"]; !ok {
		t.Fatal("live referenced avatar was deleted")
	}
}
