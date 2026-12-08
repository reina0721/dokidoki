package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/internal/locales"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/internal/ranking"
)

const (
	permPartitionsWrite = "admin.partitions.write"
	permDiscoveryCurate = "admin.discovery.curate"

	maxSlugLen        = 64
	maxTitleRunes     = 200
	maxDescRunes      = 500
	maxBlurbRunes     = 600
	maxTagsCount      = 24
	maxTagRunes       = 40
	maxWeeklyItems    = 100
	maxPlaceNameRunes = 120
	maxCityCodeLen    = 32
	maxBodyBytes      = 1 << 20
)

var rePartitionSlug = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

// Guard structurally matches sessionguard.decisions@1.
type Guard interface {
	Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	CheckCompliance(w http.ResponseWriter, r *http.Request, principal *access.Principal, contentRating string, youthApproved bool) (access.ComplianceDecision, bool)
}

// BlockRuleSet structurally matches blocking.content-policy@1.
type BlockRuleSet = struct {
	Viewer      string
	Authors     []*string
	Tags        []float64
	Keywords    []string
	Expressions []*string
}

// ContentPolicy structurally matches blocking.content-policy@1.
type ContentPolicy interface {
	ForAccount(context.Context, string) (BlockRuleSet, error)
	TextFilter(context.Context, string) (func(string) bool, error)
}

// ResolvedTagCard structurally matches tags.resolve@1.0.0.
type ResolvedTagCard = struct {
	TagID           int64
	CanonicalTagID  int64
	DefaultLocale   string
	DisplayName     string
	MergedIntoTagID int64
	Locked          bool
}

// TagResolver structurally matches tags.resolve@1.0.0.
type TagResolver interface {
	CanonicalizeIDs(ctx context.Context, ids []int64) ([]int64, error)
	ExpandQueryIDs(ctx context.Context, ids []int64, includeChildren bool) ([]int64, error)
	BatchCardsLocalized(ctx context.Context, ids []int64, locales []string) (map[int64]ResolvedTagCard, error)
}

// PromotionRequest structurally matches promotions.feed-injector@1.0.0.
type PromotionRequest = struct {
	Surface         string // "for_you" | "following_feed"
	ViewerAccountID string
	Partition       string
	Kind            string
	YouthOnly       bool
	ViewerIsVIP     bool
	PageLimit       int
	PageOffset      int
	OrganicKeys     []string
	BlockedAuthors  []string
	BlockedTags     []string
	BlockedTopics   []string
	ExcludedKeys    []string
}

// PromotedSlot structurally matches promotions.feed-injector@1.0.0.
type PromotedSlot = struct {
	InsertIndex     int
	CampaignID      string
	CreativeID      string
	AdvertiserUID   int64
	TargetKind      string
	TargetID        string
	Title           string
	Summary         string
	CoverURL        string
	LandingURL      string
	Badge           string
	DisclosureText  string
	ImpressionToken string
}

// FeedPromotionInjector structurally matches promotions.feed-injector@1.0.0.
type FeedPromotionInjector interface {
	SelectSlots(ctx context.Context, req PromotionRequest) ([]PromotedSlot, error)
}

// UserPreferences structurally matches profiles.preferences@1.
type UserPreferences = struct {
	Locale        string
	Timezone      string
	UnitSystem    string
	ReducedMotion bool
	NoViewHistory bool
}

// PreferencesReader structurally matches profiles.preferences@1.
type PreferencesReader interface {
	PreferencesByAccountID(ctx context.Context, accountID string) (UserPreferences, bool, error)
}

// RelatedPreferencesReader is an optional extension interface that profiles.preferences@1
// providers or test doubles may implement to expose the user's noRelatedVideos opt-out.
type RelatedPreferencesReader interface {
	NoRelatedVideos(ctx context.Context, accountID string) (bool, error)
}

// InterestPreferencesReader is an optional extension interface that profiles.preferences@1
// providers or test doubles may implement to expose onboarding interest tags.
type InterestPreferencesReader interface {
	InterestTags(ctx context.Context, accountID string) ([]string, error)
}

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

// ProfileCard structurally matches profiles.cards@1.
type ProfileCard = struct {
	AccountID string
	UID       int64
	Username  string
	Nickname  string
	Avatar    string
	Signature string
	Gender    string
}

// ProfileCards structurally matches profiles.cards@1.
type ProfileCards interface {
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]ProfileCard, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]ProfileCard, error)
}

// Handlers binds all HTTP routes owned by domains.discovery.
type Handlers struct {
	Store         api.Store
	Guard         Guard
	Responder     transport.Responder
	RuntimeCfg    runtimecfg.Reader
	HotCache      hotcache.Factory
	ContentPolicy ContentPolicy
	Tags          TagResolver
	Promotions    FeedPromotionInjector
	Entitlements  entitlement.Evaluator
	Preferences   PreferencesReader
	Accounts      AccountDirectory
	Profiles      ProfileCards
	Audit         audit.Recorder
	Admission     admission.Policy
	Clock         clock.Source

	partitionsCache hotcache.Namespace
	rankingsCache   hotcache.Namespace
	recallCache     hotcache.Namespace
}

// Register initializes bounded L1 caches (when HotCache is provided) and contributes
// all 22 HTTP routes owned by domains.discovery.
func (h Handlers) Register(routes transport.Routes) error {
	if h.HotCache != nil {
		if ns, err := h.HotCache.Namespace(hotcache.Spec{
			Name:       "discovery-partitions",
			MaxEntries: 16,
			DefaultTTL: 5 * time.Minute,
		}); err == nil {
			h.partitionsCache = ns
		}
		if ns, err := h.HotCache.Namespace(hotcache.Spec{
			Name:       "discovery-rankings",
			MaxEntries: 256,
			DefaultTTL: 2 * time.Minute,
		}); err == nil {
			h.rankingsCache = ns
		}
		if ns, err := h.HotCache.Namespace(hotcache.Spec{
			Name:       "discovery-recall",
			MaxEntries: 4096,
			DefaultTTL: 1 * time.Minute,
		}); err == nil {
			h.recallCache = ns
		}
	}

	for _, rt := range []transport.Route{
		// 1. Two-Level Channel Partitions
		{Method: http.MethodGet, Path: "/api/v1/partitions", Handle: http.HandlerFunc(h.listPartitions)},
		{Method: http.MethodGet, Path: "/api/v1/partitions/{slug}", Handle: h.Guard.Optional(h.getPartition)},
		{Method: http.MethodPost, Path: "/api/v1/admin/partitions", Permission: permPartitionsWrite, Handle: h.Guard.RequirePermission(permPartitionsWrite, h.adminCreatePartition)},
		{Method: http.MethodPatch, Path: "/api/v1/admin/partitions/{slug}", Permission: permPartitionsWrite, Handle: h.Guard.RequirePermission(permPartitionsWrite, h.adminUpdatePartition)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/partitions/{slug}", Permission: permPartitionsWrite, Handle: h.Guard.RequirePermission(permPartitionsWrite, h.adminDeletePartition)},

		// 2. Personalized For-You Feed, Signals & Admin Catalog Upsert
		{Method: http.MethodGet, Path: "/api/v1/discovery/for-you", Handle: h.Guard.Optional(h.forYouFeed)},
		{Method: http.MethodPost, Path: "/api/v1/discovery/signals", Handle: h.Guard.RequireSession(h.recordSignal)},
		{Method: http.MethodPost, Path: "/api/v1/admin/discovery/items/upsert", Permission: permDiscoveryCurate, Handle: h.Guard.RequirePermission(permDiscoveryCurate, h.adminUpsertItem)},

		// 3. Similar / Related Content Recall
		{Method: http.MethodGet, Path: "/api/v1/discovery/related/{kind}/{ref}", Handle: h.Guard.Optional(h.relatedItems)},

		// 4. Real-Time Negative Feedback
		{Method: http.MethodPost, Path: "/api/v1/discovery/feedback", Handle: h.Guard.RequireSession(h.submitNegativeFeedback)},
		{Method: http.MethodGet, Path: "/api/v1/me/discovery-feedback", Handle: h.Guard.RequireSession(h.listMyNegativeFeedback)},
		{Method: http.MethodDelete, Path: "/api/v1/me/discovery-feedback/{feedbackId}", Handle: h.Guard.RequireSession(h.deleteMyNegativeFeedback)},

		// 5. Multi-Window Leaderboards & Hourly Surging Chart
		{Method: http.MethodGet, Path: "/api/v1/rankings", Handle: h.Guard.Optional(h.getRankings)},
		{Method: http.MethodGet, Path: "/api/v1/rankings/surging", Handle: h.Guard.Optional(h.getSurging)},

		// 6. Low-Follower Newbie Cold-Start Pool & Editorial Weekly Picks
		{Method: http.MethodGet, Path: "/api/v1/discovery/newbies", Handle: h.Guard.Optional(h.listNewbies)},
		{Method: http.MethodGet, Path: "/api/v1/discovery/weekly-picks", Handle: h.Guard.Optional(h.listWeeklyPicks)},
		{Method: http.MethodGet, Path: "/api/v1/discovery/weekly-picks/{issueNumber}", Handle: h.Guard.Optional(h.getWeeklyPick)},
		{Method: http.MethodPost, Path: "/api/v1/admin/discovery/weekly-picks", Permission: permDiscoveryCurate, Handle: h.Guard.RequirePermission(permDiscoveryCurate, h.adminCreateWeeklyPick)},
		{Method: http.MethodPatch, Path: "/api/v1/admin/discovery/weekly-picks/{issueNumber}", Permission: permDiscoveryCurate, Handle: h.Guard.RequirePermission(permDiscoveryCurate, h.adminUpdateWeeklyPick)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/discovery/weekly-picks/{issueNumber}", Permission: permDiscoveryCurate, Handle: h.Guard.RequirePermission(permDiscoveryCurate, h.adminDeleteWeeklyPick)},

		// 7. GeoHash / City-Code Nearby Discovery
		{Method: http.MethodPost, Path: "/api/v1/discovery/nearby/check-in", Handle: h.Guard.RequireActiveSession(h.createNearbyCheckIn)},
		{Method: http.MethodGet, Path: "/api/v1/discovery/nearby", Handle: h.Guard.Optional(h.queryNearby)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "discovery"
		rt.OperationName = rt.ID
		if err := routes.AddRoute(rt); err != nil {
			return err
		}
	}
	return nil
}

func (h Handlers) nowMillis() int64 {
	return clock.Now(h.Clock).UTC().UnixMilli()
}

func (h Handlers) settings(ctx context.Context) config.Settings {
	return config.Load(ctx, h.RuntimeCfg)
}

func (h Handlers) writeErr(w http.ResponseWriter, r *http.Request, status int, code string, details ...transport.FieldError) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteError(h.Responder, w, r, locales.Catalog(), status, code, nil, details...)
}

func (h Handlers) writeRateLimited(w http.ResponseWriter, r *http.Request, retryAfter int) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "discovery.rate_limited", nil)
}

func (h Handlers) admitInteraction(w http.ResponseWriter, r *http.Request, accountID string) (func(), bool) {
	release, allowed, retryAfter := admission.BeginWithRetry(
		r.Context(),
		h.Admission,
		admission.Interaction,
		admission.VerifiedUUID(accountID),
	)
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return nil, false
	}
	return release, true
}

func (h Handlers) checkListCompliance(w http.ResponseWriter, r *http.Request, viewer *access.Principal) (bool, bool) {
	if h.Guard == nil {
		return viewer != nil && viewer.YouthMode, true
	}
	decision, ok := h.Guard.CheckCompliance(w, r, viewer, access.RatingAll, true)
	if !ok {
		return false, false
	}
	return decision.YouthOnly, true
}

func (h Handlers) buildContentFilter(ctx context.Context, viewer *access.Principal, youthOnly bool) (*ranking.ContentFilter, error) {
	if viewer == nil || viewer.AccountID == "" {
		return ranking.NewContentFilter(youthOnly, nil, nil, nil, nil), nil
	}
	var blockedAuthors []string
	var blockedKeywords []string
	var blockedTags []string
	var textFilter func(string) bool
	if h.ContentPolicy != nil {
		if rules, err := h.ContentPolicy.ForAccount(ctx, viewer.AccountID); err == nil {
			for _, a := range rules.Authors {
				if a != nil && *a != "" {
					blockedAuthors = append(blockedAuthors, *a)
				}
			}
			blockedKeywords = append(blockedKeywords, rules.Keywords...)
			if len(rules.Tags) > 0 {
				rawTagIDs := make([]int64, 0, len(rules.Tags))
				seenIDs := make(map[int64]struct{}, len(rules.Tags))
				for _, t := range rules.Tags {
					if !math.IsNaN(t) && !math.IsInf(t, 0) && t > 0 && t == math.Trunc(t) {
						tid := int64(t)
						if _, dup := seenIDs[tid]; !dup {
							seenIDs[tid] = struct{}{}
							rawTagIDs = append(rawTagIDs, tid)
						}
					}
				}
				if len(rawTagIDs) > 0 {
					expandedIDs := slices.Clone(rawTagIDs)
					if h.Tags != nil {
						if expanded, expErr := h.Tags.ExpandQueryIDs(ctx, rawTagIDs, true); expErr == nil && len(expanded) > 0 {
							for _, tid := range expanded {
								if tid <= 0 {
									continue
								}
								if _, dup := seenIDs[tid]; !dup {
									seenIDs[tid] = struct{}{}
									expandedIDs = append(expandedIDs, tid)
								}
							}
						}
						if cards, cardErr := h.Tags.BatchCardsLocalized(ctx, expandedIDs, transport.AcceptedLocales(ctx)); cardErr == nil {
							for _, card := range cards {
								if card.CanonicalTagID > 0 {
									if _, dup := seenIDs[card.CanonicalTagID]; !dup {
										seenIDs[card.CanonicalTagID] = struct{}{}
										expandedIDs = append(expandedIDs, card.CanonicalTagID)
									}
								}
								if name := strings.TrimSpace(card.DisplayName); name != "" {
									blockedTags = append(blockedTags, name)
								}
							}
						}
					}
					for _, tid := range expandedIDs {
						blockedTags = append(blockedTags, strconv.FormatInt(tid, 10))
					}
				}
			}
		}
		if tf, err := h.ContentPolicy.TextFilter(ctx, viewer.AccountID); err == nil {
			textFilter = tf
		}
	}
	signals, err := h.Store.ListAllNegativeSignals(ctx, viewer.AccountID)
	if err != nil {
		return nil, err
	}
	filter := ranking.NewContentFilter(youthOnly, blockedAuthors, blockedKeywords, textFilter, signals)
	filter.AddBlockedTags(blockedTags)
	return filter, nil
}

func (h Handlers) isViewerVIP(ctx context.Context, viewerAccountID string) bool {
	if h.Entitlements == nil || viewerAccountID == "" {
		return false
	}
	pol, err := h.Entitlements.GetPlaybackPolicy(ctx, viewerAccountID, "", "")
	if err != nil {
		return false
	}
	return pol.IsVIP
}

func (h Handlers) fetchProfileMap(ctx context.Context, accountIDs []string) map[string]ProfileCard {
	if h.Profiles == nil || len(accountIDs) == 0 {
		return nil
	}
	unique := make([]string, 0, len(accountIDs))
	for _, id := range accountIDs {
		if id != "" && !slices.Contains(unique, id) {
			unique = append(unique, id)
		}
	}
	if len(unique) == 0 {
		return nil
	}
	cards, err := h.Profiles.BatchByAccountIDs(ctx, unique)
	if err != nil {
		return nil
	}
	return cards
}

func (h Handlers) evictUserRecall(accountID string) {
	if h.recallCache != nil && accountID != "" {
		h.recallCache.Delete(accountID)
	}
}

func (h Handlers) purgePartitionsCache() {
	if h.partitionsCache != nil {
		h.partitionsCache.Purge()
	}
}

func (h Handlers) purgeRankingsCache() {
	if h.rankingsCache != nil {
		h.rankingsCache.Purge()
	}
}

func (h Handlers) isRelatedOptedOut(ctx context.Context, viewer *access.Principal) bool {
	if viewer == nil || viewer.AccountID == "" || h.Preferences == nil {
		return false
	}
	// Touch base profiles.preferences@1 contract for preference availability.
	_, _, _ = h.Preferences.PreferencesByAccountID(ctx, viewer.AccountID)
	if ext, ok := h.Preferences.(RelatedPreferencesReader); ok {
		optedOut, err := ext.NoRelatedVideos(ctx, viewer.AccountID)
		if err == nil && optedOut {
			return true
		}
	}
	return false
}

func (h Handlers) profileInterestTags(ctx context.Context, viewer *access.Principal) []string {
	if viewer == nil || viewer.AccountID == "" || h.Preferences == nil {
		return nil
	}
	if ext, ok := h.Preferences.(InterestPreferencesReader); ok {
		tags, err := ext.InterestTags(ctx, viewer.AccountID)
		if err == nil {
			return tags
		}
	}
	return nil
}

func (h Handlers) isAdminPrincipal(ctx context.Context, viewer *access.Principal) bool {
	if viewer == nil || viewer.AccountID == "" || h.Accounts == nil {
		return false
	}
	acc, ok, err := h.Accounts.ByAccountID(ctx, viewer.AccountID)
	if err != nil || !ok {
		return false
	}
	for _, role := range acc.Roles {
		switch strings.ToLower(strings.TrimSpace(role)) {
		case "admin", "administrator", "superadmin", "root":
			return true
		}
	}
	return false
}

func decodeRawObject(w http.ResponseWriter, r *http.Request) ([]byte, map[string]json.RawMessage, bool) {
	if r.Body == nil {
		return nil, nil, false
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes+1))
	if err != nil || len(raw) == 0 || len(raw) > maxBodyBytes {
		return nil, nil, false
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, nil, false
	}
	return raw, obj, true
}

func normalizeStringList(values []string, maxItems, maxRunes int) []string {
	if len(values) == 0 {
		return nil
	}
	out := make([]string, 0, min(len(values), maxItems))
	seen := make(map[string]bool, len(values))
	for _, v := range values {
		clean := strings.TrimSpace(v)
		if clean == "" {
			continue
		}
		if len([]rune(clean)) > maxRunes {
			clean = string([]rune(clean)[:maxRunes])
		}
		key := strings.ToLower(clean)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, clean)
		if len(out) >= maxItems {
			break
		}
	}
	return out
}

func isValidKind(kind string) bool {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case api.KindVideo, api.KindArticle, api.KindMoment, api.KindCirclePost, api.KindActivity:
		return true
	default:
		return false
	}
}

func isValidAgeRating(rating string) bool {
	switch strings.ToLower(strings.TrimSpace(rating)) {
	case "", access.RatingAll, access.RatingTeen, access.RatingMature, access.RatingAdult:
		return true
	default:
		return false
	}
}

func parseBoolQuery(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes":
		return true
	default:
		return false
	}
}

func errIsNotFound(err error, target error) bool {
	return errors.Is(err, target)
}
