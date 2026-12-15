package issue_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/quota"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/internal/issue"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/internal/locales"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

type mutableClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *mutableClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *mutableClock) Set(t time.Time) {
	c.mu.Lock()
	c.now = t
	c.mu.Unlock()
}

type stubDirectory struct {
	byID  map[string]api.AccountSummary
	byUID map[int64]api.AccountSummary
}

func newStubDirectory(accounts ...api.AccountSummary) *stubDirectory {
	d := &stubDirectory{
		byID:  make(map[string]api.AccountSummary, len(accounts)),
		byUID: make(map[int64]api.AccountSummary, len(accounts)),
	}
	for _, a := range accounts {
		if a.AccountID != "" {
			d.byID[a.AccountID] = a
		}
		if a.UID > 0 {
			d.byUID[a.UID] = a
		}
	}
	return d
}

func (d *stubDirectory) ByAccountID(_ context.Context, accountID string) (api.AccountSummary, bool, error) {
	a, ok := d.byID[accountID]
	return a, ok, nil
}

func (d *stubDirectory) ByUID(_ context.Context, uid int64) (api.AccountSummary, bool, error) {
	a, ok := d.byUID[uid]
	return a, ok, nil
}

type stubEntitlements struct {
	vips map[string]bool
}

func (e *stubEntitlements) CheckWorkAccess(context.Context, entitlement.WorkAccessRequest) (entitlement.WorkAccessDecision, error) {
	return entitlement.WorkAccessDecision{Allowed: true}, nil
}

func (e *stubEntitlements) GetPlaybackPolicy(_ context.Context, viewerAccountID, _, _ string) (entitlement.PlaybackPolicy, error) {
	return entitlement.PlaybackPolicy{IsVIP: e.vips[viewerAccountID]}, nil
}

type statefulObjectStore struct {
	mu                  sync.Mutex
	objects             map[string][]byte
	omitCompleteSize    bool
	deletedKeys         []string
	lastPresignedMaxLen int64
}

func newStatefulObjectStore() *statefulObjectStore {
	return &statefulObjectStore{objects: make(map[string][]byte)}
}

func (*statefulObjectStore) DriverName() string { return "mem-stateful" }

func (s *statefulObjectStore) PutObject(_ context.Context, in objectstore.PutInput) (objectstore.ObjectInfo, error) {
	data, err := io.ReadAll(in.Body)
	if err != nil {
		return objectstore.ObjectInfo{}, err
	}
	s.mu.Lock()
	s.objects[in.Key] = data
	s.mu.Unlock()
	return objectstore.ObjectInfo{Key: in.Key, Size: int64(len(data)), ETag: "etag-put"}, nil
}

func (s *statefulObjectStore) GetObject(_ context.Context, in objectstore.GetInput) (objectstore.GetOutput, error) {
	s.mu.Lock()
	data, ok := s.objects[in.Key]
	s.mu.Unlock()
	if !ok {
		return objectstore.GetOutput{}, objectstore.ErrNotFound
	}
	return objectstore.GetOutput{
		Body:          io.NopCloser(bytes.NewReader(data)),
		ContentLength: int64(len(data)),
		Info:          objectstore.ObjectInfo{Key: in.Key, Size: int64(len(data)), ETag: "etag-get"},
	}, nil
}

func (s *statefulObjectStore) HeadObject(_ context.Context, key string) (objectstore.ObjectInfo, error) {
	s.mu.Lock()
	data, ok := s.objects[key]
	s.mu.Unlock()
	if !ok {
		return objectstore.ObjectInfo{}, objectstore.ErrNotFound
	}
	return objectstore.ObjectInfo{Key: key, Size: int64(len(data)), ETag: "etag-head"}, nil
}

func (s *statefulObjectStore) DeleteObject(_ context.Context, key string) error {
	s.mu.Lock()
	delete(s.objects, key)
	s.deletedKeys = append(s.deletedKeys, key)
	s.mu.Unlock()
	return nil
}

func (s *statefulObjectStore) hasObject(key string) bool {
	s.mu.Lock()
	_, ok := s.objects[key]
	s.mu.Unlock()
	return ok
}

func (*statefulObjectStore) ListPrefix(context.Context, string, int, string) (objectstore.ListOutput, error) {
	return objectstore.ListOutput{}, nil
}

func (s *statefulObjectStore) PresignPut(_ context.Context, in objectstore.PresignInput) (objectstore.PresignGrant, error) {
	s.mu.Lock()
	s.lastPresignedMaxLen = in.MaxBytes
	s.mu.Unlock()
	return objectstore.PresignGrant{
		URL:       "https://storage.invalid/put/" + in.Key,
		Method:    "PUT",
		ExpiresAt: time.Now().UTC().Add(10 * time.Minute),
	}, nil
}

func (*statefulObjectStore) PresignGet(context.Context, objectstore.PresignInput) (objectstore.PresignGrant, error) {
	return objectstore.PresignGrant{}, nil
}

func (*statefulObjectStore) InitMultipart(_ context.Context, key, _ string) (objectstore.MultipartInit, error) {
	return objectstore.MultipartInit{UploadID: "mp-" + key}, nil
}

func (*statefulObjectStore) PresignUploadPart(context.Context, string, string, int32, time.Duration) (objectstore.PresignGrant, error) {
	return objectstore.PresignGrant{URL: "https://storage.invalid/part", Method: "PUT"}, nil
}

func (s *statefulObjectStore) CompleteMultipart(_ context.Context, key, _ string, _ []objectstore.CompletedPart) (objectstore.ObjectInfo, error) {
	s.mu.Lock()
	data, ok := s.objects[key]
	omit := s.omitCompleteSize
	s.mu.Unlock()
	if !ok {
		return objectstore.ObjectInfo{}, objectstore.ErrNotFound
	}
	var reportedSize int64
	if !omit {
		reportedSize = int64(len(data))
	}
	return objectstore.ObjectInfo{Key: key, ETag: "etag-mp", Size: reportedSize}, nil
}

func (*statefulObjectStore) AbortMultipart(context.Context, string, string) error { return nil }

type noopEnqueuer struct{}

func (noopEnqueuer) Enqueue(context.Context, jobs.Request) (string, error) { return "job-ok", nil }
func (noopEnqueuer) CancelByDedupe(context.Context, string) error          { return nil }
func (noopEnqueuer) GetStatus(context.Context, string) (jobs.Record, bool, error) {
	return jobs.Record{}, false, nil
}

func TestLocaleCatalogValidatesCleanly(t *testing.T) {
	keys, err := locales.Catalog().Validate()
	if err != nil {
		t.Fatalf("locales.Catalog().Validate(): %v", err)
	}
	if len(keys) < 2 {
		t.Fatalf("expected at least 2 locale keys, got %v", keys)
	}
}

func TestRealUserTierResolutionEnforcesMaxFileBytesWithoutHardcodedAdmin(t *testing.T) {
	ds := datastoretest.NewStore(t, "domains.assets", store.Schema())
	objs := newStatefulObjectStore()
	dir := newStubDirectory(
		api.AccountSummary{AccountID: "acc-member", UID: 101, Roles: []string{"member"}},
		api.AccountSummary{AccountID: "acc-creator", UID: 102, Roles: []string{"creator"}},
		api.AccountSummary{AccountID: "acc-vip", UID: 103, Roles: nil},
		api.AccountSummary{AccountID: "acc-admin", UID: 104, Roles: []string{"super_admin"}},
	)
	ent := &stubEntitlements{vips: map[string]bool{"acc-vip": true}}
	tier := api.TierResolver{Accounts: dir, Entitlements: ent}
	st := store.New(ds).WithDirectUploadVerifier(objs, nil, tier)
	clk := &mutableClock{now: time.Date(2026, 5, 10, 12, 0, 0, 0, time.UTC)}

	purposeSvc := issue.PurposeUploads{
		Clock:   clk,
		Objects: objs,
		Journal: st,
		Tier:    tier,
	}
	imagesSvc := issue.Images{
		Clock:   clk,
		Objects: objs,
		Journal: st,
		Tier:    tier,
	}
	streamsSvc := issue.Streams{
		Clock:   clk,
		Objects: objs,
		Journal: st,
		Tier:    tier,
	}

	// 1. Default / member user gets 10 MiB avatar limit, NOT 50 MiB admin limit.
	zhCtx := transport.WithAcceptedLocales(t.Context(), []string{"zh-Hans"})
	if _, err := purposeSvc.SignDirectUpload(zhCtx, "acc-unknown", "avatar", "image/png", 12*quota.MiB); !errors.Is(err, api.ErrQuotaExceeded) {
		t.Fatalf("expected unknown/member caller >10 MiB avatar to fail with ErrQuotaExceeded, got %v", err)
	} else {
		if fault.Classify(err) != fault.Rejected {
			t.Fatalf("expected fault.Rejected for quota error, got %v", fault.Classify(err))
		}
		if !strings.Contains(err.Error(), "当前账号等级") {
			t.Fatalf("expected zh-Hans localized error message, got %q", err.Error())
		}
	}

	// Verify Images.AvatarUpload presigns with 10 MiB for member UID 101 vs 50 MiB for admin UID 104.
	if _, _, err := imagesSvc.AvatarUpload(t.Context(), 101); err != nil {
		t.Fatalf("member AvatarUpload: %v", err)
	}
	if objs.lastPresignedMaxLen != 10*quota.MiB {
		t.Fatalf("member AvatarUpload presigned maxBytes = %d, want %d", objs.lastPresignedMaxLen, 10*quota.MiB)
	}
	if _, _, err := imagesSvc.AvatarUpload(t.Context(), 104); err != nil {
		t.Fatalf("admin AvatarUpload: %v", err)
	}
	if objs.lastPresignedMaxLen != 50*quota.MiB {
		t.Fatalf("admin AvatarUpload presigned maxBytes = %d, want %d", objs.lastPresignedMaxLen, 50*quota.MiB)
	}

	// 2. Creator gets 15 MiB avatar limit.
	if _, err := purposeSvc.SignDirectUpload(t.Context(), "acc-creator", "avatar", "image/png", 14*quota.MiB); err != nil {
		t.Fatalf("creator 14 MiB avatar failed: %v", err)
	}
	if _, err := purposeSvc.SignDirectUpload(t.Context(), "acc-creator", "avatar", "image/png", 18*quota.MiB); !errors.Is(err, api.ErrQuotaExceeded) {
		t.Fatalf("expected creator 18 MiB avatar to exceed 15 MiB limit, got %v", err)
	}

	// 3. VIP via commerce.entitlements gets 20 MiB avatar limit.
	if _, err := purposeSvc.SignDirectUpload(t.Context(), "acc-vip", "avatar", "image/png", 19*quota.MiB); err != nil {
		t.Fatalf("vip 19 MiB avatar failed: %v", err)
	}
	if _, err := purposeSvc.SignDirectUpload(t.Context(), "acc-vip", "avatar", "image/png", 25*quota.MiB); !errors.Is(err, api.ErrQuotaExceeded) {
		t.Fatalf("expected vip 25 MiB avatar to exceed 20 MiB limit, got %v", err)
	}

	// 4. Admin gets 50 MiB avatar limit and 64 GiB video-stream limit (while member is capped at 2 GiB video-stream).
	if _, err := purposeSvc.SignDirectUpload(t.Context(), "acc-admin", "avatar", "image/png", 45*quota.MiB); err != nil {
		t.Fatalf("admin 45 MiB avatar failed: %v", err)
	}
	threeGiB := 3 * quota.GiB
	if _, err := streamsSvc.ReserveFor(t.Context(), 101, issue.Request{ByteCount: &threeGiB}); !errors.Is(err, api.ErrQuotaExceeded) {
		t.Fatalf("expected member 3 GiB stream to fail 2 GiB tier cap, got %v", err)
	}
	if _, err := streamsSvc.ReserveFor(t.Context(), 104, issue.Request{ByteCount: &threeGiB}); err != nil {
		t.Fatalf("expected admin 3 GiB stream to succeed, got %v", err)
	}
}

func TestDailyQuotaBytesEnforcedPerAccountPerUTCDayAndReleasedOnAbort(t *testing.T) {
	ds := datastoretest.NewStore(t, "domains.assets", store.Schema())
	objs := newStatefulObjectStore()
	dir := newStubDirectory(
		api.AccountSummary{AccountID: "acc-daily", UID: 202, Roles: []string{"member"}},
	)
	tier := api.TierResolver{Accounts: dir}
	customPolicy := func() quota.UploadPolicy {
		pol := quota.DefaultUploadPolicy()
		rule := pol.Purposes["moment-image"]
		rule.MaxFileBytes = 20 * quota.MiB
		rule.DailyQuotaBytes = 30 * quota.MiB
		pol.Purposes["moment-image"] = rule
		return pol
	}
	st := store.New(ds).WithDirectUploadVerifier(objs, customPolicy, tier)
	clk := &mutableClock{now: time.Date(2026, 6, 15, 23, 50, 0, 0, time.UTC)}

	purposeSvc := issue.PurposeUploads{
		Clock:        clk,
		Objects:      objs,
		Journal:      st,
		UploadPolicy: customPolicy,
		Tier:         tier,
	}
	mpSvc := issue.MultipartService{
		Clock:        clk,
		Store:        st,
		Objects:      objs,
		UploadPolicy: customPolicy,
		Tier:         tier,
	}

	// 15 MiB via UUID + 12 MiB via numeric UID alias = 27 MiB / 30 MiB used today.
	if _, err := purposeSvc.SignDirectUpload(t.Context(), "acc-daily", "moment-image", "image/jpeg", 15*quota.MiB); err != nil {
		t.Fatalf("first upload (15 MiB): %v", err)
	}
	if _, err := purposeSvc.SignDirectUpload(t.Context(), strconv.FormatInt(202, 10), "moment-image", "image/jpeg", 12*quota.MiB); err != nil {
		t.Fatalf("second upload via numeric UID alias (12 MiB): %v", err)
	}

	// 5 MiB more on the same UTC day (total 32 MiB > 30 MiB) must fail with localized ErrDailyQuotaExceeded.
	zhCtx := transport.WithAcceptedLocales(t.Context(), []string{"zh-Hans"})
	_, err := purposeSvc.SignDirectUpload(zhCtx, "acc-daily", "moment-image", "image/jpeg", 5*quota.MiB)
	if !errors.Is(err, api.ErrDailyQuotaExceeded) || !errors.Is(err, api.ErrQuotaExceeded) {
		t.Fatalf("expected ErrDailyQuotaExceeded wrapping ErrQuotaExceeded, got %v", err)
	}
	if !strings.Contains(err.Error(), "今日（UTC）上传流量配额已用尽") {
		t.Fatalf("expected localized daily quota exhaustion message, got %q", err.Error())
	}

	// Crossing UTC midnight resets the daily budget cleanly.
	clk.Set(time.Date(2026, 6, 16, 0, 0, 2, 0, time.UTC))
	sess, err := mpSvc.InitMultipart(t.Context(), "acc-daily", "moment-image", "image/jpeg", 20*quota.MiB)
	if err != nil {
		t.Fatalf("InitMultipart (20 MiB) on next UTC day failed: %v", err)
	}
	// While 20 MiB session is open, another 15 MiB exceeds 30 MiB.
	if _, err := purposeSvc.SignDirectUpload(t.Context(), "acc-daily", "moment-image", "image/jpeg", 15*quota.MiB); !errors.Is(err, api.ErrDailyQuotaExceeded) {
		t.Fatalf("expected open 20 MiB multipart session to count against 30 MiB daily quota, got %v", err)
	}
	// Aborting the multipart session frees its 20 MiB reservation.
	if err := mpSvc.AbortMultipart(t.Context(), "acc-daily", sess.UploadID); err != nil {
		t.Fatalf("AbortMultipart: %v", err)
	}
	if _, err := purposeSvc.SignDirectUpload(t.Context(), "acc-daily", "moment-image", "image/jpeg", 15*quota.MiB); err != nil {
		t.Fatalf("expected 15 MiB upload to succeed after aborting 20 MiB session, got %v", err)
	}
}

func TestPostUploadSizeVerificationDeletesOversizedMultipartAndDirectObjects(t *testing.T) {
	ds := datastoretest.NewStore(t, "domains.assets", store.Schema())
	objs := newStatefulObjectStore()
	// Simulate S3 CompleteMultipartUpload XML omitting Content-Length so HeadObject stat is required.
	objs.omitCompleteSize = true
	st := store.New(ds).WithDirectUploadVerifier(objs, nil, api.TierResolver{})
	clk := &mutableClock{now: time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC)}

	mpSvc := issue.MultipartService{
		Clock:   clk,
		Store:   st,
		Objects: objs,
	}
	purposeSvc := issue.PurposeUploads{
		Clock:    clk,
		Objects:  objs,
		Journal:  st,
		Enqueuer: noopEnqueuer{},
	}

	// 1. Multipart upload declares 4 KiB, but actual assembled object in S3 is 16 KiB.
	sess, err := mpSvc.InitMultipart(t.Context(), "u-cheater", "photo-original", "image/jpeg", 4096)
	if err != nil {
		t.Fatalf("InitMultipart: %v", err)
	}
	if _, err := objs.PutObject(t.Context(), objectstore.PutInput{
		Key:  sess.AssetKey,
		Body: bytes.NewReader(bytes.Repeat([]byte("x"), 16384)),
		Size: 16384,
	}); err != nil {
		t.Fatalf("stage oversized multipart object: %v", err)
	}

	_, err = mpSvc.CompleteMultipart(t.Context(), "u-cheater", sess.UploadID, []api.CompletedPartInput{{PartNumber: 1, ETag: "e1"}})
	if !errors.Is(err, api.ErrQuotaExceeded) {
		t.Fatalf("expected CompleteMultipart to reject oversized S3 object with ErrQuotaExceeded, got %v", err)
	}
	if objs.hasObject(sess.AssetKey) {
		t.Fatalf("oversized multipart object %q was NOT deleted from objectstore", sess.AssetKey)
	}
	rec, found, err := st.FindMultipartSession(t.Context(), sess.UploadID)
	if err != nil || !found || rec.Status != "aborted" {
		t.Fatalf("expected oversized multipart session status=aborted, got found=%v rec=%+v err=%v", found, rec, err)
	}

	// 2. Direct upload declares 2 KiB, malicious client uploads 8 KiB directly to S3, then confirms via Attach.
	grant, err := purposeSvc.SignDirectUpload(t.Context(), "u-cheater", "avatar", "image/png", 2048)
	if err != nil {
		t.Fatalf("SignDirectUpload: %v", err)
	}
	if _, err := objs.PutObject(t.Context(), objectstore.PutInput{
		Key:  grant.AssetKey,
		Body: bytes.NewReader(bytes.Repeat([]byte("y"), 8192)),
		Size: 8192,
	}); err != nil {
		t.Fatalf("stage oversized direct object: %v", err)
	}
	if err := st.Attach(t.Context(), "u-cheater", "avatar", "profile/u-cheater", "avatar", grant.AssetKey); !errors.Is(err, api.ErrQuotaExceeded) {
		t.Fatalf("expected Attach to reject oversized direct upload with ErrQuotaExceeded, got %v", err)
	}
	if objs.hasObject(grant.AssetKey) {
		t.Fatalf("oversized direct upload %q was NOT deleted from objectstore on Attach", grant.AssetKey)
	}

	// 3. Direct upload oversized object caught on EnqueueImageProcess / ConfirmDirectUpload.
	grant2, err := purposeSvc.SignDirectUpload(t.Context(), "u-cheater", "illustration-image", "image/png", 1024)
	if err != nil {
		t.Fatalf("SignDirectUpload 2: %v", err)
	}
	if _, err := objs.PutObject(t.Context(), objectstore.PutInput{
		Key:  grant2.AssetKey,
		Body: bytes.NewReader(bytes.Repeat([]byte("z"), 4096)),
		Size: 4096,
	}); err != nil {
		t.Fatalf("stage oversized direct object 2: %v", err)
	}
	if _, err := purposeSvc.EnqueueImageProcess(t.Context(), api.ImageProcessEnqueueInput{
		AssetKey: grant2.AssetKey,
		Owner:    "u-cheater",
		Purpose:  "illustration-image",
	}); !errors.Is(err, api.ErrQuotaExceeded) {
		t.Fatalf("expected EnqueueImageProcess to reject oversized direct upload, got %v", err)
	}
	if objs.hasObject(grant2.AssetKey) {
		t.Fatalf("oversized direct upload %q was NOT deleted from objectstore on EnqueueImageProcess", grant2.AssetKey)
	}
}
