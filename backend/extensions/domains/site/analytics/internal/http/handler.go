// Package httpapi implements the admin BI HTTP transport handlers for domains.analytics.
package httpapi

import (
	"errors"
	"maps"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/analytics/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/analytics/internal/locales"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/analytics/internal/metrics"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/analytics/internal/policy"
)

const (
	PermBIRead   = "admin.bi.read"
	PermBIManage = "admin.bi.manage"

	maxEventBatchSize = 500
)

var auditRollupAction = audit.Define("analytics.bi.rollup")

// Guard structurally matches the permission-guarded facet of sessionguard.decisions@1.
type Guard interface {
	RequirePermission(permission string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

// Handlers binds all HTTP routes owned by domains.analytics.
type Handlers struct {
	Store      api.Store
	Rollup     api.Rollup
	Guard      Guard
	Responder  transport.Responder
	RuntimeCfg runtimecfg.Reader
	Audit      audit.Recorder
	Admission  admission.Policy
	Clock      clock.Source
}

type rangeDTO struct {
	From string `json:"from"`
	To   string `json:"to"`
	Days int    `json:"days"`
}

type deltaDTO struct {
	Current    int64   `json:"current"`
	Previous   int64   `json:"previous"`
	Change     int64   `json:"change"`
	ChangeRate float64 `json:"changeRate"`
}

type overviewPointDTO struct {
	DayKey         string  `json:"dayKey"`
	DAU            int64   `json:"dau"`
	MAU            int64   `json:"mau"`
	Stickiness     float64 `json:"stickiness"`
	NewUsers       int64   `json:"newUsers"`
	ActiveCreators int64   `json:"activeCreators"`
}

type overviewTotalsDTO struct {
	NewUsers        int64 `json:"newUsers"`
	Interactions    int64 `json:"interactions"`
	ContentCreated  int64 `json:"contentCreated"`
	ContentConsumed int64 `json:"contentConsumed"`
}

type overviewDeltasDTO struct {
	DAU          deltaDTO `json:"dau"`
	MAU          deltaDTO `json:"mau"`
	NewUsers     deltaDTO `json:"newUsers"`
	Interactions deltaDTO `json:"interactions"`
}

type overviewPayload struct {
	Range  rangeDTO           `json:"range"`
	Latest overviewPointDTO   `json:"latest"`
	Totals overviewTotalsDTO  `json:"totals"`
	Deltas overviewDeltasDTO  `json:"deltas"`
	Series []overviewPointDTO `json:"series"`
}

type weightedRetentionDTO struct {
	TotalCohortSize int64   `json:"totalCohortSize"`
	D1Rate          float64 `json:"d1Rate"`
	D7Rate          float64 `json:"d7Rate"`
	D30Rate         float64 `json:"d30Rate"`
}

type cohortRowDTO struct {
	CohortDay   string  `json:"cohortDay"`
	CohortSize  int64   `json:"cohortSize"`
	D1Retained  int64   `json:"d1Retained"`
	D7Retained  int64   `json:"d7Retained"`
	D30Retained int64   `json:"d30Retained"`
	D1Rate      float64 `json:"d1Rate"`
	D7Rate      float64 `json:"d7Rate"`
	D30Rate     float64 `json:"d30Rate"`
	ComputedAt  string  `json:"computedAt,omitempty"`
}

type retentionPayload struct {
	Range           rangeDTO             `json:"range"`
	WeightedAverage weightedRetentionDTO `json:"weightedAverage"`
	Cohorts         []cohortRowDTO       `json:"cohorts"`
}

type contentFlowTotalsDTO struct {
	CreatedTotal           int64            `json:"createdTotal"`
	CreatedByGenre         map[string]int64 `json:"createdByGenre"`
	ConsumedViews          int64            `json:"consumedViews"`
	ConsumedPlays          int64            `json:"consumedPlays"`
	ConsumedReads          int64            `json:"consumedReads"`
	ConsumedTotal          int64            `json:"consumedTotal"`
	Interactions           int64            `json:"interactions"`
	AvgDailyActiveCreators float64          `json:"avgDailyActiveCreators"`
}

type contentFlowPointDTO struct {
	DayKey         string           `json:"dayKey"`
	ActiveCreators int64            `json:"activeCreators"`
	CreatedTotal   int64            `json:"createdTotal"`
	CreatedByGenre map[string]int64 `json:"createdByGenre"`
	ConsumedViews  int64            `json:"consumedViews"`
	ConsumedPlays  int64            `json:"consumedPlays"`
	ConsumedReads  int64            `json:"consumedReads"`
	ConsumedTotal  int64            `json:"consumedTotal"`
	Interactions   int64            `json:"interactions"`
}

type contentFlowPayload struct {
	Range  rangeDTO              `json:"range"`
	Totals contentFlowTotalsDTO  `json:"totals"`
	Series []contentFlowPointDTO `json:"series"`
}

type moderationSLASummaryDTO struct {
	LatestBacklog int64   `json:"latestBacklog"`
	TotalResolved int64   `json:"totalResolved"`
	AvgSLASeconds float64 `json:"avgSlaSeconds"`
	TotalBreached int64   `json:"totalBreached"`
	BreachRate    float64 `json:"breachRate"`
}

type moderationSLAPointDTO struct {
	DayKey        string  `json:"dayKey"`
	Backlog       int64   `json:"backlog"`
	Resolved      int64   `json:"resolved"`
	AvgSLASeconds float64 `json:"avgSlaSeconds"`
	BreachedSLA   int64   `json:"breachedSla"`
	BreachRate    float64 `json:"breachRate"`
}

type moderationSLAPayload struct {
	Range            rangeDTO                `json:"range"`
	SLATargetSeconds int                     `json:"slaTargetSeconds"`
	Summary          moderationSLASummaryDTO `json:"summary"`
	Series           []moderationSLAPointDTO `json:"series"`
}

type revenueSummaryDTO struct {
	GrossCents   int64   `json:"grossCents"`
	CoinIssued   int64   `json:"coinIssued"`
	CoinSpent    int64   `json:"coinSpent"`
	NetCoinDelta int64   `json:"netCoinDelta"`
	CoinVelocity float64 `json:"coinVelocity"`
}

type revenuePointDTO struct {
	DayKey       string  `json:"dayKey"`
	GrossCents   int64   `json:"grossCents"`
	CoinIssued   int64   `json:"coinIssued"`
	CoinSpent    int64   `json:"coinSpent"`
	NetCoinDelta int64   `json:"netCoinDelta"`
	CoinVelocity float64 `json:"coinVelocity"`
}

type revenuePayload struct {
	Range   rangeDTO          `json:"range"`
	Summary revenueSummaryDTO `json:"summary"`
	Series  []revenuePointDTO `json:"series"`
}

type ingestEventItem struct {
	Category        string `json:"category"`
	Metric          string `json:"metric"`
	Dimension       string `json:"dimension"`
	ActorID         string `json:"actorId"`
	ActorHash       string `json:"actorHash"`
	IsNewUser       bool   `json:"isNewUser"`
	IsCreator       bool   `json:"isCreator"`
	Value           int64  `json:"value"`
	DurationSeconds int64  `json:"durationSeconds"`
	OccurredAt      string `json:"occurredAt"`
}

type ingestEventsRequest struct {
	Events []ingestEventItem `json:"events"`
}

type ingestEventsPayload struct {
	Accepted int `json:"accepted"`
}

type triggerRollupRequest struct {
	DayKey string `json:"dayKey"`
	From   string `json:"from"`
	To     string `json:"to"`
}

type dailySnapshotDTO struct {
	DayKey                  string           `json:"dayKey"`
	DAU                     int64            `json:"dau"`
	MAU                     int64            `json:"mau"`
	Stickiness              float64          `json:"stickiness"`
	NewUsers                int64            `json:"newUsers"`
	ActiveCreators          int64            `json:"activeCreators"`
	ContentCreated          map[string]int64 `json:"contentCreated"`
	ContentCreatedTotal     int64            `json:"contentCreatedTotal"`
	ContentConsumedViews    int64            `json:"contentConsumedViews"`
	ContentConsumedPlays    int64            `json:"contentConsumedPlays"`
	ContentConsumedReads    int64            `json:"contentConsumedReads"`
	ContentConsumedTotal    int64            `json:"contentConsumedTotal"`
	Interactions            int64            `json:"interactions"`
	ModerationBacklog       int64            `json:"moderationBacklog"`
	ModerationResolved      int64            `json:"moderationResolved"`
	ModerationAvgSLASeconds float64          `json:"moderationAvgSlaSeconds"`
	ModerationBreachedSLA   int64            `json:"moderationBreachedSla"`
	RevenueGrossCents       int64            `json:"revenueGrossCents"`
	CoinIssued              int64            `json:"coinIssued"`
	CoinSpent               int64            `json:"coinSpent"`
	ComputedAt              string           `json:"computedAt,omitempty"`
}

type triggerRollupPayload struct {
	From           string             `json:"from"`
	To             string             `json:"to"`
	DaysComputed   int                `json:"daysComputed"`
	CohortsUpdated int                `json:"cohortsUpdated"`
	Daily          []dailySnapshotDTO `json:"daily"`
	Cohorts        []cohortRowDTO     `json:"cohorts"`
}

// Register contributes all 7 admin BI HTTP routes owned by domains.analytics.
func (h Handlers) Register(routes transport.Routes) error {
	defs := []transport.Route{
		{
			ID:             "GET /api/v1/admin/bi/overview",
			Method:         http.MethodGet,
			Path:           "/api/v1/admin/bi/overview",
			OperationOwner: "analytics",
			OperationName:  "GET /api/v1/admin/bi/overview",
			Permission:     PermBIRead,
			Handle:         h.Guard.RequirePermission(PermBIRead, h.getOverview),
		},
		{
			ID:             "GET /api/v1/admin/bi/retention",
			Method:         http.MethodGet,
			Path:           "/api/v1/admin/bi/retention",
			OperationOwner: "analytics",
			OperationName:  "GET /api/v1/admin/bi/retention",
			Permission:     PermBIRead,
			Handle:         h.Guard.RequirePermission(PermBIRead, h.getRetention),
		},
		{
			ID:             "GET /api/v1/admin/bi/content-flow",
			Method:         http.MethodGet,
			Path:           "/api/v1/admin/bi/content-flow",
			OperationOwner: "analytics",
			OperationName:  "GET /api/v1/admin/bi/content-flow",
			Permission:     PermBIRead,
			Handle:         h.Guard.RequirePermission(PermBIRead, h.getContentFlow),
		},
		{
			ID:             "GET /api/v1/admin/bi/moderation-sla",
			Method:         http.MethodGet,
			Path:           "/api/v1/admin/bi/moderation-sla",
			OperationOwner: "analytics",
			OperationName:  "GET /api/v1/admin/bi/moderation-sla",
			Permission:     PermBIRead,
			Handle:         h.Guard.RequirePermission(PermBIRead, h.getModerationSLA),
		},
		{
			ID:             "GET /api/v1/admin/bi/revenue",
			Method:         http.MethodGet,
			Path:           "/api/v1/admin/bi/revenue",
			OperationOwner: "analytics",
			OperationName:  "GET /api/v1/admin/bi/revenue",
			Permission:     PermBIRead,
			Handle:         h.Guard.RequirePermission(PermBIRead, h.getRevenue),
		},
		{
			ID:             "POST /api/v1/admin/bi/events",
			Method:         http.MethodPost,
			Path:           "/api/v1/admin/bi/events",
			OperationOwner: "analytics",
			OperationName:  "POST /api/v1/admin/bi/events",
			Permission:     PermBIManage,
			Handle:         h.Guard.RequirePermission(PermBIManage, h.ingestEvents),
		},
		{
			ID:             "POST /api/v1/admin/bi/rollup",
			Method:         http.MethodPost,
			Path:           "/api/v1/admin/bi/rollup",
			OperationOwner: "analytics",
			OperationName:  "POST /api/v1/admin/bi/rollup",
			Permission:     PermBIManage,
			Handle:         h.Guard.RequirePermission(PermBIManage, h.triggerRollup),
		},
	}

	for _, rt := range defs {
		if err := routes.AddRoute(rt); err != nil {
			return err
		}
	}
	return nil
}

func (h Handlers) writeErr(w http.ResponseWriter, r *http.Request, status int, code string, params map[string]any, details ...transport.FieldError) {
	transport.WriteError(h.Responder, w, r, locales.Catalog(), status, code, params, details...)
}

func (h Handlers) admit(w http.ResponseWriter, r *http.Request, principal access.Principal) (func(), bool) {
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(principal.AccountID))
	if !allowed {
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "analytics.rate_limited", nil)
		return nil, false
	}
	return release, true
}

func (h Handlers) parseQueryRange(w http.ResponseWriter, r *http.Request) (metrics.DateRange, policy.Config, bool) {
	cfg := policy.Load(r.Context(), h.RuntimeCfg)
	now := clock.Now(h.Clock).UTC()
	q := r.URL.Query()
	dr, err := metrics.ResolveDateRange(q.Get("from"), q.Get("to"), cfg.MaxQueryRangeDays, now)
	if err != nil {
		h.writeRangeErr(w, r, cfg, err)
		return metrics.DateRange{}, cfg, false
	}
	return dr, cfg, true
}

func (h Handlers) writeRangeErr(w http.ResponseWriter, r *http.Request, cfg policy.Config, err error) {
	switch {
	case errors.Is(err, api.ErrRangeTooLarge):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "analytics.range_too_large", map[string]any{"maxDays": cfg.MaxQueryRangeDays})
	case errors.Is(err, api.ErrDisabled):
		h.writeErr(w, r, http.StatusConflict, "analytics.disabled", nil)
	case errors.Is(err, api.ErrInvalidDateRange):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "analytics.invalid_date_range", nil)
	default:
		transport.ReportResult(r.Context(), transport.Failure(err))
		h.writeErr(w, r, http.StatusServiceUnavailable, "analytics.service_unavailable", nil)
	}
}

func (h Handlers) getOverview(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admit(w, r, principal)
	if !ok {
		return
	}
	defer release()

	dr, _, ok := h.parseQueryRange(w, r)
	if !ok {
		return
	}
	prevRange, err := metrics.PreviousPeriod(dr)
	if err != nil {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "analytics.invalid_date_range", nil)
		return
	}

	snaps, err := h.Store.ListDailySnapshots(r.Context(), dr.From, dr.To)
	if err != nil {
		transport.ReportResult(r.Context(), transport.Failure(err))
		h.writeErr(w, r, http.StatusServiceUnavailable, "analytics.service_unavailable", nil)
		return
	}
	prevSnaps, err := h.Store.ListDailySnapshots(r.Context(), prevRange.From, prevRange.To)
	if err != nil {
		transport.ReportResult(r.Context(), transport.Failure(err))
		h.writeErr(w, r, http.StatusServiceUnavailable, "analytics.service_unavailable", nil)
		return
	}

	series := make([]overviewPointDTO, 0, len(snaps))
	var totals overviewTotalsDTO
	var latest overviewPointDTO
	for _, s := range snaps {
		pt := overviewPointDTO{
			DayKey:         s.DayKey,
			DAU:            s.DAU,
			MAU:            s.MAU,
			Stickiness:     metrics.Stickiness(s.DAU, s.MAU),
			NewUsers:       s.NewUsers,
			ActiveCreators: s.ActiveCreators,
		}
		series = append(series, pt)
		latest = pt
		totals.NewUsers += s.NewUsers
		totals.Interactions += s.Interactions
		totals.ContentCreated += s.ContentCreatedTotal
		totals.ContentConsumed += s.ContentConsumed.Total
	}

	var prevLatestDAU, prevLatestMAU, prevNewUsers, prevInteractions int64
	for _, s := range prevSnaps {
		prevLatestDAU = s.DAU
		prevLatestMAU = s.MAU
		prevNewUsers += s.NewUsers
		prevInteractions += s.Interactions
	}

	transport.ReportResult(r.Context(), transport.Succeeded)
	h.Responder.OK(w, r, overviewPayload{
		Range:  toRangeDTO(dr),
		Latest: latest,
		Totals: totals,
		Deltas: overviewDeltasDTO{
			DAU:          toDeltaDTO(metrics.Delta(latest.DAU, prevLatestDAU)),
			MAU:          toDeltaDTO(metrics.Delta(latest.MAU, prevLatestMAU)),
			NewUsers:     toDeltaDTO(metrics.Delta(totals.NewUsers, prevNewUsers)),
			Interactions: toDeltaDTO(metrics.Delta(totals.Interactions, prevInteractions)),
		},
		Series: series,
	})
}

func (h Handlers) getRetention(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admit(w, r, principal)
	if !ok {
		return
	}
	defer release()

	dr, _, ok := h.parseQueryRange(w, r)
	if !ok {
		return
	}

	cohorts, err := h.Store.ListCohortSnapshots(r.Context(), dr.From, dr.To)
	if err != nil {
		transport.ReportResult(r.Context(), transport.Failure(err))
		h.writeErr(w, r, http.StatusServiceUnavailable, "analytics.service_unavailable", nil)
		return
	}

	weighted := metrics.WeightedCohortRetention(cohorts)
	rows := make([]cohortRowDTO, 0, len(cohorts))
	for _, c := range cohorts {
		rows = append(rows, toCohortRowDTO(c))
	}

	transport.ReportResult(r.Context(), transport.Succeeded)
	h.Responder.OK(w, r, retentionPayload{
		Range: toRangeDTO(dr),
		WeightedAverage: weightedRetentionDTO{
			TotalCohortSize: weighted.TotalCohortSize,
			D1Rate:          weighted.D1Rate,
			D7Rate:          weighted.D7Rate,
			D30Rate:         weighted.D30Rate,
		},
		Cohorts: rows,
	})
}

func (h Handlers) getContentFlow(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admit(w, r, principal)
	if !ok {
		return
	}
	defer release()

	dr, _, ok := h.parseQueryRange(w, r)
	if !ok {
		return
	}

	snaps, err := h.Store.ListDailySnapshots(r.Context(), dr.From, dr.To)
	if err != nil {
		transport.ReportResult(r.Context(), transport.Failure(err))
		h.writeErr(w, r, http.StatusServiceUnavailable, "analytics.service_unavailable", nil)
		return
	}

	totals := contentFlowTotalsDTO{CreatedByGenre: map[string]int64{}}
	series := make([]contentFlowPointDTO, 0, len(snaps))
	var creatorSum int64
	for _, s := range snaps {
		genreCopy := map[string]int64{}
		if len(s.ContentCreated) > 0 {
			genreCopy = maps.Clone(s.ContentCreated)
			for g, v := range s.ContentCreated {
				totals.CreatedByGenre[g] += v
			}
		}
		totals.CreatedTotal += s.ContentCreatedTotal
		totals.ConsumedViews += s.ContentConsumed.Views
		totals.ConsumedPlays += s.ContentConsumed.Plays
		totals.ConsumedReads += s.ContentConsumed.Reads
		totals.ConsumedTotal += s.ContentConsumed.Total
		totals.Interactions += s.Interactions
		creatorSum += s.ActiveCreators

		series = append(series, contentFlowPointDTO{
			DayKey:         s.DayKey,
			ActiveCreators: s.ActiveCreators,
			CreatedTotal:   s.ContentCreatedTotal,
			CreatedByGenre: genreCopy,
			ConsumedViews:  s.ContentConsumed.Views,
			ConsumedPlays:  s.ContentConsumed.Plays,
			ConsumedReads:  s.ContentConsumed.Reads,
			ConsumedTotal:  s.ContentConsumed.Total,
			Interactions:   s.Interactions,
		})
	}
	if len(snaps) > 0 {
		totals.AvgDailyActiveCreators = math.Round((float64(creatorSum)/float64(len(snaps)))*100) / 100
	}

	transport.ReportResult(r.Context(), transport.Succeeded)
	h.Responder.OK(w, r, contentFlowPayload{
		Range:  toRangeDTO(dr),
		Totals: totals,
		Series: series,
	})
}

func (h Handlers) getModerationSLA(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admit(w, r, principal)
	if !ok {
		return
	}
	defer release()

	dr, cfg, ok := h.parseQueryRange(w, r)
	if !ok {
		return
	}

	snaps, err := h.Store.ListDailySnapshots(r.Context(), dr.From, dr.To)
	if err != nil {
		transport.ReportResult(r.Context(), transport.Failure(err))
		h.writeErr(w, r, http.StatusServiceUnavailable, "analytics.service_unavailable", nil)
		return
	}

	var (
		latestBacklog int64
		totalResolved int64
		totalBreached int64
		weightedSLA   float64
	)
	series := make([]moderationSLAPointDTO, 0, len(snaps))
	for _, s := range snaps {
		latestBacklog = s.ModerationBacklog
		totalResolved += s.ModerationResolved
		totalBreached += s.ModerationBreachedSLA
		weightedSLA += s.ModerationAvgSLASeconds * float64(s.ModerationResolved)

		series = append(series, moderationSLAPointDTO{
			DayKey:        s.DayKey,
			Backlog:       s.ModerationBacklog,
			Resolved:      s.ModerationResolved,
			AvgSLASeconds: s.ModerationAvgSLASeconds,
			BreachedSLA:   s.ModerationBreachedSLA,
			BreachRate:    metrics.SLABreachRate(s.ModerationBreachedSLA, s.ModerationResolved),
		})
	}
	var avgSLA float64
	if totalResolved > 0 {
		avgSLA = math.Round((weightedSLA/float64(totalResolved))*100) / 100
	}

	transport.ReportResult(r.Context(), transport.Succeeded)
	h.Responder.OK(w, r, moderationSLAPayload{
		Range:            toRangeDTO(dr),
		SLATargetSeconds: cfg.ModerationSLATargetSeconds,
		Summary: moderationSLASummaryDTO{
			LatestBacklog: latestBacklog,
			TotalResolved: totalResolved,
			AvgSLASeconds: avgSLA,
			TotalBreached: totalBreached,
			BreachRate:    metrics.SLABreachRate(totalBreached, totalResolved),
		},
		Series: series,
	})
}

func (h Handlers) getRevenue(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admit(w, r, principal)
	if !ok {
		return
	}
	defer release()

	dr, _, ok := h.parseQueryRange(w, r)
	if !ok {
		return
	}

	snaps, err := h.Store.ListDailySnapshots(r.Context(), dr.From, dr.To)
	if err != nil {
		transport.ReportResult(r.Context(), transport.Failure(err))
		h.writeErr(w, r, http.StatusServiceUnavailable, "analytics.service_unavailable", nil)
		return
	}

	var grossCents, coinIssued, coinSpent int64
	series := make([]revenuePointDTO, 0, len(snaps))
	for _, s := range snaps {
		grossCents += s.RevenueGrossCents
		coinIssued += s.CoinIssued
		coinSpent += s.CoinSpent
		series = append(series, revenuePointDTO{
			DayKey:       s.DayKey,
			GrossCents:   s.RevenueGrossCents,
			CoinIssued:   s.CoinIssued,
			CoinSpent:    s.CoinSpent,
			NetCoinDelta: s.CoinIssued - s.CoinSpent,
			CoinVelocity: metrics.CoinVelocity(s.CoinSpent, s.CoinIssued),
		})
	}

	transport.ReportResult(r.Context(), transport.Succeeded)
	h.Responder.OK(w, r, revenuePayload{
		Range: toRangeDTO(dr),
		Summary: revenueSummaryDTO{
			GrossCents:   grossCents,
			CoinIssued:   coinIssued,
			CoinSpent:    coinSpent,
			NetCoinDelta: coinIssued - coinSpent,
			CoinVelocity: metrics.CoinVelocity(coinSpent, coinIssued),
		},
		Series: series,
	})
}

func (h Handlers) ingestEvents(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admit(w, r, principal)
	if !ok {
		return
	}
	defer release()

	var req ingestEventsRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	if len(req.Events) == 0 || len(req.Events) > maxEventBatchSize {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "analytics.invalid_events", map[string]any{"maxBatch": maxEventBatchSize})
		return
	}

	now := clock.Now(h.Clock).UTC()
	events := make([]api.Event, 0, len(req.Events))
	for _, item := range req.Events {
		cat := strings.ToLower(strings.TrimSpace(item.Category))
		metric := strings.ToLower(strings.TrimSpace(item.Metric))
		if !api.ValidCategory(cat) || metric == "" || item.Value < 0 || item.DurationSeconds < 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "analytics.invalid_events", map[string]any{"maxBatch": maxEventBatchSize})
			return
		}
		occurredAt := now
		if rawTS := strings.TrimSpace(item.OccurredAt); rawTS != "" {
			parsed, err := time.Parse(time.RFC3339Nano, rawTS)
			if err != nil {
				parsed, err = time.Parse(time.RFC3339, rawTS)
				if err != nil {
					h.writeErr(w, r, http.StatusUnprocessableEntity, "analytics.invalid_events", map[string]any{"maxBatch": maxEventBatchSize})
					return
				}
			}
			occurredAt = parsed.UTC()
		}
		actorRef := strings.TrimSpace(item.ActorHash)
		if actorRef == "" {
			actorRef = strings.TrimSpace(item.ActorID)
		}
		events = append(events, api.Event{
			DayKey:          occurredAt.Format(api.DayKeyLayout),
			Category:        cat,
			Metric:          metric,
			Dimension:       strings.TrimSpace(item.Dimension),
			ActorHash:       api.HashActor(actorRef),
			IsNewUser:       item.IsNewUser,
			IsCreator:       item.IsCreator,
			Value:           item.Value,
			DurationSeconds: item.DurationSeconds,
			OccurredAt:      occurredAt,
		})
	}

	accepted, err := h.Store.RecordBatch(r.Context(), events)
	if err != nil {
		if errors.Is(err, api.ErrInvalidEvent) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "analytics.invalid_events", map[string]any{"maxBatch": maxEventBatchSize})
			return
		}
		transport.ReportResult(r.Context(), transport.Failure(err))
		h.writeErr(w, r, http.StatusServiceUnavailable, "analytics.service_unavailable", nil)
		return
	}

	transport.ReportResult(r.Context(), transport.Succeeded)
	h.Responder.Created(w, r, ingestEventsPayload{Accepted: accepted})
}

func (h Handlers) triggerRollup(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admit(w, r, principal)
	if !ok {
		return
	}
	defer release()

	var req triggerRollupRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}

	cfg := policy.Load(r.Context(), h.RuntimeCfg)
	now := clock.Now(h.Clock).UTC()
	dayKey := strings.TrimSpace(req.DayKey)
	fromDay := strings.TrimSpace(req.From)
	toDay := strings.TrimSpace(req.To)

	if dayKey != "" && (fromDay != "" || toDay != "") {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "analytics.invalid_rollup_request", nil)
		return
	}

	if dayKey != "" {
		if _, err := metrics.ParseDayKey(dayKey); err != nil {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "analytics.invalid_date_range", nil)
			return
		}
		summary, err := h.Rollup.RollupDay(r.Context(), dayKey)
		if err != nil {
			// Audit failed rollup attempt while preserving error response to caller.
			_ = audit.Emit(r.Context(), h.Audit, audit.Event{
				Action:  auditRollupAction,
				Actor:   audit.UUID(principal.AccountID),
				Object:  audit.Ref("bi_range", dayKey),
				Outcome: audit.WriteFailure(err),
			})
			h.writeRangeErr(w, r, cfg, err)
			return
		}
		// Compliance audit trail for manual BI rollup trigger.
		_ = audit.Emit(r.Context(), h.Audit, audit.Event{
			Action:  auditRollupAction,
			Actor:   audit.UUID(principal.AccountID),
			Object:  audit.Ref("bi_range", dayKey),
			Outcome: audit.Succeeded,
		})
		cohorts := make([]cohortRowDTO, 0, len(summary.Cohorts))
		for _, c := range summary.Cohorts {
			cohorts = append(cohorts, toCohortRowDTO(c))
		}
		transport.ReportResult(r.Context(), transport.Succeeded)
		h.Responder.OK(w, r, triggerRollupPayload{
			From:           dayKey,
			To:             dayKey,
			DaysComputed:   1,
			CohortsUpdated: len(cohorts),
			Daily:          []dailySnapshotDTO{toDailySnapshotDTO(summary.Daily)},
			Cohorts:        cohorts,
		})
		return
	}

	if fromDay == "" && toDay == "" {
		today := metrics.FormatDayKey(now)
		fromDay, toDay = today, today
	} else {
		dr, err := metrics.ResolveDateRange(fromDay, toDay, cfg.MaxQueryRangeDays, now)
		if err != nil {
			h.writeRangeErr(w, r, cfg, err)
			return
		}
		fromDay, toDay = dr.From, dr.To
	}

	rangeKey := fromDay + ".." + toDay
	summary, err := h.Rollup.RollupRange(r.Context(), fromDay, toDay)
	if err != nil {
		// Audit failed range rollup attempt while returning domain error to caller.
		_ = audit.Emit(r.Context(), h.Audit, audit.Event{
			Action:  auditRollupAction,
			Actor:   audit.UUID(principal.AccountID),
			Object:  audit.Ref("bi_range", rangeKey),
			Outcome: audit.WriteFailure(err),
		})
		h.writeRangeErr(w, r, cfg, err)
		return
	}

	// Compliance audit trail for manual BI range rollup trigger.
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  auditRollupAction,
		Actor:   audit.UUID(principal.AccountID),
		Object:  audit.Ref("bi_range", rangeKey),
		Outcome: audit.Succeeded,
	})

	daily := make([]dailySnapshotDTO, 0, len(summary.Daily))
	for _, d := range summary.Daily {
		daily = append(daily, toDailySnapshotDTO(d))
	}
	cohorts := make([]cohortRowDTO, 0, len(summary.Cohorts))
	for _, c := range summary.Cohorts {
		cohorts = append(cohorts, toCohortRowDTO(c))
	}
	transport.ReportResult(r.Context(), transport.Succeeded)
	h.Responder.OK(w, r, triggerRollupPayload{
		From:           summary.FromDay,
		To:             summary.ToDay,
		DaysComputed:   summary.DaysComputed,
		CohortsUpdated: summary.CohortsUpdated,
		Daily:          daily,
		Cohorts:        cohorts,
	})
}

func toRangeDTO(r metrics.DateRange) rangeDTO {
	return rangeDTO{From: r.From, To: r.To, Days: r.Days}
}

func toDeltaDTO(d metrics.PeriodDelta) deltaDTO {
	return deltaDTO{
		Current:    d.Current,
		Previous:   d.Previous,
		Change:     d.Change,
		ChangeRate: d.ChangeRate,
	}
}

func toCohortRowDTO(c api.CohortSnapshot) cohortRowDTO {
	computed := ""
	if !c.ComputedAt.IsZero() {
		computed = c.ComputedAt.UTC().Format(time.RFC3339)
	}
	return cohortRowDTO{
		CohortDay:   c.CohortDay,
		CohortSize:  c.CohortSize,
		D1Retained:  c.D1Retained,
		D7Retained:  c.D7Retained,
		D30Retained: c.D30Retained,
		D1Rate:      c.D1Rate,
		D7Rate:      c.D7Rate,
		D30Rate:     c.D30Rate,
		ComputedAt:  computed,
	}
}

func toDailySnapshotDTO(d api.DailySnapshot) dailySnapshotDTO {
	computed := ""
	if !d.ComputedAt.IsZero() {
		computed = d.ComputedAt.UTC().Format(time.RFC3339)
	}
	genres := map[string]int64{}
	if len(d.ContentCreated) > 0 {
		genres = maps.Clone(d.ContentCreated)
	}
	return dailySnapshotDTO{
		DayKey:                  d.DayKey,
		DAU:                     d.DAU,
		MAU:                     d.MAU,
		Stickiness:              metrics.Stickiness(d.DAU, d.MAU),
		NewUsers:                d.NewUsers,
		ActiveCreators:          d.ActiveCreators,
		ContentCreated:          genres,
		ContentCreatedTotal:     d.ContentCreatedTotal,
		ContentConsumedViews:    d.ContentConsumed.Views,
		ContentConsumedPlays:    d.ContentConsumed.Plays,
		ContentConsumedReads:    d.ContentConsumed.Reads,
		ContentConsumedTotal:    d.ContentConsumed.Total,
		Interactions:            d.Interactions,
		ModerationBacklog:       d.ModerationBacklog,
		ModerationResolved:      d.ModerationResolved,
		ModerationAvgSLASeconds: d.ModerationAvgSLASeconds,
		ModerationBreachedSLA:   d.ModerationBreachedSLA,
		RevenueGrossCents:       d.RevenueGrossCents,
		CoinIssued:              d.CoinIssued,
		CoinSpent:               d.CoinSpent,
		ComputedAt:              computed,
	}
}
