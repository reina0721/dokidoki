package httpapi

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/space/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/space/internal/locales"
)

const (
	tabAll     = "all"
	tabVideo   = "video"
	tabMoment  = "moment"
	tabArticle = "article"

	sortLatest  = "latest"
	sortPopular = "popular"

	maxSearchQueryRunes = 100
)

// AccountSummary structurally matches accounts.directory@1.
type AccountSummary = struct {
	AccountID string
	UID       int64
	Email     string
	Roles     []string
	CreatedAt int64
}

// AccountDirectory structurally matches accounts.directory@1.
type AccountDirectory interface {
	ByAccountID(ctx context.Context, accountID string) (AccountSummary, bool, error)
	ByUID(ctx context.Context, uid int64) (AccountSummary, bool, error)
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]AccountSummary, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]AccountSummary, error)
}

// InteractionPrivacy structurally matches profiles.interaction-privacy@1.
type InteractionPrivacy = struct {
	TimelineRange                string
	AllowDirectMessage           string
	AllowMention                 string
	DefaultOriginalImageDownload string
	DefaultWatermarkEnabled      bool
	WatermarkText                string
	DisallowSearchIndexing       bool
	DisallowAICrawling           bool
}

// InteractionPrivacyReader structurally matches profiles.interaction-privacy@1.
type InteractionPrivacyReader interface {
	InteractionPrivacy(ctx context.Context, accountID string) (InteractionPrivacy, error)
}

// BlockingRelations structurally matches blocking.relations@1.
type BlockingRelations interface {
	BlockRelations(context.Context, string, string, int64) (bool, bool, bool, error)
}

// Guard structurally matches sessionguard.decisions@1.
type Guard interface {
	Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	EvaluateCompliance(ctx context.Context, principal *access.Principal, contentRating string, youthApproved bool) (access.ComplianceDecision, error)
}

// Handlers binds the HTTP routes owned by domains.space.
type Handlers struct {
	Providers api.ProviderRegistry
	Accounts  AccountDirectory
	Guard     Guard
	Responder transport.Responder
	Privacy   InteractionPrivacyReader
	Blocking  BlockingRelations
	Clock     clock.Source
	Admission admission.Policy
}

// Register contributes the user space works search & tabbed aggregation endpoint.
func (h Handlers) Register(routes transport.Routes) error {
	return routes.AddRoute(transport.Route{
		ID:             "GET /api/v1/users/{uid}/works",
		Method:         http.MethodGet,
		Path:           "/api/v1/users/{uid}/works",
		OperationOwner: "space",
		OperationName:  "GET /api/v1/users/{uid}/works",
		Handle:         h.Guard.Optional(h.getUserWorks),
	})
}

func (h Handlers) writeErr(w http.ResponseWriter, r *http.Request, status int, code string, details ...transport.FieldError) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteError(h.Responder, w, r, locales.Catalog(), status, code, nil, details...)
}

func (h Handlers) writeRateLimited(w http.ResponseWriter, r *http.Request, retryAfter int) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "space.rate_limited", nil)
}

func validTab(tab string) bool {
	switch tab {
	case tabAll, tabVideo, tabMoment, tabArticle:
		return true
	default:
		return false
	}
}

func validSort(sortMode string) bool {
	return sortMode == sortLatest || sortMode == sortPopular
}

func computeMinCreatedAt(timelineRange string, now time.Time) int64 {
	switch strings.ToLower(strings.TrimSpace(timelineRange)) {
	case "3d":
		return now.UTC().Add(-3 * 24 * time.Hour).UnixMilli()
	case "6m":
		return now.UTC().AddDate(0, -6, 0).UnixMilli()
	default:
		return 0
	}
}

func workSortKey(w content.WorkSummary, sortMode string) int64 {
	if sortMode == sortPopular {
		return w.Popularity
	}
	return w.CreatedAt
}

func compareWorks(a, b content.WorkSummary, sortMode string) int {
	ka, kb := workSortKey(a, sortMode), workSortKey(b, sortMode)
	if ka != kb {
		if ka > kb {
			return -1
		}
		return 1
	}
	if a.ID != b.ID {
		if a.ID > b.ID {
			return -1
		}
		return 1
	}
	return strings.Compare(a.Kind, b.Kind)
}

func afterCursor(w content.WorkSummary, sortMode string, cur spaceCursor) bool {
	k := workSortKey(w, sortMode)
	if k < cur.T {
		return true
	}
	if k == cur.T && w.ID < cur.ID {
		return true
	}
	return false
}

type providerStream struct {
	items   []content.WorkSummary
	index   int
	hasMore bool
}

func mergeProviderStreams(streams []providerStream, sortMode string, limit int) ([]content.WorkSummary, bool) {
	merged := make([]content.WorkSummary, 0, limit)
	for len(merged) < limit {
		bestIdx := -1
		for i := range streams {
			if streams[i].index >= len(streams[i].items) {
				continue
			}
			if bestIdx < 0 || compareWorks(streams[i].items[streams[i].index], streams[bestIdx].items[streams[bestIdx].index], sortMode) < 0 {
				bestIdx = i
			}
		}
		if bestIdx < 0 {
			break
		}
		merged = append(merged, streams[bestIdx].items[streams[bestIdx].index])
		streams[bestIdx].index++
	}
	hasMore := false
	for i := range streams {
		if streams[i].index < len(streams[i].items) || streams[i].hasMore {
			hasMore = true
			break
		}
	}
	return merged, hasMore
}

func (h Handlers) getUserWorks(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var sub admission.Subject
	if viewer != nil {
		sub = admission.VerifiedUUID(viewer.AccountID)
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Lookup, sub)
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	uid, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("uid")), 10, 64)
	if err != nil || uid <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "space.invalid_uid")
		return
	}

	q := r.URL.Query()
	tab := strings.ToLower(strings.TrimSpace(q.Get("tab")))
	if tab == "" {
		tab = tabAll
	}
	if !validTab(tab) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "space.invalid_tab")
		return
	}

	searchQuery := strings.TrimSpace(q.Get("q"))
	if utf8.RuneCountInString(searchQuery) > maxSearchQueryRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "space.invalid_query")
		return
	}

	sortMode := strings.ToLower(strings.TrimSpace(q.Get("sort")))
	if sortMode == "" {
		sortMode = sortLatest
	}
	if !validSort(sortMode) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "space.invalid_sort")
		return
	}

	cp, errs := transport.ParseCursorPage(q, 20, 100)
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "space.invalid_pagination", errs...)
		return
	}
	var (
		cur       spaceCursor
		hasCursor bool
	)
	if cp.Cursor != "" {
		if err := transport.DecodeCursor(cp.Cursor, &cur); err != nil || cur.T < 0 || strings.TrimSpace(cur.ID) == "" {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "space.invalid_cursor")
			return
		}
		cur.ID = strings.TrimSpace(cur.ID)
		hasCursor = true
	}

	if h.Accounts == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "space.service_unavailable")
		return
	}
	owner, found, err := h.Accounts.ByUID(r.Context(), uid)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "space.service_unavailable")
		return
	}
	if !found || owner.AccountID == "" {
		h.writeErr(w, r, http.StatusNotFound, "space.user_not_found")
		return
	}

	var viewerAccountID string
	if viewer != nil {
		viewerAccountID = viewer.AccountID
	}
	isOwner := viewerAccountID != "" && viewerAccountID == owner.AccountID

	if h.Blocking != nil && viewerAccountID != "" && !isOwner {
		blocked, byOther, _, bErr := h.Blocking.BlockRelations(r.Context(), viewerAccountID, owner.AccountID, owner.UID)
		if bErr != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "space.service_unavailable")
			return
		}
		if blocked || byOther {
			h.writeErr(w, r, http.StatusForbidden, "space.user_blocked")
			return
		}
	}

	var youthOnly bool
	if h.Guard != nil {
		decision, cErr := h.Guard.EvaluateCompliance(r.Context(), viewer, access.RatingAll, true)
		if cErr != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "space.service_unavailable")
			return
		}
		if !decision.Allowed {
			h.writeErr(w, r, http.StatusForbidden, "space.youth_restricted")
			return
		}
		youthOnly = decision.YouthOnly
	}

	var minCreatedAt int64
	if h.Privacy != nil {
		priv, pErr := h.Privacy.InteractionPrivacy(r.Context(), owner.AccountID)
		if pErr != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "space.service_unavailable")
			return
		}
		transport.ApplyIndexingHeaders(w.Header(), priv.DisallowSearchIndexing, priv.DisallowAICrawling)
		if !isOwner {
			minCreatedAt = computeMinCreatedAt(priv.TimelineRange, clock.Now(h.Clock))
		}
	}

	baseQuery := content.SpaceQuery{
		AuthorAccountID: owner.AccountID,
		ViewerAccountID: viewerAccountID,
		Query:           searchQuery,
		Sort:            sortMode,
		MinCreatedAt:    minCreatedAt,
		YouthOnly:       youthOnly,
	}

	tabCounts := map[string]int64{
		tabAll:     0,
		tabVideo:   0,
		tabMoment:  0,
		tabArticle: 0,
	}

	var allProviders []content.SpaceProvider
	if h.Providers != nil {
		allProviders = h.Providers.All()
	}

	for _, prov := range allProviders {
		if prov.CountWorks == nil {
			continue
		}
		n, cErr := prov.CountWorks(r.Context(), baseQuery)
		if cErr != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "space.service_unavailable")
			return
		}
		if n < 0 {
			n = 0
		}
		tabCounts[prov.Kind] = n
		tabCounts[tabAll] += n
	}

	var targetProviders []content.SpaceProvider
	if tab == tabAll {
		targetProviders = allProviders
	} else if h.Providers != nil {
		if prov, ok := h.Providers.Get(tab); ok {
			targetProviders = []content.SpaceProvider{prov}
		}
	}

	listQuery := baseQuery
	listQuery.Limit = cp.Limit + 1
	if hasCursor {
		listQuery.CursorTime = cur.T
		listQuery.CursorID = cur.ID
	}

	streams := make([]providerStream, 0, len(targetProviders))
	for _, prov := range targetProviders {
		if prov.ListWorks == nil {
			continue
		}
		rows, provMore, lErr := prov.ListWorks(r.Context(), listQuery)
		if lErr != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "space.service_unavailable")
			return
		}
		filtered := make([]content.WorkSummary, 0, len(rows))
		for _, item := range rows {
			if item.Kind == "" {
				item.Kind = prov.Kind
			}
			if youthOnly && !item.YouthApproved {
				continue
			}
			if minCreatedAt > 0 && item.CreatedAt < minCreatedAt {
				continue
			}
			if hasCursor && !afterCursor(item, sortMode, cur) {
				continue
			}
			filtered = append(filtered, item)
		}
		slices.SortFunc(filtered, func(a, b content.WorkSummary) int {
			return compareWorks(a, b, sortMode)
		})
		streams = append(streams, providerStream{
			items:   filtered,
			hasMore: provMore,
		})
	}

	merged, hasMore := mergeProviderStreams(streams, sortMode, cp.Limit)
	dtos := make([]WorkSummaryDTO, 0, len(merged))
	for _, item := range merged {
		dtos = append(dtos, toWorkSummaryDTO(item))
	}

	var nextCursor string
	if hasMore && len(merged) > 0 {
		last := merged[len(merged)-1]
		if tok, encErr := transport.EncodeCursor(spaceCursor{
			T:  workSortKey(last, sortMode),
			ID: last.ID,
		}); encErr == nil {
			nextCursor = tok
		}
	}

	h.Responder.OK(w, r, SpaceWorksData{
		TabCounts: tabCounts,
		Items:     dtos,
	}, &transport.Meta{
		Page: &transport.PageMeta{
			PageSize:   cp.Limit,
			HasMore:    hasMore,
			NextCursor: nextCursor,
		},
	})
}
