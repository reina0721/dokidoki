package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/internal/contributions"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/internal/worker"
)

type testClock struct {
	mu  sync.RWMutex
	now time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.now
}
func (c *testClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

type headerPrincipalGuard struct{}

func (g *headerPrincipalGuard) principalFor(r *http.Request) (access.Principal, bool) {
	acc := r.Header.Get("X-Test-Account")
	if acc == "" {
		return access.Principal{}, false
	}
	var uid int64 = 100
	_, _ = fmt.Sscanf(r.Header.Get("X-Test-UID"), "%d", &uid)
	return access.Principal{AccountID: acc, UID: uid}, true
}
func (g *headerPrincipalGuard) Optional(next func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := g.principalFor(r)
		if !ok {
			next(w, r, nil)
			return
		}
		next(w, r, &p)
	}
}
func (g *headerPrincipalGuard) RequireSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := g.principalFor(r)
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next(w, r, p)
	}
}
func (g *headerPrincipalGuard) RequireActiveSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return g.RequireSession(next)
}
func (g *headerPrincipalGuard) RequirePermission(_ string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return g.RequireSession(next)
}

type testResponder struct{}

func (testResponder) OK(w http.ResponseWriter, _ *http.Request, data any, meta ...*transport.Meta) {
	writeJSONEnvelope(w, http.StatusOK, data, meta...)
}
func (testResponder) Created(w http.ResponseWriter, _ *http.Request, data any, meta ...*transport.Meta) {
	writeJSONEnvelope(w, http.StatusCreated, data, meta...)
}
func (testResponder) Accepted(w http.ResponseWriter, _ *http.Request, data any, meta ...*transport.Meta) {
	writeJSONEnvelope(w, http.StatusAccepted, data, meta...)
}
func (testResponder) NoContent(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}
func (testResponder) Error(w http.ResponseWriter, _ *http.Request, spec transport.ErrorSpec) {
	if spec.RetryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(spec.RetryAfter))
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(spec.Status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]any{
			"code":    spec.Code,
			"message": spec.Message,
			"details": spec.Details,
		},
	})
}
func (testResponder) Decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return false
	}
	return true
}

func writeJSONEnvelope(w http.ResponseWriter, status int, data any, meta ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	body := map[string]any{"data": data}
	if len(meta) > 0 && meta[0] != nil {
		body["meta"] = meta[0]
	}
	_ = json.NewEncoder(w).Encode(body)
}

type stubRuntimeCfg struct {
	mu  sync.RWMutex
	raw map[string]json.RawMessage
}

func (c *stubRuntimeCfg) GetRaw(_ context.Context, ns string) ([]byte, int64, bool, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if raw, ok := c.raw[ns]; ok {
		return raw, 1, true, nil
	}
	return nil, 0, false, nil
}
func (c *stubRuntimeCfg) Set(ns string, val any) {
	raw, _ := json.Marshal(val)
	c.mu.Lock()
	if c.raw == nil {
		c.raw = map[string]json.RawMessage{}
	}
	c.raw[ns] = raw
	c.mu.Unlock()
}

type stubUploadSigner struct {
	lastPurpose string
}

func (s *stubUploadSigner) SignDirectUpload(_ context.Context, owner, purpose, contentType string, _ int64) (DirectUploadGrant, error) {
	s.lastPurpose = purpose
	return DirectUploadGrant{
		AssetKey:  "uploads/" + owner + "/" + purpose + "/img.png",
		UploadURL: "https://upload.example/put",
		Method:    http.MethodPut,
		Headers:   map[string]string{"Content-Type": contentType},
		ExpiresAt: 1799999999000,
	}, nil
}

type stubObjects struct {
	objectstore.Store
	mu          sync.Mutex
	blobs       map[string][]byte
	lastPresign objectstore.PresignInput
}

func (o *stubObjects) PutObject(_ context.Context, in objectstore.PutInput) (objectstore.ObjectInfo, error) {
	data, err := io.ReadAll(in.Body)
	if err != nil {
		return objectstore.ObjectInfo{}, err
	}
	o.mu.Lock()
	if o.blobs == nil {
		o.blobs = map[string][]byte{}
	}
	o.blobs[in.Key] = data
	o.mu.Unlock()
	return objectstore.ObjectInfo{Key: in.Key, Size: int64(len(data)), ContentType: in.ContentType}, nil
}

func (o *stubObjects) PresignGet(_ context.Context, in objectstore.PresignInput) (objectstore.PresignGrant, error) {
	o.mu.Lock()
	o.lastPresign = in
	o.mu.Unlock()
	return objectstore.PresignGrant{
		URL:       "https://download.example/" + in.Key + "?sig=ok",
		Method:    http.MethodGet,
		ExpiresAt: time.Date(2026, 12, 8, 12, 15, 0, 0, time.UTC),
	}, nil
}

type stubJobs struct {
	mu       sync.Mutex
	enqueued []jobs.Request
}

func (j *stubJobs) Enqueue(_ context.Context, req jobs.Request) (string, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.enqueued = append(j.enqueued, req)
	return fmt.Sprintf("job-%d", len(j.enqueued)), nil
}
func (j *stubJobs) CancelByDedupe(context.Context, string) error { return nil }
func (j *stubJobs) GetStatus(context.Context, string) (jobs.Record, bool, error) {
	return jobs.Record{}, false, nil
}

type rtFrame struct {
	Room    string
	Event   string
	Payload string
}

type stubRealtime struct {
	mu     sync.Mutex
	frames []rtFrame
}

func (r *stubRealtime) PublishRoom(_ context.Context, roomKey, event string, payload []byte) error {
	r.mu.Lock()
	r.frames = append(r.frames, rtFrame{Room: roomKey, Event: event, Payload: string(payload)})
	r.mu.Unlock()
	return nil
}
func (r *stubRealtime) PublishUser(context.Context, string, string, []byte) error { return nil }

type stubEmbedLookup struct {
	cards map[string]content.EmbedCard
}

func (e *stubEmbedLookup) BatchResolveEmbeds(_ context.Context, _ string, refs []content.EmbedRef) (map[string]content.EmbedCard, error) {
	out := make(map[string]content.EmbedCard, len(refs))
	for _, ref := range refs {
		k := ref.Kind + ":" + ref.ID
		if c, ok := e.cards[k]; ok {
			out[k] = c
		}
	}
	return out, nil
}

type stubAccounts struct {
	byID map[string]AccountSummary
}

func (a *stubAccounts) ByAccountID(_ context.Context, id string) (AccountSummary, bool, error) {
	s, ok := a.byID[id]
	return s, ok, nil
}
func (a *stubAccounts) ByUID(context.Context, int64) (AccountSummary, bool, error) {
	return AccountSummary{}, false, nil
}
func (a *stubAccounts) BatchByAccountIDs(context.Context, []string) (map[string]AccountSummary, error) {
	return nil, nil
}
func (a *stubAccounts) BatchByUIDs(context.Context, []int64) (map[int64]AccountSummary, error) {
	return nil, nil
}

type stubAudit struct {
	mu     sync.Mutex
	events []audit.Event
}

func (a *stubAudit) Record(_ context.Context, ev audit.Event) error {
	a.mu.Lock()
	a.events = append(a.events, ev)
	a.mu.Unlock()
	return nil
}

// memStore provides an in-memory api.Store implementation for fast HTTP tests.
type memStore struct {
	mu          sync.Mutex
	seq         int
	polls       map[string]api.Poll
	pollVotes   map[string]api.PollVote // pollId + ":" + accountId
	debates     map[string]api.Debate
	stances     map[string]api.DebateStance // debateId + ":" + accountId
	comments    []api.DebateComment
	danmaku     []api.DebateDanmaku
	forms       map[string]api.Form
	submissions map[string]api.FormSubmission
	exports     map[string]api.FormExport
	remixes     map[string]api.RemixNode // kind + ":" + id
}

func newMemStore() *memStore {
	return &memStore{
		polls:       map[string]api.Poll{},
		pollVotes:   map[string]api.PollVote{},
		debates:     map[string]api.Debate{},
		stances:     map[string]api.DebateStance{},
		forms:       map[string]api.Form{},
		submissions: map[string]api.FormSubmission{},
		exports:     map[string]api.FormExport{},
		remixes:     map[string]api.RemixNode{},
	}
}

func (m *memStore) nextID(prefix string) string {
	m.seq++
	return fmt.Sprintf("%s-%d", prefix, m.seq)
}

func (m *memStore) CreatePoll(_ context.Context, in api.CreatePollInput) (api.Poll, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id := m.nextID("poll")
	opts := make([]api.PollOption, len(in.Options))
	copy(opts, in.Options)
	p := api.Poll{
		PollID: id, CreatorAccountID: in.CreatorAccountID, CreatorUID: in.CreatorUID,
		Title: in.Title, Description: in.Description, SelectionMode: in.SelectionMode,
		MinChoices: in.MinChoices, MaxChoices: in.MaxChoices, Options: opts,
		Anonymous: in.Anonymous, HideResultsBeforeVote: in.HideResultsBeforeVote,
		ClosesAt: in.ClosesAt, Status: api.PollStatusOpen, CreatedAt: in.Now, UpdatedAt: in.Now,
	}
	m.polls[id] = p
	return p, nil
}
func (m *memStore) ListPolls(_ context.Context, q api.ListPollsQuery) ([]api.Poll, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []api.Poll
	for _, p := range m.polls {
		if q.Status != "" && p.Status != q.Status {
			continue
		}
		if q.CreatorUID > 0 && p.CreatorUID != q.CreatorUID {
			continue
		}
		out = append(out, p)
	}
	return out, int64(len(out)), nil
}
func (m *memStore) GetPoll(_ context.Context, pollID string) (api.Poll, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.polls[pollID]
	if !ok {
		return api.Poll{}, api.ErrNotFound
	}
	return p, nil
}
func (m *memStore) BatchGetPolls(_ context.Context, ids []string) (map[string]api.Poll, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]api.Poll{}
	for _, id := range ids {
		if p, ok := m.polls[id]; ok {
			out[id] = p
		}
	}
	return out, nil
}
func (m *memStore) GetPollVote(_ context.Context, pollID, accountID string) (api.PollVote, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.pollVotes[pollID+":"+accountID]
	return v, ok, nil
}
func (m *memStore) BatchGetPollVotesByAccount(_ context.Context, ids []string, accountID string) (map[string]api.PollVote, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]api.PollVote{}
	for _, id := range ids {
		if v, ok := m.pollVotes[id+":"+accountID]; ok {
			out[id] = v
		}
	}
	return out, nil
}
func (m *memStore) CastPollVote(_ context.Context, in api.CastVoteInput) (api.Poll, api.PollVote, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.polls[in.PollID]
	if !ok {
		return api.Poll{}, api.PollVote{}, api.ErrNotFound
	}
	if p.Status != api.PollStatusOpen || (p.ClosesAt > 0 && in.Now >= p.ClosesAt) {
		return api.Poll{}, api.PollVote{}, api.ErrPollClosed
	}
	vk := in.PollID + ":" + in.AccountID
	if _, exists := m.pollVotes[vk]; exists {
		return api.Poll{}, api.PollVote{}, api.ErrPollAlreadyVoted
	}
	if len(in.OptionIDs) < p.MinChoices || len(in.OptionIDs) > p.MaxChoices {
		return api.Poll{}, api.PollVote{}, api.ErrInvalidInput
	}
	opts := make([]api.PollOption, len(p.Options))
	copy(opts, p.Options)
	for _, chosen := range in.OptionIDs {
		found := false
		for i := range opts {
			if opts[i].OptionID == chosen {
				opts[i].VoteCount++
				found = true
				break
			}
		}
		if !found {
			return api.Poll{}, api.PollVote{}, api.ErrInvalidInput
		}
	}
	p.Options = opts
	p.TotalVoters++
	p.TotalVotes += int64(len(in.OptionIDs))
	p.UpdatedAt = in.Now
	m.polls[in.PollID] = p
	v := api.PollVote{PollID: in.PollID, AccountID: in.AccountID, UID: in.UID, OptionIDs: append([]string{}, in.OptionIDs...), CreatedAt: in.Now}
	m.pollVotes[vk] = v
	return p, v, nil
}
func (m *memStore) ClosePoll(_ context.Context, pollID, actor string, isAdmin bool, now int64) (api.Poll, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.polls[pollID]
	if !ok {
		return api.Poll{}, api.ErrNotFound
	}
	if !isAdmin && p.CreatorAccountID != actor {
		return api.Poll{}, api.ErrForbidden
	}
	if p.Status == api.PollStatusClosed {
		return api.Poll{}, api.ErrPollClosed
	}
	p.Status = api.PollStatusClosed
	p.ClosedAt = now
	p.UpdatedAt = now
	m.polls[pollID] = p
	return p, nil
}
func (m *memStore) ListPollVoters(_ context.Context, pollID string, _, _ int) ([]api.PollVote, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.polls[pollID]
	if !ok {
		return nil, 0, api.ErrNotFound
	}
	if p.Anonymous {
		return nil, 0, api.ErrPollAnonymous
	}
	var out []api.PollVote
	for _, v := range m.pollVotes {
		if v.PollID == pollID {
			out = append(out, v)
		}
	}
	return out, int64(len(out)), nil
}

func (m *memStore) CreateDebate(_ context.Context, in api.CreateDebateInput) (api.Debate, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id := m.nextID("debate")
	d := api.Debate{
		DebateID: id, CreatorAccountID: in.CreatorAccountID, CreatorUID: in.CreatorUID,
		Title: in.Title, Description: in.Description, RedLabel: in.RedLabel, BlueLabel: in.BlueLabel,
		Status: api.DebateStatusOpen, ClosesAt: in.ClosesAt, CreatedAt: in.Now, UpdatedAt: in.Now,
	}
	m.debates[id] = d
	return d, nil
}
func (m *memStore) ListDebates(_ context.Context, q api.ListDebatesQuery) ([]api.Debate, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []api.Debate
	for _, d := range m.debates {
		if q.Status != "" && d.Status != q.Status {
			continue
		}
		out = append(out, d)
	}
	return out, int64(len(out)), nil
}
func (m *memStore) GetDebate(_ context.Context, id string) (api.Debate, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.debates[id]
	if !ok {
		return api.Debate{}, api.ErrNotFound
	}
	return d, nil
}
func (m *memStore) BatchGetDebates(_ context.Context, ids []string) (map[string]api.Debate, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]api.Debate{}
	for _, id := range ids {
		if d, ok := m.debates[id]; ok {
			out[id] = d
		}
	}
	return out, nil
}
func (m *memStore) SettleDebate(_ context.Context, debateID, actor string, isAdmin bool, winner string, now int64) (api.Debate, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.debates[debateID]
	if !ok {
		return api.Debate{}, api.ErrNotFound
	}
	if !isAdmin && d.CreatorAccountID != actor {
		return api.Debate{}, api.ErrForbidden
	}
	if d.Status == api.DebateStatusSettled {
		return api.Debate{}, api.ErrDebateAlreadySettled
	}
	if winner == "" {
		switch {
		case d.RedCount > d.BlueCount:
			winner = api.StanceRed
		case d.BlueCount > d.RedCount:
			winner = api.StanceBlue
		default:
			winner = api.WinnerDraw
		}
	}
	d.Status = api.DebateStatusSettled
	d.WinnerStance = winner
	d.SettledAt = now
	d.UpdatedAt = now
	m.debates[debateID] = d
	return d, nil
}
func (m *memStore) GetDebateStance(_ context.Context, debateID, accountID string) (api.DebateStance, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.stances[debateID+":"+accountID]
	return st, ok, nil
}
func (m *memStore) PickDebateStance(_ context.Context, in api.PickStanceInput) (api.PickStanceResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.debates[in.DebateID]
	if !ok {
		return api.PickStanceResult{}, api.ErrNotFound
	}
	if d.Status != api.DebateStatusOpen || (d.ClosesAt > 0 && in.Now >= d.ClosesAt) {
		return api.PickStanceResult{}, api.ErrDebateClosed
	}
	sk := in.DebateID + ":" + in.AccountID
	existing, found := m.stances[sk]
	if !found {
		st := api.DebateStance{DebateID: in.DebateID, AccountID: in.AccountID, UID: in.UID, Stance: in.Stance, SwitchedAt: in.Now, CreatedAt: in.Now, UpdatedAt: in.Now}
		m.stances[sk] = st
		if in.Stance == api.StanceRed {
			d.RedCount++
		} else {
			d.BlueCount++
		}
		d.UpdatedAt = in.Now
		m.debates[in.DebateID] = d
		return api.PickStanceResult{Debate: d, Stance: st}, nil
	}
	if existing.Stance == in.Stance {
		return api.PickStanceResult{Debate: d, Stance: existing, PreviousStance: existing.Stance}, nil
	}
	cdMs := int64(in.CooldownMinutes) * 60 * 1000
	if cdMs > 0 && in.Now-existing.SwitchedAt < cdMs {
		rem := int((cdMs - (in.Now - existing.SwitchedAt) + 999) / 1000)
		if rem < 1 {
			rem = 1
		}
		return api.PickStanceResult{}, &api.CooldownError{RetryAfterSeconds: rem}
	}
	prev := existing.Stance
	if in.Stance == api.StanceRed {
		d.RedCount++
		d.BlueCount--
	} else {
		d.BlueCount++
		d.RedCount--
	}
	existing.Stance = in.Stance
	existing.SwitchedAt = in.Now
	existing.UpdatedAt = in.Now
	m.stances[sk] = existing
	d.UpdatedAt = in.Now
	m.debates[in.DebateID] = d
	return api.PickStanceResult{Debate: d, Stance: existing, Switched: true, PreviousStance: prev}, nil
}
func (m *memStore) CreateDebateComment(_ context.Context, in api.CreateDebateCommentInput) (api.DebateComment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.debates[in.DebateID]
	if !ok {
		return api.DebateComment{}, api.ErrNotFound
	}
	if d.Status != api.DebateStatusOpen {
		return api.DebateComment{}, api.ErrDebateClosed
	}
	picked, has := m.stances[in.DebateID+":"+in.AccountID]
	if !has {
		return api.DebateComment{}, api.ErrDebateStanceRequired
	}
	st := in.Stance
	if st == "" {
		st = picked.Stance
	} else if st != picked.Stance {
		return api.DebateComment{}, api.ErrDebateStanceMismatch
	}
	c := api.DebateComment{CommentID: m.nextID("cmt"), DebateID: in.DebateID, AccountID: in.AccountID, UID: in.UID, Stance: st, Body: in.Body, CreatedAt: in.Now}
	m.comments = append(m.comments, c)
	return c, nil
}
func (m *memStore) ListDebateComments(_ context.Context, debateID, stance string, _, _ int) ([]api.DebateComment, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.debates[debateID]; !ok {
		return nil, 0, api.ErrNotFound
	}
	var out []api.DebateComment
	for _, c := range m.comments {
		if c.DebateID == debateID && (stance == "" || c.Stance == stance) {
			out = append(out, c)
		}
	}
	return out, int64(len(out)), nil
}
func (m *memStore) CreateDebateDanmaku(_ context.Context, in api.CreateDebateDanmakuInput) (api.DebateDanmaku, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.debates[in.DebateID]
	if !ok {
		return api.DebateDanmaku{}, api.ErrNotFound
	}
	if d.Status != api.DebateStatusOpen {
		return api.DebateDanmaku{}, api.ErrDebateClosed
	}
	picked, has := m.stances[in.DebateID+":"+in.AccountID]
	if !has {
		return api.DebateDanmaku{}, api.ErrDebateStanceRequired
	}
	st := in.Stance
	if st == "" {
		st = picked.Stance
	} else if st != picked.Stance {
		return api.DebateDanmaku{}, api.ErrDebateStanceMismatch
	}
	dm := api.DebateDanmaku{DanmakuID: m.nextID("dm"), DebateID: in.DebateID, AccountID: in.AccountID, UID: in.UID, Stance: st, Text: in.Text, Color: in.Color, CreatedAt: in.Now}
	m.danmaku = append(m.danmaku, dm)
	return dm, nil
}
func (m *memStore) ListDebateDanmaku(_ context.Context, debateID, stance string, _ int) ([]api.DebateDanmaku, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.debates[debateID]; !ok {
		return nil, api.ErrNotFound
	}
	var out []api.DebateDanmaku
	for _, dm := range m.danmaku {
		if dm.DebateID == debateID && (stance == "" || dm.Stance == stance) {
			out = append(out, dm)
		}
	}
	return out, nil
}

func (m *memStore) CreateForm(_ context.Context, in api.CreateFormInput) (api.Form, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id := m.nextID("form")
	f := api.Form{
		FormID: id, OwnerAccountID: in.OwnerAccountID, OwnerUID: in.OwnerUID, Kind: in.Kind,
		Title: in.Title, Description: in.Description, Questions: in.Questions, MaxQuota: in.MaxQuota,
		OnePerUser: in.OnePerUser || in.Kind == api.FormKindEventRegistration,
		OpensAt: in.OpensAt, ClosesAt: in.ClosesAt, Status: api.FormStatusOpen, CreatedAt: in.Now, UpdatedAt: in.Now,
	}
	m.forms[id] = f
	return f, nil
}
func (m *memStore) ListForms(_ context.Context, q api.ListFormsQuery) ([]api.Form, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []api.Form
	for _, f := range m.forms {
		if q.Kind != "" && f.Kind != q.Kind {
			continue
		}
		if q.Status != "" && f.Status != q.Status {
			continue
		}
		out = append(out, f)
	}
	return out, int64(len(out)), nil
}
func (m *memStore) GetForm(_ context.Context, formID string) (api.Form, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	f, ok := m.forms[formID]
	if !ok {
		return api.Form{}, api.ErrNotFound
	}
	return f, nil
}
func (m *memStore) BatchGetForms(_ context.Context, ids []string) (map[string]api.Form, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]api.Form{}
	for _, id := range ids {
		if f, ok := m.forms[id]; ok {
			out[id] = f
		}
	}
	return out, nil
}
func (m *memStore) PatchForm(_ context.Context, in api.PatchFormInput) (api.Form, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	f, ok := m.forms[in.FormID]
	if !ok {
		return api.Form{}, api.ErrNotFound
	}
	if !in.IsAdmin && f.OwnerAccountID != in.ActorAccountID {
		return api.Form{}, api.ErrForbidden
	}
	if in.Title != nil {
		f.Title = *in.Title
	}
	if in.MaxQuota != nil {
		if *in.MaxQuota > 0 && *in.MaxQuota < f.RegisteredCount {
			return api.Form{}, api.ErrInvalidInput
		}
		f.MaxQuota = *in.MaxQuota
	}
	f.UpdatedAt = in.Now
	m.forms[in.FormID] = f
	return f, nil
}
func (m *memStore) CloseForm(_ context.Context, formID, actor string, isAdmin bool, now int64) (api.Form, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	f, ok := m.forms[formID]
	if !ok {
		return api.Form{}, api.ErrNotFound
	}
	if !isAdmin && f.OwnerAccountID != actor {
		return api.Form{}, api.ErrForbidden
	}
	if f.Status == api.FormStatusClosed {
		return api.Form{}, api.ErrFormClosed
	}
	f.Status = api.FormStatusClosed
	f.ClosedAt = now
	f.UpdatedAt = now
	m.forms[formID] = f
	return f, nil
}
func (m *memStore) SubmitForm(_ context.Context, in api.SubmitFormInput) (api.Form, api.FormSubmission, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	f, ok := m.forms[in.FormID]
	if !ok {
		return api.Form{}, api.FormSubmission{}, api.ErrNotFound
	}
	if f.Status != api.FormStatusOpen || (f.ClosesAt > 0 && in.Now >= f.ClosesAt) {
		return api.Form{}, api.FormSubmission{}, api.ErrFormClosed
	}
	if f.OpensAt > 0 && in.Now < f.OpensAt {
		return api.Form{}, api.FormSubmission{}, api.ErrFormNotOpenYet
	}
	enforceOne := f.OnePerUser || f.Kind == api.FormKindEventRegistration
	if enforceOne {
		for _, s := range m.submissions {
			if s.FormID == in.FormID && s.AccountID == in.AccountID && s.Status == api.SubmissionStatusSubmitted {
				return api.Form{}, api.FormSubmission{}, api.ErrFormAlreadySubmitted
			}
		}
	}
	if f.MaxQuota > 0 && f.RegisteredCount >= f.MaxQuota {
		return api.Form{}, api.FormSubmission{}, api.ErrQuotaExhausted
	}
	f.RegisteredCount++
	f.SubmissionCount++
	f.UpdatedAt = in.Now
	m.forms[in.FormID] = f
	sub := api.FormSubmission{
		SubmissionID: m.nextID("sub"), FormID: in.FormID, AccountID: in.AccountID, UID: in.UID,
		Status: api.SubmissionStatusSubmitted, EnforceOnePerUser: enforceOne, Answers: in.Answers,
		CreatedAt: in.Now, UpdatedAt: in.Now,
	}
	m.submissions[sub.SubmissionID] = sub
	return f, sub, nil
}
func (m *memStore) GetActiveFormSubmission(_ context.Context, formID, accountID string) (api.FormSubmission, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, s := range m.submissions {
		if s.FormID == formID && s.AccountID == accountID && s.Status == api.SubmissionStatusSubmitted {
			return s, true, nil
		}
	}
	return api.FormSubmission{}, false, nil
}
func (m *memStore) ListFormSubmissions(_ context.Context, formID, status string, _, _ int) ([]api.FormSubmission, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []api.FormSubmission
	for _, s := range m.submissions {
		if s.FormID == formID && (status == "" || s.Status == status) {
			out = append(out, s)
		}
	}
	return out, int64(len(out)), nil
}
func (m *memStore) ListFormSubmissionsForExport(_ context.Context, formID string, _ int) ([]api.FormSubmission, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []api.FormSubmission
	for _, s := range m.submissions {
		if s.FormID == formID && s.Status == api.SubmissionStatusSubmitted {
			out = append(out, s)
		}
	}
	return out, nil
}
func (m *memStore) CancelFormSubmission(_ context.Context, formID, accountID string, now int64) (api.Form, api.FormSubmission, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	f, ok := m.forms[formID]
	if !ok {
		return api.Form{}, api.FormSubmission{}, api.ErrNotFound
	}
	if f.Status != api.FormStatusOpen {
		return api.Form{}, api.FormSubmission{}, api.ErrFormClosed
	}
	for id, s := range m.submissions {
		if s.FormID == formID && s.AccountID == accountID && s.Status == api.SubmissionStatusSubmitted {
			s.Status = api.SubmissionStatusCanceled
			s.CanceledAt = now
			s.UpdatedAt = now
			m.submissions[id] = s
			if f.RegisteredCount > 0 {
				f.RegisteredCount--
			}
			f.UpdatedAt = now
			m.forms[formID] = f
			return f, s, nil
		}
	}
	return api.Form{}, api.FormSubmission{}, api.ErrNotFound
}
func (m *memStore) CreateFormExport(_ context.Context, formID, owner string, now int64) (api.FormExport, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec := api.FormExport{ExportID: m.nextID("exp"), FormID: formID, OwnerAccountID: owner, Status: api.ExportStatusPending, CreatedAt: now, UpdatedAt: now}
	m.exports[rec.ExportID] = rec
	return rec, nil
}
func (m *memStore) SetFormExportJob(_ context.Context, exportID, jobID string, now int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec := m.exports[exportID]
	rec.JobID = jobID
	rec.UpdatedAt = now
	m.exports[exportID] = rec
	return nil
}
func (m *memStore) GetFormExport(_ context.Context, formID, exportID, owner string) (api.FormExport, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.exports[exportID]
	if !ok || rec.FormID != formID || rec.OwnerAccountID != owner {
		return api.FormExport{}, api.ErrNotFound
	}
	return rec, nil
}
func (m *memStore) GetFormExportByID(_ context.Context, exportID string) (api.FormExport, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.exports[exportID]
	if !ok {
		return api.FormExport{}, api.ErrNotFound
	}
	return rec, nil
}
func (m *memStore) MarkFormExportRunning(_ context.Context, exportID string, now int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec := m.exports[exportID]
	rec.Status = api.ExportStatusRunning
	rec.UpdatedAt = now
	m.exports[exportID] = rec
	return nil
}
func (m *memStore) CompleteFormExport(_ context.Context, exportID, objectKey, contentType string, rowCount, sizeBytes, now int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec := m.exports[exportID]
	rec.Status = api.ExportStatusCompleted
	rec.ObjectKey = objectKey
	rec.ContentType = contentType
	rec.RowCount = rowCount
	rec.SizeBytes = sizeBytes
	rec.CompletedAt = now
	rec.UpdatedAt = now
	m.exports[exportID] = rec
	return nil
}
func (m *memStore) FailFormExport(_ context.Context, exportID, reason string, now int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec := m.exports[exportID]
	rec.Status = api.ExportStatusFailed
	rec.ErrorReason = reason
	rec.UpdatedAt = now
	m.exports[exportID] = rec
	return nil
}

func (m *memStore) CreateRemix(_ context.Context, in api.CreateRemixInput) (api.RemixNode, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ck := in.WorkKind + ":" + in.WorkID
	pk := in.ParentKind + ":" + in.ParentID
	if ck == pk {
		return api.RemixNode{}, api.ErrRemixCycle
	}
	parent, pExists := m.remixes[pk]
	var rootKind, rootID string
	var anc []string
	var depth int
	if pExists {
		if slices.Contains(parent.Ancestors, ck) {
			return api.RemixNode{}, api.ErrRemixCycle
		}
		rootKind, rootID = parent.RootKind, parent.RootID
		anc = append(slices.Clone(parent.Ancestors), pk)
		depth = parent.Depth + 1
	} else {
		rootKind, rootID = in.ParentKind, in.ParentID
		anc = []string{pk}
		depth = 1
		parent = api.RemixNode{
			WorkKind: in.ParentKind, WorkID: in.ParentID, RootKind: in.ParentKind, RootID: in.ParentID,
			Ancestors: []string{}, Depth: 0, RemixType: api.RemixTypeRoot, CreatedAt: in.Now, UpdatedAt: in.Now,
		}
	}
	if in.MaxRemixDepth > 0 && depth > in.MaxRemixDepth {
		return api.RemixNode{}, api.ErrRemixDepthExceeded
	}
	if existing, ok := m.remixes[ck]; ok && existing.ParentKind != "" {
		return api.RemixNode{}, api.ErrRemixAlreadyLinked
	}
	node := api.RemixNode{
		WorkKind: in.WorkKind, WorkID: in.WorkID, RootKind: rootKind, RootID: rootID,
		ParentKind: in.ParentKind, ParentID: in.ParentID, Ancestors: anc, Depth: depth,
		RemixType: in.RemixType, RelayTopic: in.RelayTopic, Note: in.Note,
		AuthorAccountID: in.AuthorAccountID, AuthorUID: in.AuthorUID,
		CreatedAt: in.Now, UpdatedAt: in.Now,
	}
	m.remixes[ck] = node
	parent.ChildCount++
	m.remixes[pk] = parent
	return node, nil
}
func (m *memStore) DeleteRemix(_ context.Context, workKind, workID, actor string, isAdmin bool, _ int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	ck := workKind + ":" + workID
	n, ok := m.remixes[ck]
	if !ok || n.ParentKind == "" {
		return api.ErrNotFound
	}
	if !isAdmin && n.AuthorAccountID != actor {
		return api.ErrForbidden
	}
	pk := n.ParentKind + ":" + n.ParentID
	if p, ok := m.remixes[pk]; ok && p.ChildCount > 0 {
		p.ChildCount--
		m.remixes[pk] = p
	}
	delete(m.remixes, ck)
	return nil
}
func (m *memStore) GetRemixLineage(_ context.Context, workKind, workID string, childLimit int) (api.RemixLineage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n, ok := m.remixes[workKind+":"+workID]
	if !ok {
		return api.RemixLineage{}, api.ErrNotFound
	}
	var ancs []api.RemixNode
	for _, ak := range n.Ancestors {
		if a, ok := m.remixes[ak]; ok {
			ancs = append(ancs, a)
		}
	}
	var children []api.RemixNode
	for _, cand := range m.remixes {
		if cand.ParentKind == workKind && cand.ParentID == workID {
			children = append(children, cand)
		}
	}
	hasMore := false
	if len(children) > childLimit {
		hasMore = true
		children = children[:childLimit]
	}
	return api.RemixLineage{Ancestors: ancs, Node: n, Children: children, HasMore: hasMore}, nil
}
func (m *memStore) GetRemixTree(_ context.Context, workKind, workID string, maxDepth, maxNodes int) (api.RemixTree, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	root, ok := m.remixes[workKind+":"+workID]
	if !ok {
		return api.RemixTree{}, api.ErrNotFound
	}
	var nodes []api.RemixNode
	frontier := []api.RemixNode{root}
	truncated := false
	for d := 0; d < maxDepth && len(frontier) > 0; d++ {
		var next []api.RemixNode
		for _, p := range frontier {
			for _, cand := range m.remixes {
				if cand.ParentKind == p.WorkKind && cand.ParentID == p.WorkID {
					if len(nodes) >= maxNodes {
						truncated = true
						break
					}
					nodes = append(nodes, cand)
					next = append(next, cand)
				}
			}
		}
		frontier = next
	}
	if !truncated {
		for _, f := range frontier {
			if f.ChildCount > 0 {
				truncated = true
				break
			}
		}
	}
	return api.RemixTree{Root: root, Nodes: nodes, Truncated: truncated}, nil
}
func (m *memStore) SearchLocal(_ context.Context, kind string, q content.SearchFallbackQuery) ([]content.SearchItem, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	kw := strings.ToLower(q.Keyword)
	var out []content.SearchItem
	switch kind {
	case "poll":
		for _, p := range m.polls {
			if kw == "" || strings.Contains(strings.ToLower(p.Title), kw) {
				out = append(out, content.SearchItem{Kind: "poll", ID: p.PollID, Title: p.Title})
			}
		}
	case "debate":
		for _, d := range m.debates {
			if kw == "" || strings.Contains(strings.ToLower(d.Title), kw) {
				out = append(out, content.SearchItem{Kind: "debate", ID: d.DebateID, Title: d.Title})
			}
		}
	case "form":
		for _, f := range m.forms {
			if kw == "" || strings.Contains(strings.ToLower(f.Title), kw) {
				out = append(out, content.SearchItem{Kind: "form", ID: f.FormID, Title: f.Title})
			}
		}
	}
	return out, nil
}
func (m *memStore) ExportAccountData(_ context.Context, accountID string) (api.ExportBundle, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var b api.ExportBundle
	for _, p := range m.polls {
		if p.CreatorAccountID == accountID {
			b.Polls = append(b.Polls, p)
		}
	}
	for _, s := range m.submissions {
		if s.AccountID == accountID {
			b.FormSubmissions = append(b.FormSubmissions, s)
		}
	}
	return b, nil
}
func (m *memStore) CleanupAccountData(_ context.Context, accountID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, s := range m.submissions {
		if s.AccountID == accountID {
			s.AccountID = "deleted:" + accountID
			s.Answers = map[string]any{}
			m.submissions[id] = s
		}
	}
	return nil
}

type routeMux struct {
	mux *http.ServeMux
}

func (r *routeMux) AddRoute(rt transport.Route) error {
	r.mux.Handle(rt.Method+" "+rt.Path, rt.Handle)
	return nil
}

type testEnv struct {
	store    *memStore
	mux      *http.ServeMux
	clk      *testClock
	cfg      *stubRuntimeCfg
	uploads  *stubUploadSigner
	objects  *stubObjects
	jobs     *stubJobs
	realtime *stubRealtime
	embeds   *stubEmbedLookup
	audit    *stubAudit
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	st := newMemStore()
	clk := &testClock{now: time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)}
	cfg := &stubRuntimeCfg{}
	uploads := &stubUploadSigner{}
	objs := &stubObjects{}
	jb := &stubJobs{}
	rt := &stubRealtime{}
	emb := &stubEmbedLookup{
		cards: map[string]content.EmbedCard{
			"video:root-1":  {Kind: "video", ID: "root-1", Title: "Original PV", AuthorUID: 10, Available: true},
			"video:child-1": {Kind: "video", ID: "child-1", Title: "Vocaloid Cover", AuthorUID: 20, Available: true},
		},
	}
	aud := &stubAudit{}
	accs := &stubAccounts{
		byID: map[string]AccountSummary{
			"mod-1": {AccountID: "mod-1", UID: 999, Roles: []string{"moderator"}},
		},
	}
	rm := &routeMux{mux: http.NewServeMux()}
	err := Handlers{
		Store:         st,
		Accounts:      accs,
		PurposeUpload: uploads,
		Objects:       objs,
		Jobs:          jb,
		Realtime:      rt,
		Embeds:        emb,
		RuntimeCfg:    cfg,
		Guard:         &headerPrincipalGuard{},
		Responder:     testResponder{},
		Audit:         aud,
		Clock:         clk,
	}.Register(rm)
	if err != nil {
		t.Fatalf("Register routes: %v", err)
	}
	return &testEnv{
		store: st, mux: rm.mux, clk: clk, cfg: cfg, uploads: uploads,
		objects: objs, jobs: jb, realtime: rt, embeds: emb, audit: aud,
	}
}

func (e *testEnv) do(method, path, account string, uid int64, body any) *httptest.ResponseRecorder {
	var rdr io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		rdr = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, rdr)
	if account != "" {
		req.Header.Set("X-Test-Account", account)
		req.Header.Set("X-Test-UID", strconv.FormatInt(uid, 10))
	}
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, req)
	return rec
}

func decodeData[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var env struct {
		Data T `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode response body %s: %v", rec.Body.String(), err)
	}
	return env.Data
}

func decodeErrCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var env struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode error body %s: %v", rec.Body.String(), err)
	}
	return env.Error.Code
}

func TestPollsHideBeforeVoteAnonymousAndDoubleVoteHTTP(t *testing.T) {
	env := newTestEnv(t)

	// 1. Direct upload session for poll-image.
	rec := env.do(http.MethodPost, "/api/v1/polls/image-upload-sessions", "creator-1", 10, map[string]any{
		"contentType": "image/png",
	})
	if rec.Code != http.StatusCreated || env.uploads.lastPurpose != "poll-image" {
		t.Fatalf("image upload session: status=%d purpose=%q body=%s", rec.Code, env.uploads.lastPurpose, rec.Body.String())
	}
	grant := decodeData[uploadSessionDTO](t, rec)

	// 2. Create anonymous + hideResultsBeforeVote multi-choice poll.
	rec = env.do(http.MethodPost, "/api/v1/polls", "creator-1", 10, map[string]any{
		"title":                 "Best Opening",
		"selectionMode":         "multiple",
		"minChoices":            1,
		"maxChoices":            2,
		"anonymous":             true,
		"hideResultsBeforeVote": true,
		"options": []map[string]any{
			{"optionId": "a", "text": "OP 1", "imageKey": grant.AssetKey},
			{"optionId": "b", "text": "OP 2"},
			{"optionId": "c", "text": "OP 3"},
		},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create poll: %d %s", rec.Code, rec.Body.String())
	}
	created := decodeData[pollDTO](t, rec)

	// 3. Voter 1 votes for options a & b.
	rec = env.do(http.MethodPost, "/api/v1/polls/"+created.PollID+"/vote", "voter-1", 21, map[string]any{
		"optionIds": []string{"a", "b"},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("vote: %d %s", rec.Code, rec.Body.String())
	}
	voted := decodeData[pollDTO](t, rec)
	if !voted.ResultsVisible || voted.TotalVoters != 1 || voted.TotalVotes != 2 || len(voted.MyChoices) != 2 {
		t.Fatalf("unexpected voted poll state: %+v", voted)
	}

	// 4. Voter 1 double-vote rejected with 409 cocreate.poll_already_voted.
	rec = env.do(http.MethodPost, "/api/v1/polls/"+created.PollID+"/vote", "voter-1", 21, map[string]any{
		"optionIds": []string{"c"},
	})
	if rec.Code != http.StatusConflict || decodeErrCode(t, rec) != "cocreate.poll_already_voted" {
		t.Fatalf("expected 409 poll_already_voted, got %d %s", rec.Code, rec.Body.String())
	}

	// 5. Unvoted viewer sees resultsVisible=false and zeroed counts.
	rec = env.do(http.MethodGet, "/api/v1/polls/"+created.PollID, "voter-2", 22, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("get poll unvoted: %d %s", rec.Code, rec.Body.String())
	}
	hidden := decodeData[pollDTO](t, rec)
	if hidden.ResultsVisible || hidden.TotalVoters != 0 || hidden.Options[0].VoteCount != 0 {
		t.Fatalf("expected hidden tallies before vote, got %+v", hidden)
	}

	// 6. Anonymous poll rejects voters list with 403 cocreate.poll_anonymous (even for creator!).
	rec = env.do(http.MethodGet, "/api/v1/polls/"+created.PollID+"/voters", "creator-1", 10, nil)
	if rec.Code != http.StatusForbidden || decodeErrCode(t, rec) != "cocreate.poll_anonymous" {
		t.Fatalf("expected 403 cocreate.poll_anonymous, got %d %s", rec.Code, rec.Body.String())
	}

	// 7. Creator closes poll -> unvoted viewer can now see final tallies!
	rec = env.do(http.MethodPost, "/api/v1/polls/"+created.PollID+"/close", "creator-1", 10, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("close poll: %d %s", rec.Code, rec.Body.String())
	}
	rec = env.do(http.MethodGet, "/api/v1/polls/"+created.PollID, "voter-2", 22, nil)
	afterClose := decodeData[pollDTO](t, rec)
	if !afterClose.ResultsVisible || afterClose.TotalVoters != 1 || afterClose.Options[0].VoteCount != 1 {
		t.Fatalf("expected visible tallies after close, got %+v", afterClose)
	}
}

func TestDebateStanceCooldownDanmakuAndRealtimePublishHTTP(t *testing.T) {
	env := newTestEnv(t)

	rec := env.do(http.MethodPost, "/api/v1/debates", "host-1", 10, map[string]any{
		"title":     "Tabs vs Spaces",
		"redLabel":  "Tabs",
		"blueLabel": "Spaces",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create debate: %d %s", rec.Code, rec.Body.String())
	}
	d := decodeData[debateDTO](t, rec)

	// Comment before picking stance -> 409 cocreate.debate_stance_required.
	rec = env.do(http.MethodPost, "/api/v1/debates/"+d.DebateID+"/comments", "u-1", 21, map[string]any{"body": "Tabs!"})
	if rec.Code != http.StatusConflict || decodeErrCode(t, rec) != "cocreate.debate_stance_required" {
		t.Fatalf("expected 409 debate_stance_required, got %d %s", rec.Code, rec.Body.String())
	}

	// Pick red stance -> publishes realtime debate.stance_score to room:debate_<id>.
	rec = env.do(http.MethodPut, "/api/v1/debates/"+d.DebateID+"/stance", "u-1", 21, map[string]any{"stance": "red"})
	if rec.Code != http.StatusOK {
		t.Fatalf("pick red: %d %s", rec.Code, rec.Body.String())
	}
	picked := decodeData[pickDebateStanceDTO](t, rec)
	if picked.Stance != "red" || picked.Debate.RedCount != 1 || picked.Debate.BlueCount != 0 {
		t.Fatalf("unexpected pick state: %+v", picked)
	}

	// Immediate switch to blue rejected by default 60m cooldown -> 429 cocreate.debate_switch_cooldown.
	rec = env.do(http.MethodPut, "/api/v1/debates/"+d.DebateID+"/stance", "u-1", 21, map[string]any{"stance": "blue"})
	if rec.Code != http.StatusTooManyRequests || decodeErrCode(t, rec) != "cocreate.debate_switch_cooldown" {
		t.Fatalf("expected 429 debate_switch_cooldown, got %d %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("expected Retry-After header on switch cooldown")
	}

	// Advance clock 61 minutes -> switch succeeds and atomically swaps counts!
	env.clk.Advance(61 * time.Minute)
	rec = env.do(http.MethodPut, "/api/v1/debates/"+d.DebateID+"/stance", "u-1", 21, map[string]any{"stance": "blue"})
	if rec.Code != http.StatusOK {
		t.Fatalf("switch to blue after cooldown: %d %s", rec.Code, rec.Body.String())
	}
	switched := decodeData[pickDebateStanceDTO](t, rec)
	if !switched.Switched || switched.PreviousStance != "red" || switched.Debate.RedCount != 0 || switched.Debate.BlueCount != 1 {
		t.Fatalf("unexpected switch state: %+v", switched)
	}

	// Post danmaku in blue pool -> publishes debate.danmaku to room:debate_<id>.
	rec = env.do(http.MethodPost, "/api/v1/debates/"+d.DebateID+"/danmaku", "u-1", 21, map[string]any{
		"text":  "Spaces forever!",
		"color": "#3399FF",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create danmaku: %d %s", rec.Code, rec.Body.String())
	}

	// Wrong stance on comment -> 403 cocreate.debate_stance_mismatch.
	rec = env.do(http.MethodPost, "/api/v1/debates/"+d.DebateID+"/comments", "u-1", 21, map[string]any{
		"stance": "red",
		"body":   "Trying to post in red pool",
	})
	if rec.Code != http.StatusForbidden || decodeErrCode(t, rec) != "cocreate.debate_stance_mismatch" {
		t.Fatalf("expected 403 debate_stance_mismatch, got %d %s", rec.Code, rec.Body.String())
	}

	// Settle debate -> auto picks blue winner and broadcasts score frame.
	rec = env.do(http.MethodPost, "/api/v1/debates/"+d.DebateID+"/settle", "host-1", 10, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("settle debate: %d %s", rec.Code, rec.Body.String())
	}
	settled := decodeData[debateDTO](t, rec)
	if settled.Status != "settled" || settled.WinnerStance != "blue" {
		t.Fatalf("unexpected settled state: %+v", settled)
	}

	// Verify realtime frames published to "room:debate_" + debateId.
	wantRoom := "room:debate_" + d.DebateID
	var hasScore, hasDanmaku bool
	for _, f := range env.realtime.frames {
		if f.Room != wantRoom {
			t.Fatalf("realtime room = %q, want %q", f.Room, wantRoom)
		}
		if f.Event == debateEventStanceScore {
			hasScore = true
		}
		if f.Event == debateEventDanmaku {
			hasDanmaku = true
		}
	}
	if !hasScore || !hasDanmaku {
		t.Fatalf("expected both score and danmaku realtime frames, got %+v", env.realtime.frames)
	}
}

func TestFormsQuotaCancelAndAsyncCSVExportHTTP(t *testing.T) {
	env := newTestEnv(t)

	// 1. Create event registration form with maxQuota=1.
	rec := env.do(http.MethodPost, "/api/v1/forms", "owner-1", 10, map[string]any{
		"kind":     "event_registration",
		"title":    "Live Meetup",
		"maxQuota": 1,
		"questions": []map[string]any{
			{"questionId": "nick", "type": "text", "label": "Nickname", "required": true, "maxLength": 40},
			{"questionId": "score", "type": "rating", "label": "Rating", "required": true, "min": 1, "max": 5},
		},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create form: %d %s", rec.Code, rec.Body.String())
	}
	form := decodeData[formDTO](t, rec)

	// 2. Invalid answer -> 422 cocreate.form_invalid_answers.
	rec = env.do(http.MethodPost, "/api/v1/forms/"+form.FormID+"/submissions", "u-1", 21, map[string]any{
		"answers": map[string]any{"nick": "=HYPERLINK(\"http://bad\")", "score": 99},
	})
	if rec.Code != http.StatusUnprocessableEntity || decodeErrCode(t, rec) != "cocreate.form_invalid_answers" {
		t.Fatalf("expected 422 form_invalid_answers, got %d %s", rec.Code, rec.Body.String())
	}

	// 3. Valid registration takes sole slot.
	rec = env.do(http.MethodPost, "/api/v1/forms/"+form.FormID+"/submissions", "u-1", 21, map[string]any{
		"answers": map[string]any{"nick": "=SUM(1,1)", "score": 5},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("submit form: %d %s", rec.Code, rec.Body.String())
	}

	// 4. Second user hits 409 cocreate.quota_exhausted.
	rec = env.do(http.MethodPost, "/api/v1/forms/"+form.FormID+"/submissions", "u-2", 22, map[string]any{
		"answers": map[string]any{"nick": "Bob", "score": 4},
	})
	if rec.Code != http.StatusConflict || decodeErrCode(t, rec) != "cocreate.quota_exhausted" {
		t.Fatalf("expected 409 quota_exhausted, got %d %s", rec.Code, rec.Body.String())
	}

	// 5. User 1 cancels -> frees slot -> User 2 succeeds!
	rec = env.do(http.MethodDelete, "/api/v1/forms/"+form.FormID+"/my-submission", "u-1", 21, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("cancel submission: %d %s", rec.Code, rec.Body.String())
	}
	rec = env.do(http.MethodPost, "/api/v1/forms/"+form.FormID+"/submissions", "u-2", 22, map[string]any{
		"answers": map[string]any{"nick": "=CMD|' /C calc'!A0", "score": 5},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("second user submit after cancel: %d %s", rec.Code, rec.Body.String())
	}

	// 6. Non-owner export rejected with 403 cocreate.forbidden.
	rec = env.do(http.MethodPost, "/api/v1/forms/"+form.FormID+"/exports", "u-2", 22, nil)
	if rec.Code != http.StatusForbidden || decodeErrCode(t, rec) != "cocreate.forbidden" {
		t.Fatalf("expected 403 forbidden for non-owner export, got %d %s", rec.Code, rec.Body.String())
	}

	// 7. Owner enqueues heavy CSV export -> run ExportRunner -> owner polls GET for presigned download URL!
	rec = env.do(http.MethodPost, "/api/v1/forms/"+form.FormID+"/exports", "owner-1", 10, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create export: %d %s", rec.Code, rec.Body.String())
	}
	exp := decodeData[formExportDTO](t, rec)
	if len(env.jobs.enqueued) != 1 || env.jobs.enqueued[0].Queue != jobs.QueueHeavy || env.jobs.enqueued[0].Kind != api.JobKindExportFormCSV {
		t.Fatalf("unexpected heavy job enqueue: %+v", env.jobs.enqueued)
	}

	runner := &worker.ExportRunner{Store: env.store, Objects: env.objects, RuntimeCfg: env.cfg, Clock: env.clk}
	if err := runner.ProcessExport(t.Context(), exp.ExportID, nil); err != nil {
		t.Fatalf("ProcessExport: %v", err)
	}

	rec = env.do(http.MethodGet, "/api/v1/forms/"+form.FormID+"/exports/"+exp.ExportID, "owner-1", 10, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("get export: %d %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("expected Cache-Control: no-store, got %q", rec.Header().Get("Cache-Control"))
	}
	doneExp := decodeData[formExportDTO](t, rec)
	if doneExp.Status != api.ExportStatusCompleted || doneExp.DownloadURL == "" || doneExp.RowCount != 1 {
		t.Fatalf("unexpected completed export DTO: %+v", doneExp)
	}
	wantDisp := fmt.Sprintf(`attachment; filename="form-%s.csv"`, form.FormID)
	if env.objects.lastPresign.ContentDisposition != wantDisp {
		t.Fatalf("ContentDisposition = %q, want %q", env.objects.lastPresign.ContentDisposition, wantDisp)
	}
}

func TestRemixGraphCycleHydrationTreeAndDisabledSwitchHTTP(t *testing.T) {
	env := newTestEnv(t)

	// 1. Link child-1 -> root-1 and grand-1 -> child-1.
	rec := env.do(http.MethodPost, "/api/v1/remixes", "u-1", 21, map[string]any{
		"workKind": "video", "workId": "child-1",
		"parentKind": "video", "parentId": "root-1",
		"remixType": "cover", "relayTopic": "WinterRelay",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create remix 1: %d %s", rec.Code, rec.Body.String())
	}
	rec = env.do(http.MethodPost, "/api/v1/remixes", "u-2", 22, map[string]any{
		"workKind": "video", "workId": "grand-1",
		"parentKind": "video", "parentId": "child-1",
		"remixType": "relay",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create remix 2: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Cycle rejection: root-1 -> grand-1 -> 409 cocreate.remix_cycle!
	rec = env.do(http.MethodPost, "/api/v1/remixes", "u-1", 21, map[string]any{
		"workKind": "video", "workId": "root-1",
		"parentKind": "video", "parentId": "grand-1",
		"remixType": "response",
	})
	if rec.Code != http.StatusConflict || decodeErrCode(t, rec) != "cocreate.remix_cycle" {
		t.Fatalf("expected 409 cocreate.remix_cycle, got %d %s", rec.Code, rec.Body.String())
	}

	// 3. Lineage with embed hydration.
	rec = env.do(http.MethodGet, "/api/v1/remixes/video/child-1/lineage", "", 0, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("get lineage: %d %s", rec.Code, rec.Body.String())
	}
	lin := decodeData[remixLineageDTO](t, rec)
	if len(lin.Ancestors) != 1 || lin.Ancestors[0].WorkCard == nil || lin.Ancestors[0].WorkCard.Title != "Original PV" || len(lin.Children) != 1 {
		t.Fatalf("unexpected hydrated lineage: %+v", lin)
	}

	// 4. Bounded BFS tree with maxDepth=1 marks truncated=true because child-1 has grand-1.
	rec = env.do(http.MethodGet, "/api/v1/remixes/video/root-1/tree?maxDepth=1", "", 0, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("get tree: %d %s", rec.Code, rec.Body.String())
	}
	tree := decodeData[remixTreeDTO](t, rec)
	if !tree.Truncated || tree.TotalReturned != 1 {
		t.Fatalf("expected truncated depth-1 tree with 1 child, got %+v", tree)
	}

	// 5. Moderator can unlink grand-1; non-author non-mod gets 403.
	rec = env.do(http.MethodDelete, "/api/v1/remixes/video/grand-1", "u-1", 21, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for outsider delete remix, got %d", rec.Code)
	}
	rec = env.do(http.MethodDelete, "/api/v1/remixes/video/grand-1", "mod-1", 999, nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 for moderator delete remix, got %d %s", rec.Code, rec.Body.String())
	}

	// 6. Master runtimecfg kill switch enabled=false rejects mutations with 503 cocreate.disabled.
	env.cfg.Set("cocreate", map[string]any{"enabled": false})
	rec = env.do(http.MethodPost, "/api/v1/debates", "u-1", 21, map[string]any{
		"title": "Blocked", "redLabel": "R", "blueLabel": "B",
	})
	if rec.Code != http.StatusServiceUnavailable || decodeErrCode(t, rec) != "cocreate.disabled" {
		t.Fatalf("expected 503 cocreate.disabled, got %d %s", rec.Code, rec.Body.String())
	}

	// 7. Passive contributions smoke test (comments.targets@1, content.embed-resolvers@1, search.sources@1, dataexport, cleanup).
	env.cfg.Set("cocreate", map[string]any{"enabled": true})
	pollRes := env.do(http.MethodPost, "/api/v1/polls", "u-1", 21, map[string]any{
		"title": "Contribution Poll", "options": []map[string]any{{"text": "Yes"}, {"text": "No"}},
	})
	p := decodeData[pollDTO](t, pollRes)

	target, found, err := contributions.NewPollCommentTargetResolver(env.store, env.clk).Resolve(t.Context(), p.PollID, "", "")
	if err != nil || !found || target.Policy.Mode != "open" {
		t.Fatalf("poll comment target: %+v found=%v err=%v", target, found, err)
	}
	cards, err := contributions.NewPollEmbedResolver(env.store).BatchResolve(t.Context(), "", []string{p.PollID, "missing"})
	if err != nil || !cards[p.PollID].Available || cards["missing"].Available {
		t.Fatalf("poll embed resolver: %+v err=%v", cards, err)
	}
	hits, err := contributions.NewSearchSource(env.store, "poll").SearchLocal(t.Context(), content.SearchFallbackQuery{Keyword: "Contribution"})
	if err != nil || len(hits) != 1 {
		t.Fatalf("poll search source: %+v err=%v", hits, err)
	}
	exported, err := contributions.NewExportSource(env.store).Export(t.Context(), "u-1")
	if err != nil || !strings.Contains(string(exported), "Contribution Poll") {
		t.Fatalf("export source: %s err=%v", string(exported), err)
	}
	if err := contributions.NewCleanupHook(env.store).AnonymizeAccount(t.Context(), "u-1"); err != nil {
		t.Fatalf("cleanup hook: %v", err)
	}
	if errors.Is(api.ErrQuotaExhausted, nil) {
		t.Fatal("unreachable sanity guard")
	}
}
