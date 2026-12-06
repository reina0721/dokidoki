package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/internal/fingerprint"
)

type testClock struct{ now time.Time }

func (c testClock) Now() time.Time { return c.now }

type testGuard struct{ p access.Principal }

func (g testGuard) Optional(next func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, &g.p) }
}
func (g testGuard) RequireSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.p) }
}
func (g testGuard) RequireActiveSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.p) }
}
func (g testGuard) RequirePermission(_ string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.p) }
}

type testResponder struct{}

func (testResponder) OK(w http.ResponseWriter, _ *http.Request, data any, meta ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	var m *transport.Meta
	if len(meta) > 0 {
		m = meta[0]
	}
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data, Meta: m})
}
func (testResponder) Created(w http.ResponseWriter, _ *http.Request, data any, _ ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data})
}
func (testResponder) NoContent(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}
func (testResponder) Error(w http.ResponseWriter, _ *http.Request, spec transport.ErrorSpec) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(spec.Status)
	_ = json.NewEncoder(w).Encode(transport.ErrorEnvelope{Error: transport.ErrorBody{Code: spec.Code, Message: spec.Message}})
}
func (testResponder) Decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return false
	}
	return true
}

type testMux struct{ mux *http.ServeMux }

func (m *testMux) AddRoute(rt transport.Route) error {
	m.mux.Handle(rt.Method+" "+rt.Path, rt.Handle)
	return nil
}

type testAudit struct{ events []audit.Event }

func (a *testAudit) Record(_ context.Context, ev audit.Event) error {
	a.events = append(a.events, ev)
	return nil
}

type testVideoResolver struct {
	videos map[string]ResolvedVideo
}

func (r *testVideoResolver) Resolve(_ context.Context, ref string) (ResolvedVideo, bool, error) {
	v, ok := r.videos[ref]
	return v, ok, nil
}

type testVideoStudio struct {
	replacedUUID  string
	replacedParts []api.PartSource
	batchUUIDs    []string
	batchPatch    api.BatchVideoPatch
}

func (v *testVideoStudio) ReplaceStreamSource(_ context.Context, videoUUID string, parts []api.PartSource, _ int64) (int64, error) {
	v.replacedUUID = videoUUID
	v.replacedParts = parts
	return 42, nil
}

func (v *testVideoStudio) BatchUpdate(_ context.Context, _ string, videoUUIDs []string, patch api.BatchVideoPatch, _ int64) (int, error) {
	v.batchUUIDs = videoUUIDs
	v.batchPatch = patch
	return len(videoUUIDs), nil
}

type testUploadSigner struct{ lastPurpose string }

func (u *testUploadSigner) SignDirectUpload(_ context.Context, _, purpose, _ string, _ int64) (DirectUploadGrant, error) {
	u.lastPurpose = purpose
	return DirectUploadGrant{
		AssetKey:  "watermarks/wm-1.png",
		UploadURL: "https://uploads.example/wm-1.png",
		Method:    "PUT",
		ExpiresAt: time.Date(2026, 12, 7, 13, 0, 0, 0, time.UTC).UnixMilli(),
	}, nil
}

type testObjectSigner struct{ objectstore.Store }

func (testObjectSigner) PresignGet(_ context.Context, in objectstore.PresignInput) (objectstore.PresignGrant, error) {
	return objectstore.PresignGrant{
		URL:       "https://cdn.example/signed/" + in.Key,
		Method:    "GET",
		ExpiresAt: time.Date(2026, 12, 7, 13, 0, 0, 0, time.UTC),
	}, nil
}

type testEnqueuer struct{ requests []jobs.Request }

func (e *testEnqueuer) Enqueue(_ context.Context, req jobs.Request) (string, error) {
	e.requests = append(e.requests, req)
	return fmt.Sprintf("job-%d", len(e.requests)), nil
}
func (e *testEnqueuer) CancelByDedupe(context.Context, string) error              { return nil }
func (e *testEnqueuer) GetStatus(context.Context, string) (jobs.Record, bool, error) { return jobs.Record{}, false, nil }

type testRuntimeCfg struct{ raw []byte }

func (c testRuntimeCfg) GetRaw(context.Context, string) ([]byte, int64, bool, error) {
	return c.raw, 1, len(c.raw) > 0, nil
}

// memStore is an in-memory api.Store used to test all 11 studio HTTP endpoints end-to-end.
type memStore struct {
	seq          int
	drafts       map[string]api.Draft
	versions     map[string][]api.DraftVersion
	schedules    map[string]api.Schedule
	replacements map[string]api.SourceReplacement
	experiments  map[string]api.CoverExperiment
	watermarks   map[string]api.WatermarkTemplate
	interactions map[string]api.InteractionItem
	blockedWords map[string]api.BlockedWordsConfig
	dailyMetrics map[string]api.DailyMetric
	funnels      map[string]api.WorkFunnel
	audience     map[string]api.AudienceProfileDay
	exports      map[string]api.ReportExport
	copyrights   map[string]api.CopyrightDeclaration
	fingerprints map[string]api.FingerprintRecord
	alerts       []api.CollisionAlert
	claims       map[string]api.DMCAClaim
}

func newMemStore() *memStore {
	return &memStore{
		drafts:       map[string]api.Draft{},
		versions:     map[string][]api.DraftVersion{},
		schedules:    map[string]api.Schedule{},
		replacements: map[string]api.SourceReplacement{},
		experiments:  map[string]api.CoverExperiment{},
		watermarks:   map[string]api.WatermarkTemplate{},
		interactions: map[string]api.InteractionItem{},
		blockedWords: map[string]api.BlockedWordsConfig{},
		dailyMetrics: map[string]api.DailyMetric{},
		funnels:      map[string]api.WorkFunnel{},
		audience:     map[string]api.AudienceProfileDay{},
		exports:      map[string]api.ReportExport{},
		copyrights:   map[string]api.CopyrightDeclaration{},
		fingerprints: map[string]api.FingerprintRecord{},
		claims:       map[string]api.DMCAClaim{},
	}
}

func (m *memStore) nextID(prefix string) string {
	m.seq++
	return fmt.Sprintf("%s-%d", prefix, m.seq)
}

func (m *memStore) CreateDraft(_ context.Context, in api.SaveDraftInput) (api.Draft, error) {
	id := m.nextID("draft")
	d := api.Draft{
		DraftID: id, AuthorAccountID: in.AuthorAccountID, AuthorUID: in.AuthorUID,
		Kind: in.Kind, Title: in.Title, Summary: in.Summary, Body: in.Body,
		Tags: slices.Clone(in.Tags), Visibility: "public", Status: api.DraftStatusDraft,
		CurrentVersion: 1, CreatedAt: in.Now, UpdatedAt: in.Now,
	}
	m.drafts[id] = d
	m.versions[id] = []api.DraftVersion{{
		VersionID: m.nextID("ver"), DraftID: id, AuthorAccountID: in.AuthorAccountID,
		VersionNumber: 1, Title: d.Title, Body: d.Body, ChangeNote: in.ChangeNote, CreatedAt: in.Now,
	}}
	return d, nil
}
func (m *memStore) UpdateDraft(_ context.Context, in api.SaveDraftInput) (api.Draft, error) {
	d, ok := m.drafts[in.DraftID]
	if !ok {
		return api.Draft{}, api.ErrNotFound
	}
	if d.AuthorAccountID != in.AuthorAccountID {
		return api.Draft{}, api.ErrForbidden
	}
	d.CurrentVersion++
	d.Title = in.Title
	d.Body = in.Body
	d.UpdatedAt = in.Now
	m.drafts[d.DraftID] = d
	m.versions[d.DraftID] = append(m.versions[d.DraftID], api.DraftVersion{
		VersionID: m.nextID("ver"), DraftID: d.DraftID, AuthorAccountID: d.AuthorAccountID,
		VersionNumber: d.CurrentVersion, Title: d.Title, Body: d.Body, ChangeNote: in.ChangeNote, CreatedAt: in.Now,
	})
	if in.MaxVersions > 0 && len(m.versions[d.DraftID]) > in.MaxVersions {
		m.versions[d.DraftID] = m.versions[d.DraftID][len(m.versions[d.DraftID])-in.MaxVersions:]
	}
	return d, nil
}
func (m *memStore) GetDraft(_ context.Context, id, author string) (api.Draft, error) {
	d, ok := m.drafts[id]
	if !ok {
		return api.Draft{}, api.ErrNotFound
	}
	if d.AuthorAccountID != author {
		return api.Draft{}, api.ErrForbidden
	}
	return d, nil
}
func (m *memStore) ListDrafts(_ context.Context, author, kind, _ string, _, _ int) ([]api.Draft, int64, error) {
	var out []api.Draft
	for _, d := range m.drafts {
		if d.AuthorAccountID == author && (kind == "" || kind == "all" || d.Kind == kind) {
			out = append(out, d)
		}
	}
	return out, int64(len(out)), nil
}
func (m *memStore) DeleteDraft(_ context.Context, id, author string) error {
	d, ok := m.drafts[id]
	if !ok {
		return api.ErrNotFound
	}
	if d.AuthorAccountID != author {
		return api.ErrForbidden
	}
	delete(m.drafts, id)
	delete(m.versions, id)
	return nil
}
func (m *memStore) ListDraftVersions(_ context.Context, id, author string, _, _ int) ([]api.DraftVersion, int64, error) {
	if _, err := m.GetDraft(context.Background(), id, author); err != nil {
		return nil, 0, err
	}
	vs := slices.Clone(m.versions[id])
	slices.Reverse(vs)
	return vs, int64(len(vs)), nil
}
func (m *memStore) RollbackDraft(_ context.Context, id, author string, targetVersion, maxVersions int, now int64) (api.Draft, error) {
	d, err := m.GetDraft(context.Background(), id, author)
	if err != nil {
		return api.Draft{}, err
	}
	var snap *api.DraftVersion
	for i := range m.versions[id] {
		if m.versions[id][i].VersionNumber == targetVersion {
			snap = &m.versions[id][i]
			break
		}
	}
	if snap == nil {
		return api.Draft{}, api.ErrNotFound
	}
	d.CurrentVersion++
	d.Title = snap.Title
	d.Body = snap.Body
	d.UpdatedAt = now
	m.drafts[id] = d
	m.versions[id] = append(m.versions[id], api.DraftVersion{
		VersionID: m.nextID("ver"), DraftID: id, AuthorAccountID: author,
		VersionNumber: d.CurrentVersion, Title: d.Title, Body: d.Body, RestoredFromVersion: targetVersion, CreatedAt: now,
	})
	if maxVersions > 0 && len(m.versions[id]) > maxVersions {
		m.versions[id] = m.versions[id][len(m.versions[id])-maxVersions:]
	}
	return d, nil
}
func (m *memStore) MarkDraftPublished(_ context.Context, id, _ string, now int64) error {
	if d, ok := m.drafts[id]; ok {
		d.Status = api.DraftStatusPublished
		d.UpdatedAt = now
		m.drafts[id] = d
	}
	return nil
}

func (m *memStore) CreateSchedule(_ context.Context, in api.CreateScheduleInput) (api.Schedule, error) {
	id := m.nextID("sched")
	s := api.Schedule{
		ScheduleID: id, AuthorAccountID: in.AuthorAccountID, AuthorUID: in.AuthorUID,
		Kind: in.Kind, TargetID: in.TargetID, DraftID: in.DraftID, Title: in.Title,
		ScheduledAt: in.ScheduledAt, Status: api.ScheduleStatusPending, Payload: in.Payload,
		CreatedAt: in.Now, UpdatedAt: in.Now,
	}
	m.schedules[id] = s
	return s, nil
}
func (m *memStore) ListSchedules(_ context.Context, author, _ string, _, _ int) ([]api.Schedule, int64, error) {
	var out []api.Schedule
	for _, s := range m.schedules {
		if s.AuthorAccountID == author {
			out = append(out, s)
		}
	}
	return out, int64(len(out)), nil
}
func (m *memStore) UpdateSchedule(_ context.Context, in api.UpdateScheduleInput) (api.Schedule, error) {
	s, ok := m.schedules[in.ScheduleID]
	if !ok {
		return api.Schedule{}, api.ErrNotFound
	}
	if s.AuthorAccountID != in.AuthorAccountID {
		return api.Schedule{}, api.ErrForbidden
	}
	if in.ScheduledAt != nil {
		s.ScheduledAt = *in.ScheduledAt
	}
	if in.Title != nil {
		s.Title = *in.Title
	}
	s.UpdatedAt = in.Now
	m.schedules[s.ScheduleID] = s
	return s, nil
}
func (m *memStore) DeleteSchedule(_ context.Context, id, author string, now int64) error {
	s, ok := m.schedules[id]
	if !ok {
		return api.ErrNotFound
	}
	if s.AuthorAccountID != author {
		return api.ErrForbidden
	}
	s.Status = api.ScheduleStatusCanceled
	s.UpdatedAt = now
	m.schedules[id] = s
	return nil
}
func (m *memStore) ClaimDueSchedules(context.Context, int64, int) ([]api.Schedule, error) { return nil, nil }
func (m *memStore) CompleteSchedule(context.Context, string, string, int64) error         { return nil }
func (m *memStore) FailSchedule(context.Context, string, string, int64) error             { return nil }

func (m *memStore) CreateSourceReplacement(_ context.Context, in api.CreateSourceReplacementInput) (api.SourceReplacement, error) {
	id := m.nextID("rep")
	r := api.SourceReplacement{
		ReplacementID: id, VideoUUID: in.VideoUUID, VideoID: in.VideoID, ShortCode: in.ShortCode,
		AuthorAccountID: in.AuthorAccountID, AuthorUID: in.AuthorUID, Parts: in.Parts,
		ChangeSummary: in.ChangeSummary, Status: api.ReplacementStatusPending, CreatedAt: in.Now,
	}
	m.replacements[id] = r
	return r, nil
}
func (m *memStore) ListVideoSourceReplacements(_ context.Context, vidUUID, author string, _, _ int) ([]api.SourceReplacement, int64, error) {
	var out []api.SourceReplacement
	for _, r := range m.replacements {
		if r.VideoUUID == vidUUID && r.AuthorAccountID == author {
			out = append(out, r)
		}
	}
	return out, int64(len(out)), nil
}
func (m *memStore) ListAdminSourceReplacements(_ context.Context, status string, _, _ int) ([]api.SourceReplacement, int64, error) {
	var out []api.SourceReplacement
	for _, r := range m.replacements {
		if status == "" || status == "all" || r.Status == status {
			out = append(out, r)
		}
	}
	return out, int64(len(out)), nil
}
func (m *memStore) GetSourceReplacement(_ context.Context, id string) (api.SourceReplacement, error) {
	r, ok := m.replacements[id]
	if !ok {
		return api.SourceReplacement{}, api.ErrNotFound
	}
	return r, nil
}
func (m *memStore) MarkSourceReplacementApproved(_ context.Context, id, reviewer, note string, vidID, now int64) (api.SourceReplacement, error) {
	r, ok := m.replacements[id]
	if !ok {
		return api.SourceReplacement{}, api.ErrNotFound
	}
	if r.Status != api.ReplacementStatusPending {
		return api.SourceReplacement{}, api.ErrInvalidState
	}
	r.Status = api.ReplacementStatusApproved
	r.ReviewerID = reviewer
	r.ReviewNote = note
	r.VideoID = vidID
	r.ReviewedAt = now
	m.replacements[id] = r
	return r, nil
}
func (m *memStore) MarkSourceReplacementRejected(_ context.Context, id, reviewer, note string, now int64) (api.SourceReplacement, error) {
	r, ok := m.replacements[id]
	if !ok {
		return api.SourceReplacement{}, api.ErrNotFound
	}
	if r.Status != api.ReplacementStatusPending {
		return api.SourceReplacement{}, api.ErrInvalidState
	}
	r.Status = api.ReplacementStatusRejected
	r.ReviewerID = reviewer
	r.ReviewNote = note
	r.ReviewedAt = now
	m.replacements[id] = r
	return r, nil
}

func (m *memStore) CreateCoverExperiment(_ context.Context, in api.CreateCoverExperimentInput) (api.CoverExperiment, error) {
	id := m.nextID("exp")
	e := api.CoverExperiment{
		ExperimentID: id, AuthorAccountID: in.AuthorAccountID, AuthorUID: in.AuthorUID,
		WorkKind: in.WorkKind, WorkRef: in.WorkRef,
		VariantACoverKey: in.VariantACoverKey, VariantBCoverKey: in.VariantBCoverKey,
		TargetSampleSize: in.TargetSampleSize, Status: api.ExperimentStatusRunning,
		CreatedAt: in.Now, UpdatedAt: in.Now,
	}
	m.experiments[id] = e
	return e, nil
}
func (m *memStore) ListCoverExperiments(_ context.Context, author, kind, ref string) ([]api.CoverExperiment, error) {
	var out []api.CoverExperiment
	for _, e := range m.experiments {
		if e.AuthorAccountID == author && e.WorkKind == kind && e.WorkRef == ref && e.Status != api.ExperimentStatusDeleted {
			out = append(out, e)
		}
	}
	return out, nil
}
func (m *memStore) DeleteCoverExperiments(_ context.Context, author, kind, ref string, now int64) (int, error) {
	n := 0
	for k, e := range m.experiments {
		if e.AuthorAccountID == author && e.WorkKind == kind && e.WorkRef == ref {
			e.Status = api.ExperimentStatusDeleted
			e.UpdatedAt = now
			m.experiments[k] = e
			n++
		}
	}
	return n, nil
}
func (m *memStore) GetCoverExperiment(_ context.Context, id string) (api.CoverExperiment, error) {
	e, ok := m.experiments[id]
	if !ok {
		return api.CoverExperiment{}, api.ErrNotFound
	}
	return e, nil
}
func (m *memStore) RecordCoverExposure(_ context.Context, id, variant string, now int64) (api.CoverExperiment, error) {
	e, ok := m.experiments[id]
	if !ok {
		return api.CoverExperiment{}, api.ErrNotFound
	}
	if variant == api.VariantA {
		e.ExposuresA++
	} else {
		e.ExposuresB++
	}
	e.UpdatedAt = now
	m.experiments[id] = e
	return e, nil
}
func (m *memStore) RecordCoverClick(_ context.Context, id, variant string, now int64) (api.CoverExperiment, error) {
	e, ok := m.experiments[id]
	if !ok {
		return api.CoverExperiment{}, api.ErrNotFound
	}
	if variant == api.VariantA {
		e.ClicksA++
	} else {
		e.ClicksB++
	}
	e.UpdatedAt = now
	m.experiments[id] = e
	return e, nil
}
func (m *memStore) ConcludeCoverExperiment(_ context.Context, id, author, winner string, ctrA, ctrB, z, conf float64, now int64) (api.CoverExperiment, error) {
	e, ok := m.experiments[id]
	if !ok {
		return api.CoverExperiment{}, api.ErrNotFound
	}
	if e.AuthorAccountID != author {
		return api.CoverExperiment{}, api.ErrForbidden
	}
	e.Status = api.ExperimentStatusConcluded
	e.WinnerVariant = winner
	e.CTRA = ctrA
	e.CTRB = ctrB
	e.ZScore = z
	e.Confidence = conf
	e.ConcludedAt = now
	m.experiments[id] = e
	return e, nil
}
func (m *memStore) GetWatermarkTemplate(_ context.Context, author string) (api.WatermarkTemplate, error) {
	if tpl, ok := m.watermarks[author]; ok {
		return tpl, nil
	}
	return api.WatermarkTemplate{AuthorAccountID: author, Position: api.WatermarkPosBottomRight, Opacity: 0.6, Scale: 1.0}, nil
}
func (m *memStore) UpsertWatermarkTemplate(_ context.Context, tpl api.WatermarkTemplate) (api.WatermarkTemplate, error) {
	m.watermarks[tpl.AuthorAccountID] = tpl
	return tpl, nil
}

func (m *memStore) UpsertInteractionItem(_ context.Context, item api.InteractionItem) error {
	m.interactions[item.ItemID] = item
	return nil
}
func (m *memStore) ListInteractions(_ context.Context, q api.InteractionQuery) ([]api.InteractionItem, int64, error) {
	var out []api.InteractionItem
	for _, it := range m.interactions {
		if it.AuthorAccountID != q.AuthorAccountID || it.Deleted {
			continue
		}
		if q.Kind != "" && q.Kind != api.InteractionKindAll && it.Kind != q.Kind {
			continue
		}
		if q.UnreadOnly && !it.Unread {
			continue
		}
		if q.WorkRef != "" && it.WorkRef != q.WorkRef {
			continue
		}
		if q.Query != "" && !strings.Contains(strings.ToLower(it.Body), strings.ToLower(q.Query)) {
			continue
		}
		out = append(out, it)
	}
	return out, int64(len(out)), nil
}
func (m *memStore) BatchModerateInteractions(_ context.Context, author string, ids []string, action string, now int64) (int, error) {
	n := 0
	for _, id := range ids {
		it, ok := m.interactions[id]
		if !ok || it.AuthorAccountID != author {
			continue
		}
		switch action {
		case api.InteractionActionMarkRead:
			it.Unread = false
		case api.InteractionActionPin:
			it.Pinned = true
			it.Unread = false
		case api.InteractionActionApprove:
			it.Approved = true
			it.Unread = false
		case api.InteractionActionDelete:
			it.Deleted = true
		default:
			return 0, api.ErrInvalidInput
		}
		it.UpdatedAt = now
		m.interactions[id] = it
		n++
	}
	return n, nil
}
func (m *memStore) GetBlockedWords(_ context.Context, author string) (api.BlockedWordsConfig, error) {
	if c, ok := m.blockedWords[author]; ok {
		return c, nil
	}
	return api.BlockedWordsConfig{AuthorAccountID: author, Words: []string{}}, nil
}
func (m *memStore) UpsertBlockedWords(_ context.Context, author string, words []string, now int64) (api.BlockedWordsConfig, error) {
	cfg := api.BlockedWordsConfig{AuthorAccountID: author, Words: slices.Clone(words), UpdatedAt: now}
	m.blockedWords[author] = cfg
	return cfg, nil
}
func (m *memStore) MatchesCreatorBlock(_ context.Context, author, text string) (bool, error) {
	cfg := m.blockedWords[author]
	lower := strings.ToLower(text)
	for _, w := range cfg.Words {
		if w != "" && strings.Contains(lower, strings.ToLower(w)) {
			return true, nil
		}
	}
	return false, nil
}

func (m *memStore) IngestAnalyticsEvent(_ context.Context, in api.AnalyticsEventInput) error {
	date := in.Date
	if date == "" {
		date = time.UnixMilli(in.Now).UTC().Format("2006-01-02")
	}
	key := in.AuthorAccountID + ":" + date
	dm := m.dailyMetrics[key]
	dm.Date = date
	dm.AuthorAccountID = in.AuthorAccountID
	dm.NewFollowers += in.NewFollowers
	dm.Unfollowers += in.Unfollowers
	dm.Impressions += in.Impressions
	dm.Views += in.Views
	dm.Reads += in.Reads
	dm.Likes += in.Likes
	dm.Coins += in.Coins
	dm.Favorites += in.Favorites
	dm.Reposts += in.Reposts
	dm.Comments += in.Comments
	m.dailyMetrics[key] = dm

	ap := m.audience[key]
	ap.Date = date
	ap.AuthorAccountID = in.AuthorAccountID
	if ap.InterestTags == nil {
		ap.InterestTags = map[string]int64{}
	}
	if in.ActiveHour != nil && *in.ActiveHour >= 0 && *in.ActiveHour < 24 {
		ap.ActiveHours[*in.ActiveHour]++
	}
	switch in.Device {
	case "web":
		ap.Devices.Web++
	case "ios":
		ap.Devices.IOS++
	case "android":
		ap.Devices.Android++
	case "tv":
		ap.Devices.TV++
	case "other":
		ap.Devices.Other++
	}
	if in.IsReturning != nil {
		if *in.IsReturning {
			ap.ReturningViewers++
		} else {
			ap.NewViewers++
		}
	}
	for _, tag := range in.InterestTags {
		ap.InterestTags[tag]++
	}
	m.audience[key] = ap
	return nil
}
func (m *memStore) ListDailyMetrics(_ context.Context, author, start, end string) ([]api.DailyMetric, error) {
	var out []api.DailyMetric
	for _, dm := range m.dailyMetrics {
		if dm.AuthorAccountID == author && dm.Date >= start && dm.Date <= end {
			out = append(out, dm)
		}
	}
	return out, nil
}
func (m *memStore) RecordWorkTelemetry(_ context.Context, in api.WorkTelemetryInput) (api.WorkFunnel, error) {
	key := in.AuthorAccountID + ":" + in.WorkKind + ":" + in.WorkRef
	f := m.funnels[key]
	f.AuthorAccountID = in.AuthorAccountID
	f.WorkKind = in.WorkKind
	f.WorkRef = in.WorkRef
	if f.BucketCounts == nil {
		f.BucketCounts = map[int]int64{}
	}
	f.Impressions += in.Impressions
	f.Clicks += in.Clicks
	if in.RetentionBucket != nil {
		f.BucketCounts[(*in.RetentionBucket/10)*10]++
	}
	switch in.TrafficSource {
	case "feed":
		f.Sources.Feed++
	case "search":
		f.Sources.Search++
	case "ranking":
		f.Sources.Ranking++
	case "related":
		f.Sources.Related++
	case "external":
		f.Sources.External++
	case "direct":
		f.Sources.Direct++
	}
	f.UpdatedAt = in.Now
	m.funnels[key] = f
	return f, nil
}
func (m *memStore) GetWorkFunnel(_ context.Context, author, kind, ref string) (api.WorkFunnel, error) {
	key := author + ":" + kind + ":" + ref
	if f, ok := m.funnels[key]; ok {
		return f, nil
	}
	return api.WorkFunnel{AuthorAccountID: author, WorkKind: kind, WorkRef: ref, BucketCounts: map[int]int64{}}, nil
}
func (m *memStore) ListAudienceProfiles(_ context.Context, author, start, end string) ([]api.AudienceProfileDay, error) {
	var out []api.AudienceProfileDay
	for _, ap := range m.audience {
		if ap.AuthorAccountID == author && ap.Date >= start && ap.Date <= end {
			out = append(out, ap)
		}
	}
	return out, nil
}

func (m *memStore) CreateReportExport(_ context.Context, author, format, dateRange string, now int64) (api.ReportExport, error) {
	id := m.nextID("exp")
	r := api.ReportExport{ExportID: id, AuthorAccountID: author, Format: format, Range: dateRange, Status: api.ExportStatusPending, CreatedAt: now, UpdatedAt: now}
	m.exports[id] = r
	return r, nil
}
func (m *memStore) SetReportExportJob(_ context.Context, id, jobID string, _ int64) error {
	r := m.exports[id]
	r.JobID = jobID
	m.exports[id] = r
	return nil
}
func (m *memStore) GetReportExport(_ context.Context, id, author string) (api.ReportExport, error) {
	r, ok := m.exports[id]
	if !ok {
		return api.ReportExport{}, api.ErrNotFound
	}
	if r.AuthorAccountID != author {
		return api.ReportExport{}, api.ErrForbidden
	}
	return r, nil
}
func (m *memStore) GetReportExportByID(_ context.Context, id string) (api.ReportExport, error) {
	r, ok := m.exports[id]
	if !ok {
		return api.ReportExport{}, api.ErrNotFound
	}
	return r, nil
}
func (m *memStore) ListReportExports(_ context.Context, author string, _, _ int) ([]api.ReportExport, int64, error) {
	var out []api.ReportExport
	for _, r := range m.exports {
		if r.AuthorAccountID == author {
			out = append(out, r)
		}
	}
	return out, int64(len(out)), nil
}
func (m *memStore) MarkReportExportRunning(context.Context, string, int64) error          { return nil }
func (m *memStore) CompleteReportExport(context.Context, string, string, string, int64, int64) error {
	return nil
}
func (m *memStore) FailReportExport(context.Context, string, string, int64) error { return nil }

func (m *memStore) GetCopyrightDeclaration(_ context.Context, kind, ref string) (api.CopyrightDeclaration, bool, error) {
	d, ok := m.copyrights[kind+":"+ref]
	return d, ok, nil
}
func (m *memStore) UpsertCopyrightDeclaration(_ context.Context, d api.CopyrightDeclaration) (api.CopyrightDeclaration, error) {
	m.copyrights[d.WorkKind+":"+d.WorkRef] = d
	return d, nil
}
func (m *memStore) UpsertFingerprint(_ context.Context, rec api.FingerprintRecord) (api.FingerprintRecord, error) {
	key := rec.WorkKind + ":" + rec.WorkRef
	if cur, ok := m.fingerprints[key]; ok {
		rec.FingerprintID = cur.FingerprintID
	} else {
		rec.FingerprintID = m.nextID("fp")
	}
	m.fingerprints[key] = rec
	return rec, nil
}
func (m *memStore) ListOtherFingerprints(_ context.Context, exKind, exRef string, _ int) ([]api.FingerprintRecord, error) {
	var out []api.FingerprintRecord
	for k, v := range m.fingerprints {
		if k != exKind+":"+exRef {
			out = append(out, v)
		}
	}
	return out, nil
}
func (m *memStore) CreateCollisionAlert(_ context.Context, a api.CollisionAlert) (api.CollisionAlert, error) {
	a.AlertID = m.nextID("alert")
	m.alerts = append(m.alerts, a)
	return a, nil
}
func (m *memStore) ListCollisionAlerts(_ context.Context, owner string, _, _ int) ([]api.CollisionAlert, int64, error) {
	var out []api.CollisionAlert
	for _, a := range m.alerts {
		if a.OwnerAccountID == owner {
			out = append(out, a)
		}
	}
	return out, int64(len(out)), nil
}
func (m *memStore) CreateDMCAClaim(_ context.Context, in api.CreateDMCAClaimInput) (api.DMCAClaim, error) {
	id := m.nextID("dmca")
	c := api.DMCAClaim{
		ClaimID: id, ClaimantAccountID: in.ClaimantAccountID, ClaimantUID: in.ClaimantUID,
		ClaimantName: in.ClaimantName, ClaimantContact: in.ClaimantContact,
		TargetWorkKind: in.TargetWorkKind, TargetWorkRef: in.TargetWorkRef,
		ClaimBasis: in.ClaimBasis, EvidenceSnapshot: in.EvidenceSnapshot,
		AttachmentKeys: slices.Clone(in.AttachmentKeys), Status: api.DMCAStatusOpen, CreatedAt: in.Now,
	}
	m.claims[id] = c
	return c, nil
}
func (m *memStore) ListMyDMCAClaims(_ context.Context, claimant string, _, _ int) ([]api.DMCAClaim, int64, error) {
	var out []api.DMCAClaim
	for _, c := range m.claims {
		if c.ClaimantAccountID == claimant {
			out = append(out, c)
		}
	}
	return out, int64(len(out)), nil
}
func (m *memStore) ListAdminDMCAClaims(_ context.Context, status string, _, _ int) ([]api.DMCAClaim, int64, error) {
	var out []api.DMCAClaim
	for _, c := range m.claims {
		if status == "" || status == "all" || c.Status == status {
			out = append(out, c)
		}
	}
	return out, int64(len(out)), nil
}
func (m *memStore) ResolveDMCAClaim(_ context.Context, id, status, note, resolver string, now int64) (api.DMCAClaim, error) {
	c, ok := m.claims[id]
	if !ok {
		return api.DMCAClaim{}, api.ErrNotFound
	}
	if c.Status != api.DMCAStatusOpen {
		return api.DMCAClaim{}, api.ErrInvalidState
	}
	c.Status = status
	c.ResolutionNote = note
	c.ResolverID = resolver
	c.ResolvedAt = now
	m.claims[id] = c
	return c, nil
}
func (m *memStore) ExportAccountData(context.Context, string) (api.ExportBundle, error) {
	return api.ExportBundle{}, nil
}
func (m *memStore) CleanupAccountData(context.Context, string) error { return nil }

func doJSON(t *testing.T, mux http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode request: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func decodeData[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var env struct {
		Data T `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode response (%s): %v", rec.Body.String(), err)
	}
	return env.Data
}

func TestStudioAll11FeaturesEndToEnd(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	st := newMemStore()
	aud := &testAudit{}
	vidStudio := &testVideoStudio{}
	vidRes := &testVideoResolver{videos: map[string]ResolvedVideo{
		"DK1": {VideoUUID: "01950000-0000-7000-8000-000000000001", VideoID: 42, ShortCode: "DK1", AuthorAccountID: "creator-1", AuthorUID: 101, Published: true},
	}}
	uploader := &testUploadSigner{}
	enq := &testEnqueuer{}
	mux := &testMux{mux: http.NewServeMux()}

	h := Handlers{
		Store:         st,
		VideoResolver: vidRes,
		VideoStudio:   vidStudio,
		PurposeUpload: uploader,
		Objects:       testObjectSigner{},
		Jobs:          enq,
		RuntimeCfg:    testRuntimeCfg{raw: []byte(`{"maxDraftVersions":3,"batchMaxItems":2,"maxBlockedWords":3,"fingerprintMaxHamming":10}`)},
		Guard:         testGuard{p: access.Principal{AccountID: "creator-1", UID: 101}},
		Responder:     testResponder{},
		Audit:         aud,
		Clock:         testClock{now: now},
	}
	if err := h.Register(mux); err != nil {
		t.Fatalf("Register: %v", err)
	}

	// 1. Cross-genre drafts, version snapshots, pruning beyond maxDraftVersions=3, and rollback!
	rec := doJSON(t, mux.mux, http.MethodPost, "/api/v1/studio/drafts", SaveDraftRequest{
		Kind: "video", Title: "Draft v1", Body: "body-v1", ChangeNote: "initial",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create draft: status=%d body=%s", rec.Code, rec.Body.String())
	}
	draft := decodeData[DraftDTO](t, rec)
	if draft.CurrentVersion != 1 {
		t.Fatalf("expected version 1, got %d", draft.CurrentVersion)
	}
	for i := 2; i <= 4; i++ {
		rec = doJSON(t, mux.mux, http.MethodPut, "/api/v1/studio/drafts/"+draft.DraftID, SaveDraftRequest{
			Title: fmt.Sprintf("Draft v%d", i), Body: fmt.Sprintf("body-v%d", i),
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("update draft v%d: status=%d body=%s", i, rec.Code, rec.Body.String())
		}
	}
	rec = doJSON(t, mux.mux, http.MethodGet, "/api/v1/studio/drafts/"+draft.DraftID+"/versions", nil)
	versions := decodeData[[]DraftVersionDTO](t, rec)
	if len(versions) != 3 {
		t.Fatalf("expected pruned version count 3 (maxDraftVersions=3), got %d", len(versions))
	}
	rec = doJSON(t, mux.mux, http.MethodPost, "/api/v1/studio/drafts/"+draft.DraftID+"/rollback", RollbackDraftRequest{Version: 2})
	if rec.Code != http.StatusOK {
		t.Fatalf("rollback draft: status=%d body=%s", rec.Code, rec.Body.String())
	}
	rolled := decodeData[DraftDTO](t, rec)
	if rolled.CurrentVersion != 5 || rolled.Title != "Draft v2" {
		t.Fatalf("unexpected rollback result: %+v", rolled)
	}

	// 2. Minute-precision scheduled publishing CRUD (truncates seconds to :00).
	schedAt := now.Add(15*time.Minute + 42*time.Second).Format(time.RFC3339)
	rec = doJSON(t, mux.mux, http.MethodPost, "/api/v1/studio/schedules", CreateScheduleRequest{
		Kind: "video", DraftID: draft.DraftID, Title: "Scheduled Drop", ScheduledAt: schedAt,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create schedule: status=%d body=%s", rec.Code, rec.Body.String())
	}
	sched := decodeData[ScheduleDTO](t, rec)
	if !strings.HasSuffix(sched.ScheduledAt, ":00Z") {
		t.Fatalf("expected minute-truncated scheduledAt, got %s", sched.ScheduledAt)
	}
	newTime := now.Add(30*time.Minute + 19*time.Second).Format(time.RFC3339)
	rec = doJSON(t, mux.mux, http.MethodPatch, "/api/v1/studio/schedules/"+sched.ScheduleID, UpdateScheduleRequest{ScheduledAt: &newTime})
	if rec.Code != http.StatusOK {
		t.Fatalf("patch schedule: status=%d body=%s", rec.Code, rec.Body.String())
	}

	// 3. Lossless Video Source Replacement & Admin Approve/Reject with static audit actions!
	rec = doJSON(t, mux.mux, http.MethodPost, "/api/v1/studio/videos/DK1/source-replacements", CreateSourceReplacementRequest{
		Parts:  []PartSourceDTO{{PartID: 1, Title: "HD Remaster", Link: "stream/hd-remaster", Duration: 185}},
		Reason: "Fixed audio sync",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create replacement: status=%d body=%s", rec.Code, rec.Body.String())
	}
	rep := decodeData[SourceReplacementDTO](t, rec)
	rec = doJSON(t, mux.mux, http.MethodPost, "/api/v1/admin/studio/source-replacements/"+rep.ReplacementID+"/approve", ReviewDecisionRequest{Note: "verified lossless"})
	if rec.Code != http.StatusOK {
		t.Fatalf("approve replacement: status=%d body=%s", rec.Code, rec.Body.String())
	}
	approvedRep := decodeData[SourceReplacementDTO](t, rec)
	if approvedRep.Status != api.ReplacementStatusApproved || vidStudio.replacedUUID != "01950000-0000-7000-8000-000000000001" {
		t.Fatalf("expected atomic stream swap on approval: rep=%+v swapped=%q", approvedRep, vidStudio.replacedUUID)
	}
	// Submit a second one and reject it.
	rec = doJSON(t, mux.mux, http.MethodPost, "/api/v1/studio/videos/DK1/source-replacements", CreateSourceReplacementRequest{
		Parts: []PartSourceDTO{{PartID: 1, Link: "stream/bad-cut", Duration: 10}},
	})
	rep2 := decodeData[SourceReplacementDTO](t, rec)
	rec = doJSON(t, mux.mux, http.MethodPost, "/api/v1/admin/studio/source-replacements/"+rep2.ReplacementID+"/reject", ReviewDecisionRequest{Note: "corrupted stream"})
	if rec.Code != http.StatusOK {
		t.Fatalf("reject replacement: status=%d body=%s", rec.Code, rec.Body.String())
	}

	// 4. A/B Dual-Cover CTR Split Testing + Watermark Template + Upload Session!
	rec = doJSON(t, mux.mux, http.MethodPost, "/api/v1/studio/works/video/DK1/cover-experiments", CreateCoverExperimentRequest{
		VariantACoverKey: "covers/a.jpg", VariantBCoverKey: "covers/b.jpg", TargetSampleSize: 200,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create cover exp: status=%d body=%s", rec.Code, rec.Body.String())
	}
	exp := decodeData[CoverExperimentDTO](t, rec)
	rec = doJSON(t, mux.mux, http.MethodPost, "/api/v1/studio/cover-experiments/"+exp.ExperimentID+"/assign", AssignCoverRequest{ViewerKey: "viewer-alpha"})
	assign1 := decodeData[CoverAssignmentDTO](t, rec)
	rec = doJSON(t, mux.mux, http.MethodPost, "/api/v1/studio/cover-experiments/"+exp.ExperimentID+"/assign", AssignCoverRequest{ViewerKey: "viewer-alpha"})
	assign2 := decodeData[CoverAssignmentDTO](t, rec)
	if assign1.Variant != assign2.Variant || assign1.CoverKey != assign2.CoverKey {
		t.Fatalf("expected deterministic FNV-1a assignment, got %+v vs %+v", assign1, assign2)
	}
	_ = doJSON(t, mux.mux, http.MethodPost, "/api/v1/studio/cover-experiments/"+exp.ExperimentID+"/click", ClickCoverRequest{ViewerKey: "viewer-alpha"})
	rec = doJSON(t, mux.mux, http.MethodPost, "/api/v1/studio/cover-experiments/"+exp.ExperimentID+"/conclude", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("conclude cover exp: status=%d body=%s", rec.Code, rec.Body.String())
	}
	concluded := decodeData[CoverExperimentDTO](t, rec)
	if concluded.Status != api.ExperimentStatusConcluded || concluded.WinnerVariant != assign1.Variant {
		t.Fatalf("expected winner %s, got %+v", assign1.Variant, concluded)
	}

	rec = doJSON(t, mux.mux, http.MethodPut, "/api/v1/studio/watermark-template", WatermarkTemplateDTO{
		Enabled: true, Position: "top_right", Text: "@creator1", ImageAssetKey: "watermarks/wm-1.png", Opacity: 0.75, Scale: 1.2,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("put watermark: status=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, mux.mux, http.MethodPost, "/api/v1/studio/watermark-upload-sessions", WatermarkUploadSessionRequest{ContentType: "image/png"})
	if rec.Code != http.StatusCreated || uploader.lastPurpose != "watermark-image" {
		t.Fatalf("watermark upload session: status=%d purpose=%q", rec.Code, uploader.lastPurpose)
	}

	// 5. Batch Manuscript Operations (respects batchMaxItems=2).
	vis := "unlisted"
	part := "music"
	rec = doJSON(t, mux.mux, http.MethodPost, "/api/v1/studio/works/batch", BatchWorksRequest{
		VideoUUIDs: []string{"u1", "u2", "u3"}, Visibility: &vis,
	})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 when exceeding batchMaxItems=2, got %d", rec.Code)
	}
	rec = doJSON(t, mux.mux, http.MethodPost, "/api/v1/studio/works/batch", BatchWorksRequest{
		VideoUUIDs: []string{"u1", "u2"}, AddTags: []int64{10, 20}, Partition: &part, Visibility: &vis,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("batch works: status=%d body=%s", rec.Code, rec.Body.String())
	}
	batchRes := decodeData[BatchWorksResultDTO](t, rec)
	if batchRes.UpdatedCount != 2 || len(vidStudio.batchUUIDs) != 2 {
		t.Fatalf("unexpected batch result: %+v", batchRes)
	}

	// 6. Cross-Work Interaction Inbox, Batch Moderation & Creator Blocked Words.
	_ = st.UpsertInteractionItem(context.Background(), api.InteractionItem{
		ItemID: "int-1", AuthorAccountID: "creator-1", Kind: "comment", WorkKind: "video", WorkRef: "DK1", Body: "Awesome cinematography!", Unread: true, CreatedAt: now.UnixMilli(),
	})
	_ = st.UpsertInteractionItem(context.Background(), api.InteractionItem{
		ItemID: "int-2", AuthorAccountID: "creator-1", Kind: "danmaku", WorkKind: "video", WorkRef: "DK1", Body: "23333", Unread: true, CreatedAt: now.UnixMilli(),
	})
	rec = doJSON(t, mux.mux, http.MethodGet, "/api/v1/studio/interactions?kind=comment&unreadOnly=true&q=cinema", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list interactions: status=%d body=%s", rec.Code, rec.Body.String())
	}
	ints := decodeData[[]InteractionItemDTO](t, rec)
	if len(ints) != 1 || ints[0].ItemID != "int-1" {
		t.Fatalf("expected filtered comment int-1, got %+v", ints)
	}
	rec = doJSON(t, mux.mux, http.MethodPost, "/api/v1/studio/interactions/batch-moderate", BatchModerateInteractionsRequest{
		ItemIDs: []string{"int-1"}, Action: "pin",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("batch moderate: status=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, mux.mux, http.MethodPut, "/api/v1/studio/blocked-words", BlockedWordsDTO{Words: []string{"spoiler", "spam"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("put blocked words: status=%d body=%s", rec.Code, rec.Body.String())
	}
	if matched, _ := st.MatchesCreatorBlock(context.Background(), "creator-1", "no SPOILER please"); !matched {
		t.Fatal("expected studio.creator-filter@1 to match blocked word")
	}

	// 7, 8, 9. Daily KPI Ledger, Work Retention Funnel, and Anonymous Audience Demographics!
	hr := 21
	ret := true
	b0, b100 := 0, 100
	_ = doJSON(t, mux.mux, http.MethodPost, "/api/v1/studio/analytics/events", AnalyticsEventRequest{
		Date: "2026-11-30", NewFollowers: 10, Impressions: 500, Views: 100, Likes: 20,
	})
	rec = doJSON(t, mux.mux, http.MethodPost, "/api/v1/studio/analytics/events", AnalyticsEventRequest{
		Date: "2026-12-07", NewFollowers: 25, Unfollowers: 5, Impressions: 1000, Views: 200, Likes: 50,
		Device: "ios", ActiveHour: &hr, IsReturning: &ret, InterestTags: []string{"anime", "go"},
	})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("ingest analytics: status=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, mux.mux, http.MethodGet, "/api/v1/studio/analytics/overview?range=7d", nil)
	ov := decodeData[AnalyticsOverviewDTO](t, rec)
	if ov.Totals.NetFollowers != 20 || ov.DeltaPercent.NetFollowers != 100 || ov.DeltaPercent.Views != 100 {
		t.Fatalf("unexpected overview math: %+v", ov)
	}

	_ = doJSON(t, mux.mux, http.MethodPost, "/api/v1/studio/analytics/works/video/DK1/telemetry", WorkTelemetryRequest{
		Impressions: 100, Clicks: 25, RetentionBucket: &b0, TrafficSource: "feed",
	})
	_ = doJSON(t, mux.mux, http.MethodPost, "/api/v1/studio/analytics/works/video/DK1/telemetry", WorkTelemetryRequest{
		RetentionBucket: &b100, TrafficSource: "search",
	})
	rec = doJSON(t, mux.mux, http.MethodGet, "/api/v1/studio/analytics/works/video/DK1/funnel", nil)
	funnel := decodeData[WorkFunnelDTO](t, rec)
	if funnel.CTR != 0.25 || funnel.Sources.Feed != 1 || funnel.Sources.Search != 1 {
		t.Fatalf("unexpected funnel: %+v", funnel)
	}

	rec = doJSON(t, mux.mux, http.MethodGet, "/api/v1/studio/analytics/audience?range=30d", nil)
	audDTO := decodeData[AudienceDemographicsDTO](t, rec)
	if len(audDTO.ActiveHours) != 24 || audDTO.ActiveHours[21] != 1 || audDTO.Devices.IOS != 1 || audDTO.NewVsReturning.ReturningRatio != 1.0 {
		t.Fatalf("unexpected audience demographics: %+v", audDTO)
	}

	// 10. Async Report Export enqueue + presigned download URL on completed export.
	rec = doJSON(t, mux.mux, http.MethodPost, "/api/v1/studio/analytics/exports", CreateReportExportRequest{Format: "pdf", Range: "30d"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create report export: status=%d body=%s", rec.Code, rec.Body.String())
	}
	expRec := decodeData[ReportExportDTO](t, rec)
	if len(enq.requests) != 1 || enq.requests[0].Queue != jobs.QueueHeavy || enq.requests[0].Kind != api.JobKindExportReport {
		t.Fatalf("expected heavy export job enqueued, got %+v", enq.requests)
	}
	// Simulate completed export in store and fetch signed download URL.
	storedExp := st.exports[expRec.ExportID]
	storedExp.Status = api.ExportStatusCompleted
	storedExp.ObjectKey = "studio-reports/creator-1/" + expRec.ExportID + ".pdf"
	storedExp.ContentType = "application/pdf"
	st.exports[expRec.ExportID] = storedExp
	rec = doJSON(t, mux.mux, http.MethodGet, "/api/v1/studio/analytics/exports/"+expRec.ExportID, nil)
	gotExp := decodeData[ReportExportDTO](t, rec)
	if !strings.Contains(gotExp.DownloadURL, "signed/studio-reports/creator-1/") {
		t.Fatalf("expected signed downloadUrl, got %+v", gotExp)
	}

	// 11. Copyright Originality, CC License, Perceptual Fingerprint Collision & DMCA Workflow!
	rec = doJSON(t, mux.mux, http.MethodPut, "/api/v1/studio/works/video/DK1/copyright", UpsertCopyrightRequest{
		Declaration: "original", CCLicense: "CC-BY-4.0",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("put copyright: status=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, mux.mux, http.MethodGet, "/api/v1/studio/works/video/DK1/copyright", nil)
	cc := decodeData[CopyrightDeclarationDTO](t, rec)
	if cc.Declaration != "original" || cc.CCLicense != "CC-BY-4.0" {
		t.Fatalf("unexpected copyright metadata: %+v", cc)
	}

	// Register original frame hash via goimagehash, then check near-identical frame -> triggers collision alert!
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x * 8), G: uint8(y * 8), B: 100, A: 255})
		}
	}
	phash, err := fingerprint.ComputeImageHash(img)
	if err != nil {
		t.Fatalf("ComputeImageHash: %v", err)
	}
	_ = doJSON(t, mux.mux, http.MethodPost, "/api/v1/studio/fingerprints/check", FingerprintCheckRequest{
		WorkKind: "video", WorkRef: "DK1", KeyframeHashes: []string{phash}, AudioSignature: []float64{0.9, 0.4, 0.2},
	})
	rec = doJSON(t, mux.mux, http.MethodPost, "/api/v1/studio/fingerprints/check", FingerprintCheckRequest{
		WorkKind: "video", WorkRef: "DK2", KeyframeHashes: []string{phash}, AudioSignature: []float64{0.9, 0.4, 0.2},
	})
	fpRes := decodeData[FingerprintCheckResultDTO](t, rec)
	if !fpRes.CollisionFound || len(fpRes.Alerts) != 1 || fpRes.Alerts[0].MatchedWorkRef != "DK1" {
		t.Fatalf("expected fingerprint collision alert against DK1, got %+v", fpRes)
	}
	rec = doJSON(t, mux.mux, http.MethodGet, "/api/v1/studio/copyright/alerts", nil)
	alertsList := decodeData[[]CollisionAlertDTO](t, rec)
	if len(alertsList) != 1 {
		t.Fatalf("expected 1 stored collision alert, got %d", len(alertsList))
	}

	// DMCA takedown submission, listing, and admin resolution with audit emission.
	rec = doJSON(t, mux.mux, http.MethodPost, "/api/v1/copyright/claims", CreateDMCAClaimRequest{
		ClaimantName:     "Rights Holder Inc",
		ClaimantContact:  "legal@example.com",
		TargetWorkKind:   "video",
		TargetWorkRef:    "DK2",
		ClaimBasis:       "Unauthorized re-upload of original film",
		EvidenceSnapshot: "title=DK2;sha256=deadbeef;timestamp=2026-12-07T12:00:00Z",
		AttachmentKeys:   []string{"evidence/proof-1.pdf"},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create DMCA claim: status=%d body=%s", rec.Code, rec.Body.String())
	}
	claim := decodeData[DMCAClaimDTO](t, rec)
	rec = doJSON(t, mux.mux, http.MethodGet, "/api/v1/me/copyright/claims", nil)
	myClaims := decodeData[[]DMCAClaimDTO](t, rec)
	if len(myClaims) != 1 || myClaims[0].EvidenceSnapshot == "" {
		t.Fatalf("unexpected user DMCA claims: %+v", myClaims)
	}
	rec = doJSON(t, mux.mux, http.MethodPost, "/api/v1/admin/copyright/claims/"+claim.ClaimID+"/resolve", ResolveDMCAClaimRequest{
		Status: "upheld", Note: "takedown enforced",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("resolve DMCA claim: status=%d body=%s", rec.Code, rec.Body.String())
	}
	resolvedClaim := decodeData[DMCAClaimDTO](t, rec)
	if resolvedClaim.Status != api.DMCAStatusUpheld {
		t.Fatalf("expected upheld DMCA status, got %+v", resolvedClaim)
	}

	// Verify all 3 static admin audit events were recorded!
	var actions []string
	for _, ev := range aud.events {
		actions = append(actions, ev.Action.String())
	}
	for _, wantAction := range []string{
		"studio.source_replacement.approve",
		"studio.source_replacement.reject",
		"studio.dmca.resolve",
	} {
		if !slices.Contains(actions, wantAction) {
			t.Fatalf("missing audit action %q in %v", wantAction, actions)
		}
	}
}
