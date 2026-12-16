package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/promotions/api"
)

type muxRoutes struct {
	mux    *http.ServeMux
	routes map[string]transport.Route
}

func newMuxRoutes() *muxRoutes {
	return &muxRoutes{mux: http.NewServeMux(), routes: map[string]transport.Route{}}
}

func (m *muxRoutes) AddRoute(rt transport.Route) error {
	m.routes[rt.ID] = rt
	m.mux.Handle(rt.Method+" "+rt.Path, rt.Handle)
	return nil
}

type fakeClock struct{ t time.Time }

func (c fakeClock) Now() time.Time { return c.t }

type fakeGuard struct {
	mu         sync.Mutex
	principal  *access.Principal
	allowAdmin bool
}

func (g *fakeGuard) set(p *access.Principal, admin bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.principal = p
	g.allowAdmin = admin
}

func (g *fakeGuard) Optional(next func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		p := g.principal
		g.mu.Unlock()
		next(w, r, p)
	}
}
func (g *fakeGuard) RequireSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		p := g.principal
		g.mu.Unlock()
		if p == nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next(w, r, *p)
	}
}
func (g *fakeGuard) RequireActiveSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return g.RequireSession(next)
}
func (g *fakeGuard) RequirePermission(_ string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		p := g.principal
		ok := g.allowAdmin
		g.mu.Unlock()
		if p == nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if !ok {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		next(w, r, *p)
	}
}
func (g *fakeGuard) RequireBearerOnly(_ string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		p := g.principal
		ok := g.allowAdmin
		g.mu.Unlock()
		if p == nil || p.AuthMethod != access.AuthBearer {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if !ok {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		next(w, r, *p)
	}
}

type testResponder struct{}

func (testResponder) OK(w http.ResponseWriter, _ *http.Request, data any, meta ...*transport.Meta) {
	var m *transport.Meta
	if len(meta) > 0 {
		m = meta[0]
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data, Meta: m}) // Test response writer error is checked by status assertions.
}

func (testResponder) Created(w http.ResponseWriter, _ *http.Request, data any, meta ...*transport.Meta) {
	var m *transport.Meta
	if len(meta) > 0 {
		m = meta[0]
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data, Meta: m}) // Test response writer error is checked by status assertions.
}

func (testResponder) NoContent(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

func (testResponder) Error(w http.ResponseWriter, _ *http.Request, spec transport.ErrorSpec) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(spec.Status)
	_ = json.NewEncoder(w).Encode(transport.ErrorEnvelope{Error: transport.ErrorBody{Code: spec.Code, Message: spec.Message}}) // Test error response writer.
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

type fakeAudit struct {
	mu     sync.Mutex
	events []audit.Event
}

func (a *fakeAudit) Record(_ context.Context, ev audit.Event) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.events = append(a.events, ev)
	return nil
}

type fakePurposeUpload struct {
	err error
}

func (f fakePurposeUpload) SignDirectUpload(_ context.Context, owner, purpose, _ string, _ int64) (DirectUploadGrant, error) {
	if f.err != nil {
		return DirectUploadGrant{}, f.err
	}
	return DirectUploadGrant{
		AssetKey:  purpose + "/" + owner + "/cover-1.webp",
		UploadURL: "https://upload.example/put",
		Method:    http.MethodPut,
		Headers:   map[string]string{"Content-Type": "image/webp"},
		ExpiresAt: time.Date(2026, 12, 8, 12, 10, 0, 0, time.UTC).UnixMilli(),
	}, nil
}

type fakeProfiles struct{}

func (fakeProfiles) BatchByAccountIDs(_ context.Context, ids []string) (map[string]ProfileCard, error) {
	out := make(map[string]ProfileCard, len(ids))
	for _, id := range ids {
		out[id] = ProfileCard{AccountID: id, UID: 100, Username: id, Nickname: "Nick-" + id}
	}
	return out, nil
}
func (fakeProfiles) BatchByUIDs(context.Context, []int64) (map[int64]ProfileCard, error) {
	return nil, nil
}

type denyOriginPolicy struct{}

func (denyOriginPolicy) Begin(context.Context, admission.Class, admission.Subject) (func(), bool) {
	return func() {}, true
}
func (denyOriginPolicy) AllowOrigin(context.Context, admission.Class) bool { return false }

type memStore struct {
	api.Store
	briefs    map[string]api.BrandBrief
	deals     map[string]api.BrandDeal
	campaigns map[string]api.Campaign
	feedback  map[string]api.NegativeFeedback
	nextErr   error
}

func newMemStore() *memStore {
	return &memStore{
		briefs:    map[string]api.BrandBrief{},
		deals:     map[string]api.BrandDeal{},
		campaigns: map[string]api.Campaign{},
		feedback:  map[string]api.NegativeFeedback{},
	}
}

func (m *memStore) CreateBrief(_ context.Context, in api.CreateBriefInput) (api.BrandBrief, error) {
	if m.nextErr != nil {
		return api.BrandBrief{}, m.nextErr
	}
	b := api.BrandBrief{
		BriefID:         "brief-1",
		BrandAccountID:  in.BrandAccountID,
		BrandUID:        in.BrandUID,
		BrandName:       in.BrandName,
		Title:           in.Title,
		Description:     in.Description,
		BudgetMinCents:  in.BudgetMinCents,
		BudgetMaxCents:  in.BudgetMaxCents,
		Currency:        "CNY",
		DisclosureLabel: "Contains commercial promotion",
		Status:          api.BriefStatusOpen,
		CreatedAt:       in.Now,
		UpdatedAt:       in.Now,
	}
	m.briefs[b.BriefID] = b
	return b, nil
}
func (m *memStore) GetBrief(_ context.Context, id string) (api.BrandBrief, error) {
	b, ok := m.briefs[id]
	if !ok {
		return api.BrandBrief{}, api.ErrBriefNotFound
	}
	return b, nil
}
func (m *memStore) ListBriefs(_ context.Context, _ api.ListBriefsQuery) (api.BrandBriefPage, error) {
	items := make([]api.BrandBrief, 0, len(m.briefs))
	for _, b := range m.briefs {
		items = append(items, b)
	}
	return api.BrandBriefPage{Items: items, Total: int64(len(items))}, nil
}
func (m *memStore) UpdateBrief(_ context.Context, in api.UpdateBriefInput) (api.BrandBrief, error) {
	b, ok := m.briefs[in.BriefID]
	if !ok {
		return api.BrandBrief{}, api.ErrBriefNotFound
	}
	if in.Status != nil {
		b.Status = *in.Status
	}
	m.briefs[b.BriefID] = b
	return b, nil
}
func (m *memStore) SubmitQuote(_ context.Context, in api.SubmitQuoteInput) (api.BrandDeal, error) {
	b, ok := m.briefs[in.BriefID]
	if !ok {
		return api.BrandDeal{}, api.ErrBriefNotFound
	}
	d := api.BrandDeal{
		DealID:           "deal-1",
		BriefID:          b.BriefID,
		BrandAccountID:   b.BrandAccountID,
		BrandName:        b.BrandName,
		CreatorAccountID: in.CreatorAccountID,
		CreatorUID:       in.CreatorUID,
		QuotedCents:      in.QuotedCents,
		Currency:         b.Currency,
		ProposalNote:     in.ProposalNote,
		Status:           api.DealStatusQuoted,
		DisclosureLabel:  b.DisclosureLabel,
		CreatedAt:        in.Now,
		UpdatedAt:        in.Now,
	}
	m.deals[d.DealID] = d
	return d, nil
}
func (m *memStore) GetDeal(_ context.Context, id string) (api.BrandDeal, error) {
	d, ok := m.deals[id]
	if !ok {
		return api.BrandDeal{}, api.ErrDealNotFound
	}
	return d, nil
}
func (m *memStore) ListDeals(_ context.Context, _ api.ListDealsQuery) (api.BrandDealPage, error) {
	items := make([]api.BrandDeal, 0, len(m.deals))
	for _, d := range m.deals {
		items = append(items, d)
	}
	return api.BrandDealPage{Items: items, Total: int64(len(items))}, nil
}
func (m *memStore) FundDeal(_ context.Context, id, _ string, now int64) (api.DealSettlementOutcome, error) {
	d := m.deals[id]
	d.Status = api.DealStatusEscrowFunded
	d.EscrowID = "bdeal:" + id
	d.UpdatedAt = now
	m.deals[id] = d
	return api.DealSettlementOutcome{
		Deal:       d,
		Settlement: api.SettlementResult{TxID: "tx-1", Status: "frozen", GrossCents: d.QuotedCents, NetCents: d.QuotedCents, Currency: d.Currency},
	}, nil
}
func (m *memStore) SubmitDeliverable(_ context.Context, in api.SubmitDeliverableInput) (api.SubmitDeliverableOutcome, error) {
	d := m.deals[in.DealID]
	d.Status = api.DealStatusSubmitted
	d.DeliverableWorkKind = in.WorkKind
	d.DeliverableWorkID = in.WorkID
	d.DisclosureLocked = true
	m.deals[in.DealID] = d
	return api.SubmitDeliverableOutcome{
		Deal:    d,
		WorkKey: in.WorkKind + ":" + in.WorkID,
		Disclosure: api.WorkDisclosure{
			ContainsCommercialPromotion: true,
			DisclosureLabel:             d.DisclosureLabel,
			BrandDealID:                 d.DealID,
			BrandName:                   d.BrandName,
			Locked:                      true,
		},
	}, nil
}
func (m *memStore) AcceptDeliverable(_ context.Context, id, _ string, _ int64) (api.DealSettlementOutcome, error) {
	d := m.deals[id]
	d.Status = api.DealStatusAcceptedSettled
	m.deals[id] = d
	return api.DealSettlementOutcome{Deal: d, Settlement: api.SettlementResult{TxID: "tx-rel", Status: "released", GrossCents: d.QuotedCents, PlatformFeeCents: 5000, NetCents: d.QuotedCents - 5000}}, nil
}
func (m *memStore) DisputeDeal(_ context.Context, id, _, reason string, _ int64) (api.BrandDeal, error) {
	d := m.deals[id]
	d.Status = api.DealStatusDisputed
	d.DisputeReason = reason
	m.deals[id] = d
	return d, nil
}
func (m *memStore) CancelDeal(_ context.Context, id, _ string, _ int64) (api.DealSettlementOutcome, error) {
	d := m.deals[id]
	d.Status = api.DealStatusRefunded
	m.deals[id] = d
	return api.DealSettlementOutcome{Deal: d}, nil
}
func (m *memStore) ResolveDisputedDeal(_ context.Context, in api.ResolveDealInput) (api.DealSettlementOutcome, error) {
	d := m.deals[in.DealID]
	if in.Action == api.ResolveActionRefund {
		d.Status = api.DealStatusRefunded
	} else {
		d.Status = api.DealStatusAcceptedSettled
	}
	d.ResolutionNote = in.Note
	m.deals[in.DealID] = d
	return api.DealSettlementOutcome{Deal: d, Settlement: api.SettlementResult{TxID: "tx-res", Status: "resolved", GrossCents: d.QuotedCents}}, nil
}
func (m *memStore) CreateCampaign(_ context.Context, in api.CreateCampaignInput) (api.Campaign, error) {
	c := api.Campaign{
		CampaignID:          "camp-1",
		AdvertiserAccountID: in.AdvertiserAccountID,
		AdvertiserUID:       in.AdvertiserUID,
		Title:               in.Title,
		CreativeID:          "cr-1",
		CreativeTitle:       in.CreativeTitle,
		BillingModel:        in.BillingModel,
		BidCents:            in.BidCents,
		BudgetCents:         in.BudgetCents,
		Currency:            "CNY",
		Status:              api.CampaignStatusPendingReview,
		CreatedAt:           in.Now,
		UpdatedAt:           in.Now,
	}
	m.campaigns[c.CampaignID] = c
	return c, nil
}
func (m *memStore) GetCampaign(_ context.Context, id string) (api.Campaign, error) {
	c, ok := m.campaigns[id]
	if !ok {
		return api.Campaign{}, api.ErrCampaignNotFound
	}
	return c, nil
}
func (m *memStore) ListCampaigns(_ context.Context, _ api.ListCampaignsQuery) (api.CampaignPage, error) {
	items := make([]api.Campaign, 0, len(m.campaigns))
	for _, c := range m.campaigns {
		items = append(items, c)
	}
	return api.CampaignPage{Items: items, Total: int64(len(items))}, nil
}
func (m *memStore) UpdateCampaign(_ context.Context, in api.UpdateCampaignInput) (api.Campaign, error) {
	c := m.campaigns[in.CampaignID]
	if in.Title != nil {
		c.Title = *in.Title
	}
	m.campaigns[c.CampaignID] = c
	return c, nil
}
func (m *memStore) PauseCampaign(_ context.Context, id, _ string, _ int64) (api.Campaign, error) {
	c := m.campaigns[id]
	c.Status = api.CampaignStatusPaused
	m.campaigns[id] = c
	return c, nil
}
func (m *memStore) ResumeCampaign(_ context.Context, id, _ string, _ int64) (api.Campaign, error) {
	c := m.campaigns[id]
	c.Status = api.CampaignStatusActive
	m.campaigns[id] = c
	return c, nil
}
func (m *memStore) CompleteCampaign(_ context.Context, id, _ string, _ int64) (api.CampaignRefundOutcome, error) {
	c := m.campaigns[id]
	c.Status = api.CampaignStatusCompleted
	m.campaigns[id] = c
	return api.CampaignRefundOutcome{Campaign: c, RefundedCents: c.BudgetCents - c.SpentCents}, nil
}
func (m *memStore) ApproveCampaign(_ context.Context, id, _ string, _ int64) (api.Campaign, error) {
	c := m.campaigns[id]
	c.Status = api.CampaignStatusActive
	m.campaigns[id] = c
	return c, nil
}
func (m *memStore) RejectCampaign(_ context.Context, id, _, reason string, _ int64) (api.CampaignRefundOutcome, error) {
	c := m.campaigns[id]
	c.Status = api.CampaignStatusRejected
	c.RejectionReason = reason
	m.campaigns[id] = c
	return api.CampaignRefundOutcome{Campaign: c, RefundedCents: c.BudgetCents}, nil
}
func (m *memStore) RecordEvent(_ context.Context, in api.RecordEventInput) (api.RecordEventOutcome, error) {
	if in.ImpressionToken == "bad" {
		return api.RecordEventOutcome{}, api.ErrInvalidImpressionTok
	}
	return api.RecordEventOutcome{
		EventID:             "ev-1:" + in.EventType,
		CampaignID:          "camp-1",
		CreativeID:          "cr-1",
		EventType:           in.EventType,
		Recorded:            true,
		ChargedCents:        1,
		RemainingBudgetCent: 999,
		CampaignStatus:      api.CampaignStatusActive,
	}, nil
}
func (m *memStore) AddNegativeFeedback(_ context.Context, in api.CreateFeedbackInput) (api.NegativeFeedback, error) {
	fb := api.NegativeFeedback{FeedbackID: "fb-1", ViewerAccountID: in.ViewerAccountID, Scope: in.Scope, TargetValue: in.TargetValue, Reason: in.Reason, CreatedAt: in.Now}
	m.feedback[fb.FeedbackID] = fb
	return fb, nil
}
func (m *memStore) ListNegativeFeedback(_ context.Context, _ string) ([]api.NegativeFeedback, error) {
	out := make([]api.NegativeFeedback, 0, len(m.feedback))
	for _, f := range m.feedback {
		out = append(out, f)
	}
	return out, nil
}
func (m *memStore) DeleteNegativeFeedback(_ context.Context, _, id string) error {
	if _, ok := m.feedback[id]; !ok {
		return api.ErrFeedbackNotFound
	}
	delete(m.feedback, id)
	return nil
}

func doJSON(t *testing.T, mux *http.ServeMux, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	return rr
}

func TestHTTPBrandDealsCampaignsEventsFeedbackAndRBAC(t *testing.T) {
	st := newMemStore()
	guard := &fakeGuard{}
	aud := &fakeAudit{}
	routes := newMuxRoutes()

	h := Handlers{
		Store:         st,
		Profiles:      fakeProfiles{},
		PurposeUpload: fakePurposeUpload{},
		Guard:         guard,
		Responder:     testResponder{},
		Audit:         aud,
		Clock:         fakeClock{t: time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)},
	}
	if err := h.Register(routes); err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	if len(routes.routes) != 30 {
		t.Fatalf("expected 30 HTTP routes, got %d", len(routes.routes))
	}

	// Brand creates brief.
	guard.set(&access.Principal{AccountID: "brand-1", UID: 1001}, false)
	rr := doJSON(t, routes.mux, http.MethodPost, "/api/v1/brand-deals/briefs", map[string]any{
		"brandName":      "Acme",
		"title":          "Launch",
		"description":    "Review",
		"budgetMinCents": 10000,
		"budgetMaxCents": 50000,
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("create brief status=%d body=%s", rr.Code, rr.Body.String())
	}

	// Browse briefs anonymously.
	guard.set(nil, false)
	if rr := doJSON(t, routes.mux, http.MethodGet, "/api/v1/brand-deals/briefs", nil); rr.Code != http.StatusOK {
		t.Fatalf("list briefs status=%d", rr.Code)
	}
	if rr := doJSON(t, routes.mux, http.MethodGet, "/api/v1/brand-deals/briefs/brief-1", nil); rr.Code != http.StatusOK {
		t.Fatalf("get brief status=%d", rr.Code)
	}

	// Creator quotes brief.
	guard.set(&access.Principal{AccountID: "creator-1", UID: 2001}, false)
	if rr := doJSON(t, routes.mux, http.MethodPost, "/api/v1/brand-deals/briefs/brief-1/quotes", map[string]any{
		"quotedCents": 30000,
	}); rr.Code != http.StatusCreated {
		t.Fatalf("submit quote status=%d body=%s", rr.Code, rr.Body.String())
	}

	// Stranger cannot read deal.
	guard.set(&access.Principal{AccountID: "stranger", UID: 9999}, false)
	if rr := doJSON(t, routes.mux, http.MethodGet, "/api/v1/brand-deals/deal-1", nil); rr.Code != http.StatusForbidden {
		t.Fatalf("stranger get deal status=%d want 403", rr.Code)
	}

	// Brand funds deal, creator submits deliverable, brand disputes, non-admin blocked on resolve, admin resolves!
	guard.set(&access.Principal{AccountID: "brand-1", UID: 1001}, false)
	if rr := doJSON(t, routes.mux, http.MethodPost, "/api/v1/brand-deals/deal-1/fund", nil); rr.Code != http.StatusOK {
		t.Fatalf("fund deal status=%d", rr.Code)
	}
	guard.set(&access.Principal{AccountID: "creator-1", UID: 2001}, false)
	if rr := doJSON(t, routes.mux, http.MethodPost, "/api/v1/brand-deals/deal-1/submit-deliverable", map[string]any{
		"workKind": "video",
		"workId":   "v-1",
	}); rr.Code != http.StatusOK {
		t.Fatalf("submit deliverable status=%d", rr.Code)
	}
	guard.set(&access.Principal{AccountID: "brand-1", UID: 1001}, false)
	if rr := doJSON(t, routes.mux, http.MethodPost, "/api/v1/brand-deals/deal-1/dispute", map[string]any{"reason": "Quality issue"}); rr.Code != http.StatusOK {
		t.Fatalf("dispute status=%d", rr.Code)
	}
	// Cookie-only (non-Bearer) session rejected with 401 on RequireBearerOnly escrow arbitration;
	// Bearer without admin permission rejected with 403; elevated Bearer admin succeeds with 200!
	if rr := doJSON(t, routes.mux, http.MethodPost, "/api/v1/admin/brand-deals/deal-1/resolve", map[string]any{"action": "refund"}); rr.Code != http.StatusUnauthorized {
		t.Fatalf("cookie-only resolve status=%d want 401", rr.Code)
	}
	guard.set(&access.Principal{AccountID: "brand-1", UID: 1001, AuthMethod: access.AuthBearer}, false)
	if rr := doJSON(t, routes.mux, http.MethodPost, "/api/v1/admin/brand-deals/deal-1/resolve", map[string]any{"action": "refund"}); rr.Code != http.StatusForbidden {
		t.Fatalf("non-admin bearer resolve status=%d want 403", rr.Code)
	}
	guard.set(&access.Principal{AccountID: "admin-1", UID: 1, AuthMethod: access.AuthCookie}, true)
	if rr := doJSON(t, routes.mux, http.MethodPost, "/api/v1/admin/brand-deals/deal-1/resolve", map[string]any{"action": "release", "note": "Valid"}); rr.Code != http.StatusUnauthorized {
		t.Fatalf("cookie-authenticated admin resolve status=%d want 401", rr.Code)
	}
	guard.set(&access.Principal{AccountID: "admin-1", UID: 1, AuthMethod: access.AuthBearer}, true)
	if rr := doJSON(t, routes.mux, http.MethodPost, "/api/v1/admin/brand-deals/deal-1/resolve", map[string]any{"action": "release", "note": "Valid"}); rr.Code != http.StatusOK {
		t.Fatalf("elevated admin resolve status=%d", rr.Code)
	}

	// Self-serve creative upload + campaign lifecycle + admin approval + events + feedback!
	guard.set(&access.Principal{AccountID: "adv-1", UID: 3001}, false)
	if rr := doJSON(t, routes.mux, http.MethodPost, "/api/v1/promotions/creative-upload-sessions", map[string]any{"contentType": "image/webp"}); rr.Code != http.StatusCreated {
		t.Fatalf("upload session status=%d body=%s", rr.Code, rr.Body.String())
	}
	if rr := doJSON(t, routes.mux, http.MethodPost, "/api/v1/promotions/creative-upload-sessions", map[string]any{"contentType": "application/pdf"}); rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("non-image upload must return 422, got %d", rr.Code)
	}
	if rr := doJSON(t, routes.mux, http.MethodPost, "/api/v1/promotions/campaigns", map[string]any{
		"title":         "Promo 1",
		"creativeTitle": "Card 1",
		"billingModel":  "cpm",
		"bidCents":      1000,
		"budgetCents":   5000,
	}); rr.Code != http.StatusCreated {
		t.Fatalf("create campaign status=%d body=%s", rr.Code, rr.Body.String())
	}
	if rr := doJSON(t, routes.mux, http.MethodGet, "/api/v1/promotions/campaigns", nil); rr.Code != http.StatusOK {
		t.Fatalf("list my campaigns status=%d", rr.Code)
	}
	if rr := doJSON(t, routes.mux, http.MethodGet, "/api/v1/promotions/campaigns/camp-1", nil); rr.Code != http.StatusOK {
		t.Fatalf("get campaign status=%d", rr.Code)
	}

	guard.set(&access.Principal{AccountID: "admin-1", UID: 1}, true)
	if rr := doJSON(t, routes.mux, http.MethodGet, "/api/v1/admin/promotions/campaigns", nil); rr.Code != http.StatusOK {
		t.Fatalf("admin list campaigns status=%d", rr.Code)
	}
	if rr := doJSON(t, routes.mux, http.MethodPost, "/api/v1/admin/promotions/campaigns/camp-1/approve", nil); rr.Code != http.StatusOK {
		t.Fatalf("admin approve status=%d", rr.Code)
	}

	guard.set(&access.Principal{AccountID: "adv-1", UID: 3001}, false)
	if rr := doJSON(t, routes.mux, http.MethodPost, "/api/v1/promotions/campaigns/camp-1/pause", nil); rr.Code != http.StatusOK {
		t.Fatalf("pause status=%d", rr.Code)
	}
	if rr := doJSON(t, routes.mux, http.MethodPost, "/api/v1/promotions/campaigns/camp-1/resume", nil); rr.Code != http.StatusOK {
		t.Fatalf("resume status=%d", rr.Code)
	}
	if rr := doJSON(t, routes.mux, http.MethodPost, "/api/v1/promotions/campaigns/camp-1/complete", nil); rr.Code != http.StatusOK {
		t.Fatalf("complete status=%d", rr.Code)
	}

	// Events (bad token -> 422, valid -> 200).
	guard.set(nil, false)
	if rr := doJSON(t, routes.mux, http.MethodPost, "/api/v1/promotions/events", map[string]any{"impressionToken": "bad", "eventType": "impression"}); rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad token event status=%d want 422", rr.Code)
	}
	if rr := doJSON(t, routes.mux, http.MethodPost, "/api/v1/promotions/events", map[string]any{"impressionToken": "valid-tok", "eventType": "impression"}); rr.Code != http.StatusOK {
		t.Fatalf("valid event status=%d", rr.Code)
	}

	// Negative feedback CRUD.
	guard.set(&access.Principal{AccountID: "viewer-1", UID: 4001}, false)
	if rr := doJSON(t, routes.mux, http.MethodPost, "/api/v1/promotions/feedback", map[string]any{"scope": "campaign", "targetValue": "camp-1"}); rr.Code != http.StatusCreated {
		t.Fatalf("add feedback status=%d", rr.Code)
	}
	if rr := doJSON(t, routes.mux, http.MethodGet, "/api/v1/promotions/feedback", nil); rr.Code != http.StatusOK {
		t.Fatalf("list feedback status=%d", rr.Code)
	}
	if rr := doJSON(t, routes.mux, http.MethodDelete, "/api/v1/promotions/feedback/fb-1", nil); rr.Code != http.StatusNoContent {
		t.Fatalf("delete feedback status=%d", rr.Code)
	}
	if rr := doJSON(t, routes.mux, http.MethodDelete, "/api/v1/promotions/feedback/fb-1", nil); rr.Code != http.StatusNotFound {
		t.Fatalf("delete missing feedback status=%d want 404", rr.Code)
	}

	if len(aud.events) < 4 {
		t.Fatalf("expected audit events for financial/admin actions, got %d", len(aud.events))
	}

	// Verify upload signing origin denial returns 403 promotions.origin_denied.
	routesOrigin := newMuxRoutes()
	hOrigin := Handlers{
		Store:         st,
		PurposeUpload: fakePurposeUpload{},
		Guard:         guard,
		Responder:     testResponder{},
		Admission:     denyOriginPolicy{},
	}
	if err := hOrigin.Register(routesOrigin); err != nil {
		t.Fatal(err)
	}
	if rr := doJSON(t, routesOrigin.mux, http.MethodPost, "/api/v1/promotions/creative-upload-sessions", map[string]any{"contentType": "image/png"}); rr.Code != http.StatusForbidden {
		t.Fatalf("origin denied status=%d want 403", rr.Code)
	}
}
