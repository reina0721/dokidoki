package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/contracts/infra/geoip"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moments/api"
)

type fakeRoutes map[string]transport.Route

func (f fakeRoutes) AddRoute(r transport.Route) error { f[r.ID] = r; return nil }

type fakeClock struct{ now time.Time }

func (c fakeClock) Now() time.Time { return c.now }

type fakeGuard struct {
	principal  *access.Principal
	compliance access.ComplianceDecision
}

func (g *fakeGuard) Optional(next func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.principal) }
}
func (g *fakeGuard) RequireSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if g.principal == nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next(w, r, *g.principal)
	}
}
func (g *fakeGuard) RequireActiveSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return g.RequireSession(next)
}
func (g *fakeGuard) RequirePermission(_ string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return g.RequireSession(next)
}
func (g *fakeGuard) EvaluateCompliance(_ context.Context, p *access.Principal, rating string, youthApproved bool) (access.ComplianceDecision, error) {
	if g.compliance != (access.ComplianceDecision{}) {
		return g.compliance, nil
	}
	if rating == access.RatingAdult && (p == nil || !p.AgeVerified || p.IsMinor) {
		return access.ComplianceDecision{Allowed: false, Code: "age_restricted"}, nil
	}
	if p != nil && p.YouthMode && !youthApproved {
		return access.ComplianceDecision{Allowed: false, Code: "youth_pool_only", YouthOnly: true}, nil
	}
	return access.ComplianceDecision{Allowed: true, YouthOnly: p != nil && p.YouthMode}, nil
}
func (g *fakeGuard) CheckCompliance(w http.ResponseWriter, r *http.Request, p *access.Principal, rating string, youthApproved bool) (access.ComplianceDecision, bool) {
	d, _ := g.EvaluateCompliance(r.Context(), p, rating, youthApproved)
	if !d.Allowed {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(transport.ErrorEnvelope{Error: transport.ErrorBody{Code: "auth." + d.Code}})
		return d, false
	}
	return d, true
}

type stubResponder struct{}

func (stubResponder) OK(w http.ResponseWriter, _ *http.Request, data any, meta ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	var m *transport.Meta
	if len(meta) > 0 {
		m = meta[0]
	}
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data, Meta: m})
}
func (stubResponder) Created(w http.ResponseWriter, _ *http.Request, data any, meta ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	var m *transport.Meta
	if len(meta) > 0 {
		m = meta[0]
	}
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data, Meta: m})
}
func (stubResponder) NoContent(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}
func (stubResponder) Error(w http.ResponseWriter, _ *http.Request, spec transport.ErrorSpec) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if spec.Locale != "" {
		w.Header().Set("Content-Language", spec.Locale)
	}
	if spec.RetryAfter > 0 {
		w.Header().Set("Retry-After", "5")
	}
	w.WriteHeader(spec.Status)
	_ = json.NewEncoder(w).Encode(transport.ErrorEnvelope{
		Error: transport.ErrorBody{Code: spec.Code, Message: spec.Message, Details: spec.Details},
	})
}
func (stubResponder) Decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return false
	}
	return true
}

type fakeSigner struct {
	failPurpose string
	calls       []string
}

func (f *fakeSigner) SignDirectUpload(_ context.Context, owner, purpose, ct string, maxBytes int64) (DirectUploadGrant, error) {
	f.calls = append(f.calls, owner+":"+purpose+":"+ct)
	if purpose == f.failPurpose {
		return DirectUploadGrant{}, errors.New("signing failure")
	}
	return DirectUploadGrant{
		AssetKey:  purpose + "-" + owner + "-key",
		UploadURL: "https://uploads.example/" + purpose,
		Method:    http.MethodPut,
		Headers:   map[string]string{"Content-Type": ct},
		ExpiresAt: 1700000660000,
	}, nil
}

type fakeAssetMeta map[string]AssetMetadata

func (f fakeAssetMeta) BatchMetadata(_ context.Context, keys []string) (map[string]AssetMetadata, error) {
	out := make(map[string]AssetMetadata, len(keys))
	for _, k := range keys {
		if v, ok := f[k]; ok {
			out[k] = v
		}
	}
	return out, nil
}

type fakeEmbeds map[string]content.EmbedCard

func (f fakeEmbeds) BatchResolveEmbeds(_ context.Context, _ string, refs []content.EmbedRef) (map[string]content.EmbedCard, error) {
	out := make(map[string]content.EmbedCard, len(refs))
	for _, ref := range refs {
		k := strings.ToLower(ref.Kind) + ":" + ref.ID
		if c, ok := f[k]; ok {
			out[k] = c
		} else {
			out[k] = content.EmbedCard{Kind: ref.Kind, ID: ref.ID, Available: false, Reason: "unavailable"}
		}
	}
	return out, nil
}

type fakeProfiles struct {
	byAcct map[string]ProfileCard
	byUID  map[int64]ProfileCard
}

func (f fakeProfiles) BatchByAccountIDs(_ context.Context, ids []string) (map[string]ProfileCard, error) {
	out := map[string]ProfileCard{}
	for _, id := range ids {
		if c, ok := f.byAcct[id]; ok {
			out[id] = c
		}
	}
	return out, nil
}
func (f fakeProfiles) BatchByUIDs(_ context.Context, uids []int64) (map[int64]ProfileCard, error) {
	out := map[int64]ProfileCard{}
	for _, u := range uids {
		if c, ok := f.byUID[u]; ok {
			out[u] = c
		}
	}
	return out, nil
}

type fakePrivacy map[string]InteractionPrivacy

func (f fakePrivacy) InteractionPrivacy(_ context.Context, acct string) (InteractionPrivacy, error) {
	return f[acct], nil
}

type fakeFollowing map[[2]string]bool

func (f fakeFollowing) IsFollowing(_ context.Context, a, b string) (bool, error) {
	return f[[2]string{a, b}], nil
}

type fakeMutual map[[2]string]bool

func (f fakeMutual) IsMutual(_ context.Context, a, b string) (bool, error) {
	return f[[2]string{a, b}] || f[[2]string{b, a}], nil
}
func (f fakeMutual) FollowedSince(context.Context, string, string) (int64, bool, error) {
	return 0, false, nil
}

type fakeGroups map[string]map[string]bool

func (f fakeGroups) IsMemberOfAny(_ context.Context, owner string, groups []string, member string) (bool, error) {
	for _, g := range groups {
		if f[owner+":"+g][member] {
			return true, nil
		}
	}
	return false, nil
}

type fakeBlocking map[[2]string]bool

func (f fakeBlocking) BlockRelations(_ context.Context, a, b string, _ int64) (bool, bool, bool, error) {
	return f[[2]string{a, b}], f[[2]string{b, a}], false, nil
}

type fakeContentPolicy struct {
	blockedAuthors []string
	blockedTags    []float64
	blockedWord    string
}

func (f fakeContentPolicy) ForAccount(_ context.Context, viewer string) (BlockRuleSet, error) {
	ptrs := make([]*string, 0, len(f.blockedAuthors))
	for i := range f.blockedAuthors {
		ptrs = append(ptrs, &f.blockedAuthors[i])
	}
	return BlockRuleSet{Viewer: viewer, Authors: ptrs, Tags: slices.Clone(f.blockedTags)}, nil
}
func (f fakeContentPolicy) TextFilter(context.Context, string) (func(string) bool, error) {
	if f.blockedWord == "" {
		return nil, nil
	}
	return func(s string) bool { return strings.Contains(s, f.blockedWord) }, nil
}

type fakePeer struct{ ip string }

func (f fakePeer) ClientIP(*http.Request) (netip.Addr, bool) {
	if f.ip == "" {
		return netip.Addr{}, false
	}
	a, err := netip.ParseAddr(f.ip)
	return a, err == nil
}
func (f fakePeer) SanitizeIP(a netip.Addr) string { return geoip.SanitizeAddr(a) }

type fakeGeoIP map[string]geoip.Location

func (f fakeGeoIP) LookupIP(_ context.Context, addr netip.Addr, _ []string) (geoip.Location, bool, error) {
	loc, ok := f[addr.String()]
	return loc, ok, nil
}

type fakeAudit struct{ events []audit.Event }

func (f *fakeAudit) Record(_ context.Context, ev audit.Event) error {
	f.events = append(f.events, ev)
	return nil
}

type memStore struct {
	moments map[string]api.Moment
	likes   map[string]map[string]bool
	seq     int
}

func newMemStore() *memStore {
	return &memStore{moments: map[string]api.Moment{}, likes: map[string]map[string]bool{}}
}

func (m *memStore) Create(_ context.Context, in api.CreateInput) (api.Moment, error) {
	m.seq++
	id := "mom-" + string(rune('a'+m.seq))
	var rp *api.RepostInfo
	if in.Repost != nil {
		parent, ok := m.moments[in.Repost.ParentMomentID]
		if !ok || parent.Status != api.StatusPublished {
			return api.Moment{}, api.ErrRepostTargetUnavailable
		}
		if parent.Visibility == api.VisibilityPrivate {
			return api.Moment{}, api.ErrRepostForbidden
		}
		rootID := parent.MomentID
		if parent.Repost != nil && parent.Repost.RootMomentID != "" {
			rootID = parent.Repost.RootMomentID
		}
		rp = &api.RepostInfo{Mode: in.Repost.Mode, ParentMomentID: parent.MomentID, RootMomentID: rootID}
		parent.RepostCount++
		m.moments[parent.MomentID] = parent
		if rootID != parent.MomentID {
			root := m.moments[rootID]
			root.RepostCount++
			m.moments[rootID] = root
		}
	}
	doc := api.Moment{
		MomentID:                    id,
		AuthorAccountID:             in.AuthorAccountID,
		AuthorUID:                   in.AuthorUID,
		Kind:                        in.Kind,
		Title:                       in.Title,
		Body:                        in.Body,
		Topics:                      in.Topics,
		TagIDs:                      slices.Clone(in.TagIDs),
		Media:                       in.Media,
		Attachments:                 in.Attachments,
		Repost:                      rp,
		Visibility:                  in.Visibility,
		AllowedGroupIDs:             in.AllowedGroupIDs,
		RequiredTierID:              in.RequiredTierID,
		IsTrialPreview:              in.IsTrialPreview,
		ContainsCommercialPromotion: in.ContainsCommercialPromotion,
		DisclosureLabel:             in.DisclosureLabel,
		Status:                      in.Status,
		AgeRating:                   in.AgeRating,
		CommentPolicy:               in.CommentPolicy,
		IPRegion:                    in.IPRegion,
		CreatedAt:                   in.Now,
		UpdatedAt:                   in.Now,
	}
	m.moments[id] = doc
	return doc, nil
}

func (m *memStore) Update(_ context.Context, in api.UpdateInput) (api.Moment, error) {
	cur, ok := m.moments[in.MomentID]
	if !ok {
		return api.Moment{}, api.ErrNotFound
	}
	if cur.AuthorAccountID != in.ActorAccountID {
		return api.Moment{}, api.ErrForbidden
	}
	if in.Title != nil {
		cur.Title = *in.Title
	}
	if in.Body != nil {
		cur.Body = *in.Body
	}
	if in.Topics != nil {
		cur.Topics = *in.Topics
	}
	if in.TagIDs != nil {
		cur.TagIDs = slices.Clone(*in.TagIDs)
	}
	if in.Media != nil {
		cur.Media = *in.Media
	}
	if in.Attachments != nil {
		cur.Attachments = *in.Attachments
	}
	if in.Visibility != nil {
		cur.Visibility = *in.Visibility
	}
	if in.AllowedGroupIDs != nil {
		cur.AllowedGroupIDs = *in.AllowedGroupIDs
	}
	if in.RequiredTierID != nil {
		cur.RequiredTierID = *in.RequiredTierID
	}
	if in.IsTrialPreview != nil {
		cur.IsTrialPreview = *in.IsTrialPreview
	}
	if in.ContainsCommercialPromotion != nil {
		cur.ContainsCommercialPromotion = *in.ContainsCommercialPromotion
	}
	if in.DisclosureLabel != nil {
		cur.DisclosureLabel = *in.DisclosureLabel
	}
	if cur.Status == api.StatusRejected {
		cur.Status = api.StatusPending
		cur.RejectReason = ""
	}
	cur.UpdatedAt = in.Now
	m.moments[in.MomentID] = cur
	return cur, nil
}

func (m *memStore) Delete(_ context.Context, momentID, actor string, isAdmin bool, _ int64) error {
	cur, ok := m.moments[momentID]
	if !ok {
		return api.ErrNotFound
	}
	if !isAdmin && cur.AuthorAccountID != actor {
		return api.ErrForbidden
	}
	delete(m.moments, momentID)
	if cur.Repost != nil {
		if p, ok := m.moments[cur.Repost.ParentMomentID]; ok {
			if p.RepostCount > 0 {
				p.RepostCount--
			}
			m.moments[p.MomentID] = p
		}
		if cur.Repost.RootMomentID != cur.Repost.ParentMomentID {
			if r, ok := m.moments[cur.Repost.RootMomentID]; ok {
				if r.RepostCount > 0 {
					r.RepostCount--
				}
				m.moments[r.MomentID] = r
			}
		}
	}
	return nil
}

func (m *memStore) GetByID(_ context.Context, id string) (api.Moment, bool, error) {
	v, ok := m.moments[id]
	return v, ok, nil
}

func (m *memStore) BatchGetByIDs(_ context.Context, ids []string) (map[string]api.Moment, error) {
	out := map[string]api.Moment{}
	for _, id := range ids {
		if v, ok := m.moments[id]; ok {
			out[id] = v
		}
	}
	return out, nil
}

func (m *memStore) ListPublic(_ context.Context, q api.PublicListQuery) ([]api.Moment, bool, error) {
	var all []api.Moment
	for _, doc := range m.moments {
		if doc.Status != api.StatusPublished || doc.Visibility != api.VisibilityPublic {
			continue
		}
		if q.Topic != "" && !slices.Contains(doc.Topics, q.Topic) {
			continue
		}
		if q.Kind != "" && doc.Kind != q.Kind {
			continue
		}
		if q.YouthOnly && !doc.YouthPoolApproved {
			continue
		}
		if slices.Contains(q.ExcludedAuthors, doc.AuthorAccountID) {
			continue
		}
		blockedTag := false
		for _, tid := range doc.TagIDs {
			if slices.Contains(q.ExcludedTagIDs, tid) {
				blockedTag = true
				break
			}
		}
		if blockedTag {
			continue
		}
		if q.HasCursor && !(doc.CreatedAt < q.BeforeTime || (doc.CreatedAt == q.BeforeTime && doc.MomentID < q.BeforeID)) {
			continue
		}
		all = append(all, doc)
	}
	slices.SortFunc(all, func(a, b api.Moment) int {
		if a.CreatedAt != b.CreatedAt {
			if a.CreatedAt > b.CreatedAt {
				return -1
			}
			return 1
		}
		return strings.Compare(b.MomentID, a.MomentID)
	})
	hasMore := len(all) > q.Limit
	if hasMore {
		all = all[:q.Limit]
	}
	return all, hasMore, nil
}

func (m *memStore) SetLike(_ context.Context, momentID, viewer string, _ int64) (api.LikeResult, error) {
	doc, ok := m.moments[momentID]
	if !ok {
		return api.LikeResult{}, api.ErrNotFound
	}
	if m.likes[momentID] == nil {
		m.likes[momentID] = map[string]bool{}
	}
	if !m.likes[momentID][viewer] {
		m.likes[momentID][viewer] = true
		doc.LikeCount++
		m.moments[momentID] = doc
	}
	return api.LikeResult{Liked: true, LikeCount: doc.LikeCount}, nil
}

func (m *memStore) RemoveLike(_ context.Context, momentID, viewer string) (api.LikeResult, error) {
	doc, ok := m.moments[momentID]
	if !ok {
		return api.LikeResult{}, api.ErrNotFound
	}
	if m.likes[momentID][viewer] {
		delete(m.likes[momentID], viewer)
		if doc.LikeCount > 0 {
			doc.LikeCount--
		}
		m.moments[momentID] = doc
	}
	return api.LikeResult{Liked: false, LikeCount: doc.LikeCount}, nil
}

func (m *memStore) BatchViewerLikes(_ context.Context, viewer string, ids []string) (map[string]bool, error) {
	out := map[string]bool{}
	for _, id := range ids {
		if m.likes[id][viewer] {
			out[id] = true
		}
	}
	return out, nil
}

func (m *memStore) ListPending(_ context.Context, _, _ int) ([]api.Moment, int64, error) {
	var rows []api.Moment
	for _, doc := range m.moments {
		if doc.Status == api.StatusPending {
			rows = append(rows, doc)
		}
	}
	return rows, int64(len(rows)), nil
}

func (m *memStore) Approve(_ context.Context, in api.ApproveInput) (api.Moment, error) {
	doc, ok := m.moments[in.MomentID]
	if !ok {
		return api.Moment{}, api.ErrNotFound
	}
	if doc.Status == api.StatusPublished {
		return api.Moment{}, api.ErrAlreadyPublished
	}
	doc.Status = api.StatusPublished
	doc.RejectReason = ""
	if in.YouthPoolApproved != nil {
		doc.YouthPoolApproved = *in.YouthPoolApproved
	}
	if in.AgeRating != nil {
		doc.AgeRating = *in.AgeRating
	}
	m.moments[in.MomentID] = doc
	return doc, nil
}

func (m *memStore) Reject(_ context.Context, in api.RejectInput) (api.Moment, error) {
	doc, ok := m.moments[in.MomentID]
	if !ok {
		return api.Moment{}, api.ErrNotFound
	}
	if doc.Status == api.StatusPublished {
		return api.Moment{}, api.ErrAlreadyPublished
	}
	doc.Status = api.StatusRejected
	doc.RejectReason = in.Reason
	m.moments[in.MomentID] = doc
	return doc, nil
}

func (m *memStore) ListSpaceWorks(context.Context, content.SpaceQuery) ([]content.WorkSummary, bool, error) {
	return nil, false, nil
}
func (m *memStore) CountSpaceWorks(context.Context, content.SpaceQuery) (int64, error) { return 0, nil }
func (m *memStore) ResolveSpaceWorks(context.Context, string, []string) (map[string]content.WorkSummary, error) {
	return nil, nil
}
func (m *memStore) ListMomentsByTagIDs(context.Context, content.TagContentQuery) ([]api.Moment, bool, error) {
	return nil, false, nil
}
func (m *memStore) CountMomentsByTagIDs(context.Context, []int64) (int64, error) { return 0, nil }
func (m *memStore) ExportAccountData(context.Context, string) ([]byte, error)    { return []byte("{}"), nil }
func (m *memStore) AnonymizeAccount(context.Context, string) error            { return nil }

func TestMediaUploadSessionsImageAndLivePhoto(t *testing.T) {
	routes := fakeRoutes{}
	signer := &fakeSigner{}
	g := &fakeGuard{principal: &access.Principal{AccountID: "acct-1", UID: 101}}
	h := Handlers{
		Store:         newMemStore(),
		Guard:         g,
		Responder:     stubResponder{},
		PurposeUpload: signer,
		Clock:         fakeClock{now: time.UnixMilli(1700000000000)},
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}

	// 1. Single image grant
	rec := httptest.NewRecorder()
	routes["POST /api/v1/moments/media-upload-sessions"].Handle.ServeHTTP(
		rec,
		httptest.NewRequest(http.MethodPost, "/api/v1/moments/media-upload-sessions", strings.NewReader(`{"kind":"image","contentType":"image/webp"}`)),
	)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"moment-image-acct-1-key"`) || strings.Contains(rec.Body.String(), `"motionVideo"`) {
		t.Fatalf("unexpected image session response: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Live photo signs BOTH moment-image and moment-live-video grants
	rec = httptest.NewRecorder()
	routes["POST /api/v1/moments/media-upload-sessions"].Handle.ServeHTTP(
		rec,
		httptest.NewRequest(http.MethodPost, "/api/v1/moments/media-upload-sessions", strings.NewReader(`{"kind":"live_photo","imageContentType":"image/heic","motionContentType":"video/quicktime"}`)),
	)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"moment-image-acct-1-key"`) || !strings.Contains(rec.Body.String(), `"moment-live-video-acct-1-key"`) {
		t.Fatalf("unexpected live photo session response: %d %s", rec.Code, rec.Body.String())
	}

	// 3. Partial signing failure for live photo fails atomically with 503
	signer.failPurpose = "moment-live-video"
	rec = httptest.NewRecorder()
	routes["POST /api/v1/moments/media-upload-sessions"].Handle.ServeHTTP(
		rec,
		httptest.NewRequest(http.MethodPost, "/api/v1/moments/media-upload-sessions", strings.NewReader(`{"kind":"live_photo"}`)),
	)
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), `"moments.upload_unavailable"`) {
		t.Fatalf("expected 503 on live photo video signing failure: %d %s", rec.Code, rec.Body.String())
	}
}

func TestMomentsFullWorkflowAnchorsEmbedsRepostsVisibilityAndAdmin(t *testing.T) {
	st := newMemStore()
	aud := &fakeAudit{}
	routes := fakeRoutes{}
	g := &fakeGuard{principal: &access.Principal{AccountID: "author-1", UID: 100}}

	h := Handlers{
		Store:     st,
		Guard:     g,
		Responder: stubResponder{},
		AssetMeta: fakeAssetMeta{
			"img-key-1": {AssetKey: "img-key-1", Width: 1600, Height: 1200, BlurHash: "LKO2?U%2Tw=w", Variants: []ImageVariantRecord{{Preset: "thumb", Format: "webp", Width: 400, Height: 300, Key: "v/thumb.webp", Bytes: 1234}}},
		},
		Embeds: fakeEmbeds{
			"video:vid-42": {Kind: "video", ID: "vid-42", Title: "Go Microkernel", Available: true},
		},
		Profiles: fakeProfiles{
			byAcct: map[string]ProfileCard{
				"author-1": {AccountID: "author-1", UID: 100, Username: "alice", Nickname: "Alice"},
				"tag-ok":   {AccountID: "tag-ok", UID: 201, Username: "bob", Nickname: "Bob"},
				"tag-deny": {AccountID: "tag-deny", UID: 202, Username: "carol", Nickname: "Carol"},
			},
			byUID: map[int64]ProfileCard{
				100: {AccountID: "author-1", UID: 100, Username: "alice", Nickname: "Alice"},
				201: {AccountID: "tag-ok", UID: 201, Username: "bob", Nickname: "Bob"},
				202: {AccountID: "tag-deny", UID: 202, Username: "carol", Nickname: "Carol"},
			},
		},
		Privacy: fakePrivacy{
			"author-1": {DisallowSearchIndexing: true, DisallowAICrawling: true},
			"tag-ok":   {AllowMention: "everyone"},
			"tag-deny": {AllowMention: "none"},
		},
		Following:     fakeFollowing{{"follower-1", "author-1"}: true},
		Mutual:        fakeMutual{{"mutual-1", "author-1"}: true},
		FeedGroups:    fakeGroups{"author-1:grp-1": {"group-member": true}},
		Blocking:      fakeBlocking{{"author-1", "blocked-viewer"}: true},
		ContentPolicy: fakeContentPolicy{blockedWord: "spoiler"},
		PeerExtractor: fakePeer{ip: "203.0.113.10"},
		GeoIP:         fakeGeoIP{"203.0.113.10": {CountryCode: "JP", RegionName: "Tokyo"}},
		Audit:         aud,
		Clock:         fakeClock{now: time.UnixMilli(1700000001000)},
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}

	// Verify admin route permission declarations
	for _, id := range []string{
		"GET /api/v1/admin/moments/pending",
		"POST /api/v1/admin/moments/{momentId}/approve",
		"POST /api/v1/admin/moments/{momentId}/reject",
		"DELETE /api/v1/admin/moments/{momentId}",
	} {
		if routes[id].Permission != "admin.moments.moderate" {
			t.Fatalf("route %s missing admin.moments.moderate permission", id)
		}
	}

	// 1. Anchor out of bounds [0,1] rejected with 422 moments.invalid_anchor
	rec := httptest.NewRecorder()
	routes["POST /api/v1/moments"].Handle.ServeHTTP(
		rec,
		httptest.NewRequest(http.MethodPost, "/api/v1/moments", strings.NewReader(`{"kind":"short","body":"bad anchor","media":[{"kind":"image","imageKey":"img-key-1","anchors":[{"x":1.5,"y":0.5,"kind":"text","label":"bad"}]}]}`)),
	)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"moments.invalid_anchor"`) {
		t.Fatalf("expected 422 invalid_anchor: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Anchor mentioning user with allowMention=none rejected with 403 moments.anchor_mention_forbidden
	rec = httptest.NewRecorder()
	routes["POST /api/v1/moments"].Handle.ServeHTTP(
		rec,
		httptest.NewRequest(http.MethodPost, "/api/v1/moments", strings.NewReader(`{"kind":"short","body":"tag denied","media":[{"kind":"image","imageKey":"img-key-1","anchors":[{"x":0.5,"y":0.5,"kind":"user","targetUid":202}]}]}`)),
	)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"moments.anchor_mention_forbidden"`) {
		t.Fatalf("expected 403 anchor_mention_forbidden: %d %s", rec.Code, rec.Body.String())
	}

	// 3. Create note with live_photo, valid user anchor (UID 201), valid video embed, missing article embed, and POI
	rec = httptest.NewRecorder()
	createPayload := `{
		"kind":"note",
		"title":"Tokyo Photo Walk",
		"body":"Sunny day in Shibuya",
		"topics":["#tokyo","photography"],
		"media":[{"kind":"live_photo","imageKey":"img-key-1","motionVideoKey":"vid-key-1","anchors":[{"x":0.25,"y":0.75,"kind":"user","targetUid":201,"label":"Bob"}]}],
		"attachments":[
			{"kind":"video","refId":"vid-42"},
			{"kind":"article","refId":"art-missing"},
			{"kind":"poi","poi":{"name":"Shibuya Crossing","address":"Tokyo","lat":35.6595,"lng":139.7004}}
		],
		"visibility":"public"
	}`
	routes["POST /api/v1/moments"].Handle.ServeHTTP(
		rec,
		httptest.NewRequest(http.MethodPost, "/api/v1/moments", strings.NewReader(createPayload)),
	)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 create note: %d %s", rec.Code, rec.Body.String())
	}
	var createdEnv struct {
		Data MomentData `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &createdEnv); err != nil {
		t.Fatal(err)
	}
	rootID := createdEnv.Data.MomentID
	if createdEnv.Data.AuthorUsername != "alice" ||
		createdEnv.Data.IPRegion == nil || createdEnv.Data.IPRegion.RegionName != "Tokyo" ||
		len(createdEnv.Data.Media) != 1 || createdEnv.Data.Media[0].BlurHash != "LKO2?U%2Tw=w" ||
		createdEnv.Data.Media[0].Anchors[0].TargetUser == nil || createdEnv.Data.Media[0].Anchors[0].TargetUser.Username != "bob" ||
		len(createdEnv.Data.Attachments) != 3 ||
		!createdEnv.Data.Attachments[0].Card.Available ||
		createdEnv.Data.Attachments[1].Card.Available || createdEnv.Data.Attachments[1].Card.Reason != "unavailable" ||
		!createdEnv.Data.Attachments[2].Card.Available || createdEnv.Data.Attachments[2].POI.Name != "Shibuya Crossing" {
		t.Fatalf("unexpected hydrated create payload: %+v", createdEnv.Data)
	}

	// 4. GET detail emits X-Robots-Tag honoring author privacy (noindex, nofollow, noai, noimageai)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/moments/"+rootID, nil)
	req.SetPathValue("momentId", rootID)
	rec = httptest.NewRecorder()
	g.principal = nil
	routes["GET /api/v1/moments/{momentId}"].Handle.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get("X-Robots-Tag") != "noindex, nofollow, noai, noimageai" {
		t.Fatalf("unexpected detail/robots header: %d %q %s", rec.Code, rec.Header().Get("X-Robots-Tag"), rec.Body.String())
	}

	// 5. Blocked viewer gets 403 moments.user_blocked localized in zh-Hans
	g.principal = &access.Principal{AccountID: "blocked-viewer", UID: 999}
	req = httptest.NewRequest(http.MethodGet, "/api/v1/moments/"+rootID, nil)
	req.SetPathValue("momentId", rootID)
	req = req.WithContext(transport.WithAcceptedLocales(req.Context(), []string{"zh-Hans"}))
	rec = httptest.NewRecorder()
	routes["GET /api/v1/moments/{momentId}"].Handle.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || rec.Header().Get("Content-Language") != "zh-Hans" || !strings.Contains(rec.Body.String(), `"moments.user_blocked"`) {
		t.Fatalf("expected 403 zh-Hans user_blocked: %d %s %s", rec.Code, rec.Header().Get("Content-Language"), rec.Body.String())
	}

	// 6. Quote repost -> chain repost -> delete original -> tombstone projection!
	g.principal = &access.Principal{AccountID: "follower-1", UID: 102}
	req = httptest.NewRequest(http.MethodPost, "/api/v1/moments/"+rootID+"/repost", strings.NewReader(`{"mode":"quote","body":"Great walk!"}`))
	req.SetPathValue("momentId", rootID)
	rec = httptest.NewRecorder()
	routes["POST /api/v1/moments/{momentId}/repost"].Handle.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 quote repost: %d %s", rec.Code, rec.Body.String())
	}
	var repost1Env struct {
		Data MomentData `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &repost1Env)
	repost1ID := repost1Env.Data.MomentID
	if repost1Env.Data.Repost == nil || repost1Env.Data.Repost.RootMomentID != rootID || repost1Env.Data.Repost.Root == nil {
		t.Fatalf("expected hydrated repost root: %+v", repost1Env.Data.Repost)
	}

	// Repost of repost flattens rootMomentId to original rootID
	req = httptest.NewRequest(http.MethodPost, "/api/v1/moments/"+repost1ID+"/repost", strings.NewReader(`{"mode":"fast"}`))
	req.SetPathValue("momentId", repost1ID)
	rec = httptest.NewRecorder()
	routes["POST /api/v1/moments/{momentId}/repost"].Handle.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 chained fast repost: %d %s", rec.Code, rec.Body.String())
	}
	var repost2Env struct {
		Data MomentData `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &repost2Env)
	repost2ID := repost2Env.Data.MomentID
	if repost2Env.Data.Repost.ParentMomentID != repost1ID || repost2Env.Data.Repost.RootMomentID != rootID {
		t.Fatalf("expected flattened rootMomentId=%s, got %+v", rootID, repost2Env.Data.Repost)
	}

	// Delete root moment as author -> repost2 must render tombstone without breaking!
	g.principal = &access.Principal{AccountID: "author-1", UID: 100}
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/moments/"+rootID, nil)
	req.SetPathValue("momentId", rootID)
	rec = httptest.NewRecorder()
	routes["DELETE /api/v1/moments/{momentId}"].Handle.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 delete root: %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/moments/"+repost2ID, nil)
	req.SetPathValue("momentId", repost2ID)
	rec = httptest.NewRecorder()
	routes["GET /api/v1/moments/{momentId}"].Handle.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"tombstone":{"unavailable":true,"reason":"deleted"}`) {
		t.Fatalf("expected structured tombstone on deleted root: %d %s", rec.Code, rec.Body.String())
	}

	// 7. Visibility groups_only guard
	rec = httptest.NewRecorder()
	routes["POST /api/v1/moments"].Handle.ServeHTTP(
		rec,
		httptest.NewRequest(http.MethodPost, "/api/v1/moments", strings.NewReader(`{"kind":"short","body":"VIP only","visibility":"groups_only","allowedGroupIds":["grp-1"]}`)),
	)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 groups_only moment: %d %s", rec.Code, rec.Body.String())
	}
	var grpEnv struct {
		Data MomentData `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &grpEnv)
	grpMomentID := grpEnv.Data.MomentID

	// Non-member denied
	g.principal = &access.Principal{AccountID: "follower-1", UID: 102}
	req = httptest.NewRequest(http.MethodGet, "/api/v1/moments/"+grpMomentID, nil)
	req.SetPathValue("momentId", grpMomentID)
	rec = httptest.NewRecorder()
	routes["GET /api/v1/moments/{momentId}"].Handle.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"moments.visibility_restricted"`) {
		t.Fatalf("expected 403 visibility_restricted for non-member: %d %s", rec.Code, rec.Body.String())
	}
	// Group member allowed
	g.principal = &access.Principal{AccountID: "group-member", UID: 103}
	req = httptest.NewRequest(http.MethodGet, "/api/v1/moments/"+grpMomentID, nil)
	req.SetPathValue("momentId", grpMomentID)
	rec = httptest.NewRecorder()
	routes["GET /api/v1/moments/{momentId}"].Handle.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for group member: %d %s", rec.Code, rec.Body.String())
	}

	// 8. Admin pending -> reject -> author edit resubmits -> admin approve -> admin delete (with audit events!)
	g.principal = &access.Principal{AccountID: "author-1", UID: 100}
	rec = httptest.NewRecorder()
	routes["POST /api/v1/moments"].Handle.ServeHTTP(
		rec,
		httptest.NewRequest(http.MethodPost, "/api/v1/moments", strings.NewReader(`{"kind":"short","body":"Pending review","status":"pending"}`)),
	)
	var pendEnv struct {
		Data MomentData `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &pendEnv)
	pendID := pendEnv.Data.MomentID

	g.principal = &access.Principal{AccountID: "admin-1", UID: 1}
	rec = httptest.NewRecorder()
	routes["GET /api/v1/admin/moments/pending"].Handle.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/moments/pending?page=1&pageSize=10", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), pendID) {
		t.Fatalf("expected pending list to include %s: %d %s", pendID, rec.Code, rec.Body.String())
	}

	// Reject
	req = httptest.NewRequest(http.MethodPost, "/api/v1/admin/moments/"+pendID+"/reject", strings.NewReader(`{"reason":"needs edit"}`))
	req.SetPathValue("momentId", pendID)
	rec = httptest.NewRecorder()
	routes["POST /api/v1/admin/moments/{momentId}/reject"].Handle.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"rejected"`) {
		t.Fatalf("expected rejected status: %d %s", rec.Code, rec.Body.String())
	}

	// Author edits rejected moment -> automatically returns to pending
	g.principal = &access.Principal{AccountID: "author-1", UID: 100}
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/moments/"+pendID, strings.NewReader(`{"body":"Edited and clean"}`))
	req.SetPathValue("momentId", pendID)
	rec = httptest.NewRecorder()
	routes["PATCH /api/v1/moments/{momentId}"].Handle.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"pending"`) {
		t.Fatalf("expected resubmit to pending: %d %s", rec.Code, rec.Body.String())
	}

	// Admin approves with youthPoolApproved=true
	g.principal = &access.Principal{AccountID: "admin-1", UID: 1}
	req = httptest.NewRequest(http.MethodPost, "/api/v1/admin/moments/"+pendID+"/approve", strings.NewReader(`{"youthPoolApproved":true}`))
	req.SetPathValue("momentId", pendID)
	rec = httptest.NewRecorder()
	routes["POST /api/v1/admin/moments/{momentId}/approve"].Handle.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"published"`) || !strings.Contains(rec.Body.String(), `"youthPoolApproved":true`) {
		t.Fatalf("expected approved published status: %d %s", rec.Code, rec.Body.String())
	}

	// Admin deletes
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/admin/moments/"+pendID, nil)
	req.SetPathValue("momentId", pendID)
	rec = httptest.NewRecorder()
	routes["DELETE /api/v1/admin/moments/{momentId}"].Handle.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 admin delete: %d %s", rec.Code, rec.Body.String())
	}

	// Verify all 3 admin audit actions recorded
	actions := make([]string, 0, len(aud.events))
	for _, ev := range aud.events {
		actions = append(actions, ev.Action.String())
	}
	for _, want := range []string{"moments.admin.reject", "moments.admin.approve", "moments.admin.delete"} {
		if !slices.Contains(actions, want) {
			t.Fatalf("missing audit event %q in %v", want, actions)
		}
	}
}

type fakeTagResolver struct {
	canon  map[int64]int64
	expand map[int64][]int64
}

func (f fakeTagResolver) CanonicalizeIDs(_ context.Context, ids []int64) ([]int64, error) {
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if c, ok := f.canon[id]; ok {
			out = append(out, c)
		} else {
			out = append(out, id)
		}
	}
	return out, nil
}

func (f fakeTagResolver) ExpandQueryIDs(_ context.Context, ids []int64, _ bool) ([]int64, error) {
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if ex, ok := f.expand[id]; ok {
			out = append(out, ex...)
		} else {
			out = append(out, id)
		}
	}
	return out, nil
}

func (f fakeTagResolver) BatchCardsLocalized(context.Context, []int64, []string) (map[int64]ResolvedTagCard, error) {
	return nil, nil
}

type fakeDisclosures map[string]WorkDisclosure

func (f fakeDisclosures) BatchWorkDisclosures(_ context.Context, keys []string) (map[string]WorkDisclosure, error) {
	out := make(map[string]WorkDisclosure, len(keys))
	for _, k := range keys {
		if d, ok := f[k]; ok {
			out[k] = d
		}
	}
	return out, nil
}

type fakeEntitlements struct {
	allow map[string]bool
}

func (f fakeEntitlements) CheckWorkAccess(_ context.Context, req entitlement.WorkAccessRequest) (entitlement.WorkAccessDecision, error) {
	if f.allow[req.ViewerAccountID+"|"+req.RequiredGate+"|"+req.RequiredTierID] {
		return entitlement.WorkAccessDecision{Allowed: true, Reason: "ok"}, nil
	}
	return entitlement.WorkAccessDecision{Allowed: false, Reason: "denied"}, nil
}

func (f fakeEntitlements) GetPlaybackPolicy(context.Context, string, string, string) (entitlement.PlaybackPolicy, error) {
	return entitlement.PlaybackPolicy{}, nil
}

func TestMomentsPhase4HooksTagCanonicalizationBlockingEntitlementsAndDisclosure(t *testing.T) {
	st := newMemStore()
	g := &fakeGuard{principal: &access.Principal{AccountID: "author-1", UID: 100}}
	tags := fakeTagResolver{
		canon:  map[int64]int64{99: 10},
		expand: map[int64][]int64{77: {77, 78}},
	}
	disclosures := fakeDisclosures{}
	policy := fakeContentPolicy{blockedTags: []float64{77}}
	ent := fakeEntitlements{
		allow: map[string]bool{
			"sponsor-1|sponsors_only|tier-1": true,
			"vip-1|vip_only|":                true,
			"buyer-1|paid|":                  true,
		},
	}

	routes := fakeRoutes{}
	h := Handlers{
		Store:         st,
		Guard:         g,
		Responder:     stubResponder{},
		ContentPolicy: policy,
		Entitlements:  ent,
		Tags:          tags,
		Disclosures:   disclosures,
		Clock:         fakeClock{now: time.UnixMilli(1700000100000)},
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}

	// 1. Canonicalize tagIds on write (99 -> 10, dedup with 10).
	rec := httptest.NewRecorder()
	routes["POST /api/v1/moments"].Handle.ServeHTTP(
		rec,
		httptest.NewRequest(http.MethodPost, "/api/v1/moments", strings.NewReader(`{"kind":"short","body":"Canon tag moment","tagIds":[99,10,20],"visibility":"public"}`)),
	)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 create tagged moment: %d %s", rec.Code, rec.Body.String())
	}
	var m1Env struct {
		Data MomentData `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &m1Env); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(m1Env.Data.TagIDs, []int64{10, 20}) {
		t.Fatalf("expected canonicalized tagIds [10,20], got %v", m1Env.Data.TagIDs)
	}

	// 2. Create a second public moment with tag 78 (synonym of blocked tag 77) and verify listMoments filters it out!
	rec = httptest.NewRecorder()
	routes["POST /api/v1/moments"].Handle.ServeHTTP(
		rec,
		httptest.NewRequest(http.MethodPost, "/api/v1/moments", strings.NewReader(`{"kind":"short","body":"Blocked tag moment","tagIds":[78],"visibility":"public"}`)),
	)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 second moment: %d %s", rec.Code, rec.Body.String())
	}
	var m2Env struct {
		Data MomentData `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &m2Env)

	// Attach locked brand deal disclosure to m1.
	disclosures["moment:"+m1Env.Data.MomentID] = WorkDisclosure{
		ContainsCommercialPromotion: true,
		DisclosureLabel:             "含商业推广",
		BrandDealID:                 "deal-42",
		BrandName:                   "DokiBrand",
		Locked:                      true,
	}

	// Authenticated viewer with RuleSet.Tags=[77] must see only m1 (NOT m2) AND m1 MUST carry locked commercialDisclosure!
	g.principal = &access.Principal{AccountID: "viewer-1", UID: 200}
	rec = httptest.NewRecorder()
	routes["GET /api/v1/moments"].Handle.ServeHTTP(
		rec,
		httptest.NewRequest(http.MethodGet, "/api/v1/moments?limit=20", nil),
	)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 list moments: %d %s", rec.Code, rec.Body.String())
	}
	var listEnv struct {
		Data []MomentData `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listEnv); err != nil {
		t.Fatal(err)
	}
	if len(listEnv.Data) != 1 || listEnv.Data[0].MomentID != m1Env.Data.MomentID {
		t.Fatalf("expected tag-blocked moment filtered out, got %+v", listEnv.Data)
	}
	cd := listEnv.Data[0].CommercialDisclosure
	if cd == nil || !cd.ContainsCommercialPromotion || !cd.Locked || cd.BrandDealID != "deal-42" || cd.BrandName != "DokiBrand" || cd.DisclosureLabel != "含商业推广" || !listEnv.Data[0].ContainsCommercialPromotion {
		t.Fatalf("expected locked commercialDisclosure overlay on m1, got %+v", listEnv.Data[0])
	}

	// 3. Entitlement gating (sponsors_only): deny stranger (403 moments.entitlement_required), allow sponsor & owner, and fail closed when evaluator nil!
	g.principal = &access.Principal{AccountID: "author-1", UID: 100}
	rec = httptest.NewRecorder()
	routes["POST /api/v1/moments"].Handle.ServeHTTP(
		rec,
		httptest.NewRequest(http.MethodPost, "/api/v1/moments", strings.NewReader(`{"kind":"short","body":"Sponsor perk","visibility":"sponsors_only","requiredTierId":"tier-1"}`)),
	)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 sponsor moment: %d %s", rec.Code, rec.Body.String())
	}
	var spEnv struct {
		Data MomentData `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &spEnv)
	spID := spEnv.Data.MomentID

	// Stranger denied with 403 moments.entitlement_required
	g.principal = &access.Principal{AccountID: "stranger", UID: 300}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/moments/"+spID, nil)
	req.SetPathValue("momentId", spID)
	rec = httptest.NewRecorder()
	routes["GET /api/v1/moments/{momentId}"].Handle.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"moments.entitlement_required"`) {
		t.Fatalf("expected 403 moments.entitlement_required for stranger, got %d %s", rec.Code, rec.Body.String())
	}

	// Entitled sponsor allowed
	g.principal = &access.Principal{AccountID: "sponsor-1", UID: 301}
	req = httptest.NewRequest(http.MethodGet, "/api/v1/moments/"+spID, nil)
	req.SetPathValue("momentId", spID)
	rec = httptest.NewRecorder()
	routes["GET /api/v1/moments/{momentId}"].Handle.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for entitled sponsor, got %d %s", rec.Code, rec.Body.String())
	}

	// Fail-closed when Entitlements is nil, while owner still bypasses!
	routesNoEnt := fakeRoutes{}
	hNoEnt := h
	hNoEnt.Entitlements = nil
	if err := hNoEnt.Register(routesNoEnt); err != nil {
		t.Fatal(err)
	}
	g.principal = &access.Principal{AccountID: "sponsor-1", UID: 301}
	req = httptest.NewRequest(http.MethodGet, "/api/v1/moments/"+spID, nil)
	req.SetPathValue("momentId", spID)
	rec = httptest.NewRecorder()
	routesNoEnt["GET /api/v1/moments/{momentId}"].Handle.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"moments.entitlement_required"`) {
		t.Fatalf("nil evaluator must fail closed with 403, got %d %s", rec.Code, rec.Body.String())
	}
	g.principal = &access.Principal{AccountID: "author-1", UID: 100}
	req = httptest.NewRequest(http.MethodGet, "/api/v1/moments/"+spID, nil)
	req.SetPathValue("momentId", spID)
	rec = httptest.NewRecorder()
	routesNoEnt["GET /api/v1/moments/{momentId}"].Handle.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("owner must bypass even when Entitlements is nil, got %d %s", rec.Code, rec.Body.String())
	}
}
