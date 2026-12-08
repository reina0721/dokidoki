// Package ranking implements pure domain algorithms for domains.discovery:
// two-level partition tree assembly, item-based collaborative filtering, tag/partition
// affinity scoring, multi-way For-You ranking with author diversity scattering and cold-start
// injection, Jaccard + co-consumption related recall, real-time negative feedback filtering,
// time-decay hot scoring, hourly surging velocity, and GeoHash 9-cell + Haversine nearby sorting.
package ranking

import (
	"math"
	"slices"
	"strings"
	"time"

	"github.com/mmcloughlin/geohash"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/internal/config"
)

const (
	earthRadiusKM        = 6371.0088
	millisPerHour        = int64(time.Hour / time.Millisecond)
	lessFromAuthorFactor = 0.15
)

// PartitionNode represents a level-1 partition with its ordered level-2 children.
type PartitionNode struct {
	Partition api.Partition
	Children  []api.Partition
}

// BuildPartitionTree constructs a deterministic two-level tree from flat partition rows.
func BuildPartitionTree(rows []api.Partition) []PartitionNode {
	var roots []api.Partition
	childrenByParent := make(map[string][]api.Partition)
	for _, p := range rows {
		if p.Level <= 1 || strings.TrimSpace(p.ParentSlug) == "" {
			roots = append(roots, p)
		} else {
			childrenByParent[p.ParentSlug] = append(childrenByParent[p.ParentSlug], p)
		}
	}
	sortPartitions := func(list []api.Partition) {
		slices.SortFunc(list, func(a, b api.Partition) int {
			if a.SortOrder != b.SortOrder {
				if a.SortOrder < b.SortOrder {
					return -1
				}
				return 1
			}
			return strings.Compare(a.Slug, b.Slug)
		})
	}
	sortPartitions(roots)
	out := make([]PartitionNode, 0, len(roots))
	for _, root := range roots {
		kids := childrenByParent[root.Slug]
		sortPartitions(kids)
		if kids == nil {
			kids = []api.Partition{}
		}
		out = append(out, PartitionNode{
			Partition: root,
			Children:  kids,
		})
	}
	return out
}

// SignalWeight returns the collaborative-filtering affinity weight for a user interaction kind.
func SignalWeight(signal string) float64 {
	switch strings.ToLower(strings.TrimSpace(signal)) {
	case api.SignalImpression:
		return 0.1
	case api.SignalClick:
		return 1.0
	case api.SignalLike:
		return 3.0
	case api.SignalComplete:
		return 3.5
	case api.SignalFavorite:
		return 4.0
	case api.SignalCoin:
		return 5.0
	default:
		return 0
	}
}

// TruncateHourUTC truncates a UnixMilli timestamp down to its UTC hour bucket.
func TruncateHourUTC(nowMillis int64) int64 {
	if nowMillis <= 0 {
		return 0
	}
	return (nowMillis / millisPerHour) * millisPerHour
}

// HotScore computes the time-decay hot score:
// (views*wView + likes*wLike + coins*wCoin + favorites*wFav + comments*wComment + reposts*wRepost) / (ageHours + 2)^gravity
// scaled by any optional author demotion penalty.
func HotScore(item api.DiscoveryItem, cfg config.Settings, nowMillis int64) float64 {
	weighted := float64(max(item.Views, 0))*cfg.ViewWeight +
		float64(max(item.Likes, 0))*cfg.LikeWeight +
		float64(max(item.Coins, 0))*cfg.CoinWeight +
		float64(max(item.Favorites, 0))*cfg.FavoriteWeight +
		float64(max(item.Comments, 0))*cfg.CommentWeight +
		float64(max(item.Reposts, 0))*cfg.RepostWeight
	if weighted <= 0 {
		return 0
	}
	ageHours := 0.0
	if nowMillis > item.PublishedAt && item.PublishedAt > 0 {
		ageHours = float64(nowMillis-item.PublishedAt) / float64(millisPerHour)
	}
	gravity := cfg.HotGravity
	if gravity < config.MinHotGravity {
		gravity = config.Defaults().HotGravity
	}
	score := weighted / math.Pow(ageHours+2.0, gravity)
	return applyDemotion(score, item.DemotionFactor)
}

// VelocityScore computes the weighted 1-hour engagement growth velocity for the surging chart.
func VelocityScore(dViews, dLikes, dCoins, dFavs, dComments, dReposts int64, cfg config.Settings) float64 {
	return float64(max(dViews, 0))*cfg.ViewWeight +
		float64(max(dLikes, 0))*cfg.LikeWeight +
		float64(max(dCoins, 0))*cfg.CoinWeight +
		float64(max(dFavs, 0))*cfg.FavoriteWeight +
		float64(max(dComments, 0))*cfg.CommentWeight +
		float64(max(dReposts, 0))*cfg.RepostWeight
}

func applyDemotion(score, demotion float64) float64 {
	if demotion <= 0 {
		return score
	}
	if demotion > 0.95 {
		demotion = 0.95
	}
	return score * (1.0 - demotion)
}

// ContentFilter encapsulates viewer-specific block rules, negative feedback, and youth compliance.
type ContentFilter struct {
	YouthOnly           bool
	BlockedAuthors      map[string]bool
	BlockedKeywords     []string
	TextBlocked         func(string) bool
	ExcludedItems       map[string]bool
	LessFromAuthors     map[string]bool
	LessFromAuthorUIDs  map[int64]bool
	BlockedTags         map[string]bool
	BlockedTopics       map[string]bool
}

// NewContentFilter compiles negative feedback signals and external content policy rules
// into an immutable per-request filter.
func NewContentFilter(
	youthOnly bool,
	blockedAuthors []string,
	blockedKeywords []string,
	textBlocked func(string) bool,
	signals []api.NegativeSignal,
) *ContentFilter {
	f := &ContentFilter{
		YouthOnly:          youthOnly,
		BlockedAuthors:     make(map[string]bool, len(blockedAuthors)),
		BlockedKeywords:    make([]string, 0, len(blockedKeywords)),
		TextBlocked:        textBlocked,
		ExcludedItems:      make(map[string]bool),
		LessFromAuthors:    make(map[string]bool),
		LessFromAuthorUIDs: make(map[int64]bool),
		BlockedTags:        make(map[string]bool),
		BlockedTopics:      make(map[string]bool),
	}
	for _, a := range blockedAuthors {
		if trimmed := strings.TrimSpace(a); trimmed != "" {
			f.BlockedAuthors[trimmed] = true
		}
	}
	for _, kw := range blockedKeywords {
		if trimmed := strings.ToLower(strings.TrimSpace(kw)); trimmed != "" {
			f.BlockedKeywords = append(f.BlockedKeywords, trimmed)
		}
	}
	for _, sig := range signals {
		switch sig.Action {
		case api.FeedbackNotInterested:
			if sig.TargetKind != "" && sig.TargetID != "" {
				f.ExcludedItems[api.MakeItemKey(sig.TargetKind, sig.TargetID)] = true
			}
		case api.FeedbackLessFromAuthor:
			if trimmed := strings.TrimSpace(sig.AuthorAccountID); trimmed != "" {
				f.LessFromAuthors[trimmed] = true
			}
			if sig.AuthorUID > 0 {
				f.LessFromAuthorUIDs[sig.AuthorUID] = true
			}
		case api.FeedbackBlockTag:
			if norm := normalizeToken(sig.Tag); norm != "" {
				f.BlockedTags[norm] = true
			}
		case api.FeedbackBlockTopic:
			if norm := normalizeToken(sig.Topic); norm != "" {
				f.BlockedTopics[norm] = true
			}
		}
	}
	return f
}

// AddBlockedTags merges additional normalized tag IDs or localized tag terms into BlockedTags.
func (f *ContentFilter) AddBlockedTags(tags []string) {
	if f == nil || len(tags) == 0 {
		return
	}
	if f.BlockedTags == nil {
		f.BlockedTags = make(map[string]bool, len(tags))
	}
	for _, t := range tags {
		if norm := normalizeToken(t); norm != "" {
			f.BlockedTags[norm] = true
		}
	}
}

func sortedTrueKeys(m map[string]bool) []string {
	if len(m) == 0 {
		return nil
	}
	out := make([]string, 0, len(m))
	for k, ok := range m {
		if ok && k != "" {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out
}

// BlockedAuthorList returns deterministic sorted blocked author account IDs.
func (f *ContentFilter) BlockedAuthorList() []string {
	if f == nil {
		return nil
	}
	return sortedTrueKeys(f.BlockedAuthors)
}

// BlockedTagList returns deterministic sorted blocked tag IDs and localized terms.
func (f *ContentFilter) BlockedTagList() []string {
	if f == nil {
		return nil
	}
	return sortedTrueKeys(f.BlockedTags)
}

// BlockedTopicList returns deterministic sorted blocked topic terms.
func (f *ContentFilter) BlockedTopicList() []string {
	if f == nil {
		return nil
	}
	return sortedTrueKeys(f.BlockedTopics)
}

// ExcludedItemList returns deterministic sorted explicitly excluded item keys ("<kind>:<targetId>").
func (f *ContentFilter) ExcludedItemList() []string {
	if f == nil {
		return nil
	}
	return sortedTrueKeys(f.ExcludedItems)
}

func (f *ContentFilter) matchesBlockedTag(raw string) bool {
	norm := normalizeToken(raw)
	if norm == "" {
		return false
	}
	if f.BlockedTags[norm] || f.BlockedTopics[norm] {
		return true
	}
	if strings.HasPrefix(norm, "tag:") {
		bare := strings.TrimSpace(strings.TrimPrefix(norm, "tag:"))
		if bare != "" && (f.BlockedTags[bare] || f.BlockedTopics[bare]) {
			return true
		}
	}
	return false
}

// AllowItem reports whether an item passes compliance, blocking, and hard negative-feedback filters.
func (f *ContentFilter) AllowItem(item api.DiscoveryItem) bool {
	if item.Status != "" && item.Status != api.ItemStatusActive {
		return false
	}
	if f == nil {
		return true
	}
	if f.YouthOnly && (!item.YouthApproved || (item.AgeRating != "" && item.AgeRating != "all")) {
		return false
	}
	key := item.ItemKey
	if key == "" {
		key = api.MakeItemKey(item.Kind, item.TargetID)
	}
	if f.ExcludedItems[key] {
		return false
	}
	if item.AuthorAccountID != "" && f.BlockedAuthors[item.AuthorAccountID] {
		return false
	}
	for _, tag := range item.Tags {
		if f.matchesBlockedTag(tag) {
			return false
		}
	}
	for _, topic := range item.Topics {
		if f.matchesBlockedTag(topic) {
			return false
		}
	}
	if f.matchesBlockedText(item.Title, item.Summary) {
		return false
	}
	return true
}

// AllowGeoItem reports whether a geo-tagged item passes compliance, blocking, and negative-feedback filters.
func (f *ContentFilter) AllowGeoItem(item api.GeoItem) bool {
	if f == nil {
		return true
	}
	if f.YouthOnly && (!item.YouthApproved || (item.AgeRating != "" && item.AgeRating != "all")) {
		return false
	}
	if item.Kind != "" && item.TargetID != "" && f.ExcludedItems[api.MakeItemKey(item.Kind, item.TargetID)] {
		return false
	}
	if item.AuthorAccountID != "" && f.BlockedAuthors[item.AuthorAccountID] {
		return false
	}
	for _, tag := range item.Tags {
		if f.matchesBlockedTag(tag) {
			return false
		}
	}
	for _, topic := range item.Topics {
		if f.matchesBlockedTag(topic) {
			return false
		}
	}
	if f.matchesBlockedText(item.Title, item.Summary) {
		return false
	}
	return true
}

// AuthorMultiplier returns the downrank multiplier (1.0 normal, 0.15 when viewer chose less_from_author).
func (f *ContentFilter) AuthorMultiplier(authorAccountID string, authorUID int64) float64 {
	if f == nil {
		return 1.0
	}
	if (authorAccountID != "" && f.LessFromAuthors[authorAccountID]) ||
		(authorUID > 0 && f.LessFromAuthorUIDs[authorUID]) {
		return lessFromAuthorFactor
	}
	return 1.0
}

func (f *ContentFilter) matchesBlockedText(title, summary string) bool {
	combined := strings.TrimSpace(title + " " + summary)
	if combined == "" {
		return false
	}
	if f.TextBlocked != nil && f.TextBlocked(combined) {
		return true
	}
	if len(f.BlockedKeywords) > 0 {
		lower := strings.ToLower(combined)
		for _, kw := range f.BlockedKeywords {
			if strings.Contains(lower, kw) {
				return true
			}
		}
	}
	return false
}

// ScoredItem pairs a ranked discovery item with its score breakdown and recall provenance.
type ScoredItem struct {
	Item          api.DiscoveryItem
	Score         float64
	CFScore       float64
	TagScore      float64
	HotScore      float64
	RecallSources []string
	ColdStart     bool
}

// ForYouInput collects all four recall streams and user signals for For-You ranking.
type ForYouInput struct {
	ViewerAccountID     string
	UserInteractions    []api.Interaction
	CoInteractions      []api.Interaction
	ProfileInterestTags []string
	HotCandidates       []api.DiscoveryItem
	AllCandidates       []api.DiscoveryItem
	NewbieCandidates    []api.DiscoveryItem
	ExposedKeys         map[string]bool
	Filter              *ContentFilter
	Config              config.Settings
	NowMillis           int64
	Limit               int
	Offset              int
}

// ForYouResult returns the ranked, scattered page plus whether more candidates exist.
type ForYouResult struct {
	Items   []ScoredItem
	HasMore bool
	Total   int
}

// RankForYou executes multi-way recall (CF, tag/partition affinity, hot backfill, newbie cold-start),
// feature ranking, exposure deduplication, negative feedback & blocking filters, and author scattering.
func RankForYou(in ForYouInput) ForYouResult {
	limit := in.Limit
	if limit <= 0 {
		limit = 20
	}
	offset := max(in.Offset, 0)

	// Deduplicate candidate pool across hot, general, and newbie sources while tracking provenance.
	pool := make(map[string]api.DiscoveryItem, len(in.HotCandidates)+len(in.AllCandidates)+len(in.NewbieCandidates))
	hotSet := make(map[string]bool, len(in.HotCandidates))
	newbieSet := make(map[string]bool, len(in.NewbieCandidates))

	addItem := func(it api.DiscoveryItem) string {
		key := canonicalItemKey(it)
		if key == "" {
			return ""
		}
		it.ItemKey = key
		if _, exists := pool[key]; !exists {
			pool[key] = it
		}
		return key
	}

	for _, it := range in.AllCandidates {
		addItem(it)
	}
	for _, it := range in.HotCandidates {
		if k := addItem(it); k != "" {
			hotSet[k] = true
		}
	}
	for _, it := range in.NewbieCandidates {
		if k := addItem(it); k != "" {
			if it.AuthorFollowers <= in.Config.ColdStartMaxFollowers {
				newbieSet[k] = true
			}
		}
	}
	// Also identify newbie-eligible items already in the general pool.
	for k, it := range pool {
		if it.AuthorFollowers <= in.Config.ColdStartMaxFollowers {
			newbieSet[k] = true
		}
	}

	// Build user interaction seed map, tag affinity, and partition affinity.
	seedWeights := make(map[string]float64, len(in.UserInteractions))
	tagAffinity := make(map[string]float64)
	partAffinity := make(map[string]float64)
	subPartAffinity := make(map[string]float64)

	for _, inter := range in.UserInteractions {
		w := inter.Weight
		if w <= 0 {
			w = SignalWeight(inter.Signal)
		}
		if w <= 0 {
			continue
		}
		key := inter.ItemKey
		if key == "" && inter.Kind != "" && inter.TargetID != "" {
			key = api.MakeItemKey(inter.Kind, inter.TargetID)
		}
		if key != "" {
			seedWeights[key] += w
		}
		if p := normalizeToken(inter.Partition); p != "" {
			partAffinity[p] += w
		}
		if sp := normalizeToken(inter.SubPartition); sp != "" {
			subPartAffinity[sp] += w * 1.25
		}
		for _, tag := range inter.Tags {
			if norm := normalizeToken(tag); norm != "" {
				tagAffinity[norm] += w
			}
		}
		if it, ok := pool[key]; ok {
			if p := normalizeToken(it.Partition); p != "" && inter.Partition == "" {
				partAffinity[p] += w
			}
			if sp := normalizeToken(it.SubPartition); sp != "" && inter.SubPartition == "" {
				subPartAffinity[sp] += w * 1.25
			}
			if len(inter.Tags) == 0 {
				for _, tag := range it.Tags {
					if norm := normalizeToken(tag); norm != "" {
						tagAffinity[norm] += w
					}
				}
			}
		}
	}
	for _, t := range in.ProfileInterestTags {
		if norm := normalizeToken(t); norm != "" {
			tagAffinity[norm] += 2.0
		}
	}

	// Way 1: Item-based collaborative filtering from peer co-interactions.
	cfRaw := computeCFRecall(in.ViewerAccountID, seedWeights, in.CoInteractions)

	// Score every eligible non-exposed candidate.
	var mainScored []ScoredItem
	var coldPool []ScoredItem
	for key, item := range pool {
		if in.ExposedKeys != nil && in.ExposedKeys[key] {
			continue
		}
		if !in.Filter.AllowItem(item) {
			continue
		}
		// Skip viewer's own authored works from personalized feed unless anonymous.
		if in.ViewerAccountID != "" && item.AuthorAccountID == in.ViewerAccountID {
			continue
		}

		cfVal := normalizePositive(cfRaw[key], 1.5)
		tagVal := computeTagPartitionAffinity(item, tagAffinity, partAffinity, subPartAffinity)
		hotRaw := HotScore(item, in.Config, in.NowMillis)
		hotVal := math.Log1p(maxFloat(hotRaw, 0)) / (math.Log1p(maxFloat(hotRaw, 0)) + 5.0)

		engRate := engagementRate(item)
		recency := recencyBoost(item.PublishedAt, in.NowMillis)

		combined := in.Config.CFWeight*cfVal +
			in.Config.TagWeight*tagVal +
			in.Config.HotWeight*hotVal +
			0.15*engRate +
			0.10*recency
		combined = applyDemotion(combined, item.DemotionFactor)
		combined *= in.Filter.AuthorMultiplier(item.AuthorAccountID, item.AuthorUID)

		var sources []string
		if cfVal > 0 {
			sources = append(sources, "cf")
		}
		if tagVal > 0 {
			sources = append(sources, "tag_affinity")
		}
		if hotSet[key] || hotVal > 0 {
			sources = append(sources, "hot")
		}
		isCold := newbieSet[key]
		if isCold {
			sources = append(sources, "cold_start")
		}
		if len(sources) == 0 {
			sources = []string{"hot"}
		}

		scored := ScoredItem{
			Item:          item,
			Score:         combined,
			CFScore:       cfVal,
			TagScore:      tagVal,
			HotScore:      hotVal,
			RecallSources: sources,
			ColdStart:     isCold,
		}
		mainScored = append(mainScored, scored)
		if isCold {
			coldPool = append(coldPool, scored)
		}
	}

	sortScoredDesc(mainScored)
	sortScoredDesc(coldPool)

	// Inject newbie cold-start items according to coldStartSharePercent if underrepresented.
	merged := injectColdStart(mainScored, coldPool, offset+limit, in.Config.ColdStartSharePercent)

	// Enforce author diversity scattering across the combined feed.
	scattered := ScatterByAuthor(merged, in.Config.AuthorScatterWindow)

	total := len(scattered)
	if offset >= total {
		return ForYouResult{Items: []ScoredItem{}, HasMore: false, Total: total}
	}
	end := min(offset+limit, total)
	return ForYouResult{
		Items:   scattered[offset:end],
		HasMore: end < total,
		Total:   total,
	}
}

func computeCFRecall(viewerAccountID string, seedWeights map[string]float64, coInteractions []api.Interaction) map[string]float64 {
	if len(seedWeights) == 0 || len(coInteractions) == 0 {
		return nil
	}
	peerItems := make(map[string]map[string]float64)
	for _, inter := range coInteractions {
		if inter.AccountID == "" || inter.AccountID == viewerAccountID {
			continue
		}
		key := inter.ItemKey
		if key == "" && inter.Kind != "" && inter.TargetID != "" {
			key = api.MakeItemKey(inter.Kind, inter.TargetID)
		}
		if key == "" {
			continue
		}
		w := inter.Weight
		if w <= 0 {
			w = SignalWeight(inter.Signal)
		}
		if w <= 0 {
			continue
		}
		bucket, ok := peerItems[inter.AccountID]
		if !ok {
			bucket = make(map[string]float64)
			peerItems[inter.AccountID] = bucket
		}
		bucket[key] += w
	}

	seedNorm := 0.0
	for _, w := range seedWeights {
		seedNorm += w * w
	}
	seedNorm = math.Sqrt(seedNorm)
	if seedNorm == 0 {
		return nil
	}

	scores := make(map[string]float64)
	for _, items := range peerItems {
		dot := 0.0
		peerNorm := 0.0
		for k, pw := range items {
			peerNorm += pw * pw
			if sw, ok := seedWeights[k]; ok {
				dot += sw * pw
			}
		}
		if dot <= 0 || peerNorm <= 0 {
			continue
		}
		sim := dot / (seedNorm * math.Sqrt(peerNorm))
		for k, pw := range items {
			if _, alreadySeed := seedWeights[k]; alreadySeed {
				continue
			}
			scores[k] += sim * pw
		}
	}
	return scores
}

func computeTagPartitionAffinity(item api.DiscoveryItem, tagAff, partAff, subPartAff map[string]float64) float64 {
	raw := 0.0
	if p := normalizeToken(item.Partition); p != "" {
		raw += partAff[p] * 0.6
	}
	if sp := normalizeToken(item.SubPartition); sp != "" {
		raw += subPartAff[sp] * 0.8
	}
	seen := make(map[string]bool, len(item.Tags))
	for _, tag := range item.Tags {
		norm := normalizeToken(tag)
		if norm == "" || seen[norm] {
			continue
		}
		seen[norm] = true
		raw += tagAff[norm]
	}
	return normalizePositive(raw, 4.0)
}

func engagementRate(item api.DiscoveryItem) float64 {
	views := float64(max(item.Views, 1))
	eng := float64(max(item.Likes, 0)) +
		2.0*float64(max(item.Coins, 0)) +
		1.5*float64(max(item.Favorites, 0)) +
		float64(max(item.Comments, 0)) +
		2.0*float64(max(item.Reposts, 0))
	rate := eng / views
	return normalizePositive(rate, 0.25)
}

func recencyBoost(publishedAt, nowMillis int64) float64 {
	if publishedAt <= 0 || nowMillis <= publishedAt {
		return 1.0
	}
	ageHours := float64(nowMillis-publishedAt) / float64(millisPerHour)
	return 1.0 / math.Pow(ageHours/24.0+1.0, 0.5)
}

func normalizePositive(val, halfPoint float64) float64 {
	if val <= 0 || halfPoint <= 0 {
		return 0
	}
	return val / (val + halfPoint)
}

func maxFloat(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func sortScoredDesc(items []ScoredItem) {
	slices.SortFunc(items, func(a, b ScoredItem) int {
		if a.Score != b.Score {
			if a.Score > b.Score {
				return -1
			}
			return 1
		}
		if a.Item.PublishedAt != b.Item.PublishedAt {
			if a.Item.PublishedAt > b.Item.PublishedAt {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Item.ItemKey, b.Item.ItemKey)
	})
}

func injectColdStart(mainList, coldPool []ScoredItem, targetSize, sharePercent int) []ScoredItem {
	if sharePercent <= 0 || len(coldPool) == 0 || len(mainList) == 0 {
		return mainList
	}
	window := min(targetSize, len(mainList))
	if window <= 0 {
		return mainList
	}
	wantCold := int(math.Round(float64(window) * float64(sharePercent) / 100.0))
	if wantCold == 0 && window >= 4 {
		wantCold = 1
	}
	if wantCold == 0 {
		return mainList
	}

	haveCold := 0
	inWindow := make(map[string]bool, window)
	for i := 0; i < window; i++ {
		inWindow[mainList[i].Item.ItemKey] = true
		if mainList[i].ColdStart {
			haveCold++
		}
	}
	if haveCold >= wantCold {
		return mainList
	}

	need := wantCold - haveCold
	var promote []ScoredItem
	promoteSet := make(map[string]bool, need)
	for _, cand := range coldPool {
		if inWindow[cand.Item.ItemKey] {
			continue
		}
		promote = append(promote, cand)
		promoteSet[cand.Item.ItemKey] = true
		if len(promote) >= need {
			break
		}
	}
	if len(promote) == 0 {
		return mainList
	}

	// Remove promoted items from their later positions and weave them evenly into the head window.
	var rest []ScoredItem
	for _, item := range mainList {
		if promoteSet[item.Item.ItemKey] {
			continue
		}
		rest = append(rest, item)
	}
	step := max(window/(len(promote)+1), 1)
	out := make([]ScoredItem, 0, len(mainList))
	pi := 0
	ri := 0
	for ri < len(rest) || pi < len(promote) {
		if pi < len(promote) && (ri >= window || (len(out)+1)%(step+1) == 0) {
			out = append(out, promote[pi])
			pi++
			continue
		}
		if ri < len(rest) {
			out = append(out, rest[ri])
			ri++
		} else if pi < len(promote) {
			out = append(out, promote[pi])
			pi++
		}
	}
	return out
}

// ScatterByAuthor reorders ranked items so works by the same author are separated by at least
// window positions whenever an alternative author exists in the remaining pool.
func ScatterByAuthor(items []ScoredItem, window int) []ScoredItem {
	if window <= 1 || len(items) <= 1 {
		return items
	}
	remaining := slices.Clone(items)
	out := make([]ScoredItem, 0, len(items))
	lastPos := make(map[string]int)

	for len(remaining) > 0 {
		pos := len(out)
		pickedIdx := -1
		for i, cand := range remaining {
			ak := authorKey(cand.Item)
			if ak == "" {
				pickedIdx = i
				break
			}
			prev, seen := lastPos[ak]
			if !seen || pos-prev >= window {
				pickedIdx = i
				break
			}
		}
		if pickedIdx < 0 {
			// Every remaining candidate violates the scatter window; pick the one farthest from its last slot.
			bestGap := -1
			for i, cand := range remaining {
				ak := authorKey(cand.Item)
				gap := pos - lastPos[ak]
				if gap > bestGap {
					bestGap = gap
					pickedIdx = i
				}
			}
		}
		chosen := remaining[pickedIdx]
		out = append(out, chosen)
		if ak := authorKey(chosen.Item); ak != "" {
			lastPos[ak] = pos
		}
		remaining = append(remaining[:pickedIdx], remaining[pickedIdx+1:]...)
	}
	return out
}

func authorKey(it api.DiscoveryItem) string {
	if it.AuthorAccountID != "" {
		return "a:" + it.AuthorAccountID
	}
	if it.AuthorUID > 0 {
		return "u:" + itoa64(it.AuthorUID)
	}
	return ""
}

func itoa64(v int64) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [24]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// RelatedInput supplies seed, candidates, co-consumption interactions, and filter for similar recall.
type RelatedInput struct {
	Seed           api.DiscoveryItem
	Candidates     []api.DiscoveryItem
	CoInteractions []api.Interaction
	Filter         *ContentFilter
	Config         config.Settings
	NowMillis      int64
	Limit          int
}

// RelatedItem pairs a similar candidate with its similarity breakdown.
type RelatedItem struct {
	Item               api.DiscoveryItem
	Score              float64
	JaccardSimilarity  float64
	SamePartition      bool
	CoConsumptionCount int
}

// RankRelated scores candidates via Jaccard tag similarity + same partition/subPartition boost
// + co-consumption overlap, applying negative feedback and block filters.
func RankRelated(in RelatedInput) []RelatedItem {
	limit := in.Limit
	if limit <= 0 {
		limit = 12
	}
	seedKey := canonicalItemKey(in.Seed)
	seedTags := normalizedTagSet(in.Seed.Tags)

	// Count distinct co-consuming peers per candidate item.
	peerSawSeed := make(map[string]bool)
	peerItems := make(map[string]map[string]bool)
	for _, inter := range in.CoInteractions {
		if inter.AccountID == "" {
			continue
		}
		k := inter.ItemKey
		if k == "" && inter.Kind != "" && inter.TargetID != "" {
			k = api.MakeItemKey(inter.Kind, inter.TargetID)
		}
		if k == "" {
			continue
		}
		if k == seedKey {
			peerSawSeed[inter.AccountID] = true
		}
		bucket, ok := peerItems[inter.AccountID]
		if !ok {
			bucket = make(map[string]bool)
			peerItems[inter.AccountID] = bucket
		}
		bucket[k] = true
	}
	coCounts := make(map[string]int)
	for acc, items := range peerItems {
		if !peerSawSeed[acc] {
			continue
		}
		for k := range items {
			if k != seedKey {
				coCounts[k]++
			}
		}
	}

	out := make([]RelatedItem, 0, len(in.Candidates))
	seen := make(map[string]bool, len(in.Candidates))
	for _, cand := range in.Candidates {
		key := canonicalItemKey(cand)
		if key == "" || key == seedKey || seen[key] {
			continue
		}
		seen[key] = true
		cand.ItemKey = key
		if !in.Filter.AllowItem(cand) {
			continue
		}

		jaccard := JaccardTags(seedTags, normalizedTagSet(cand.Tags))
		samePart := in.Seed.Partition != "" && strings.EqualFold(in.Seed.Partition, cand.Partition)
		sameSubPart := samePart && in.Seed.SubPartition != "" && strings.EqualFold(in.Seed.SubPartition, cand.SubPartition)
		coCnt := coCounts[key]
		coScore := float64(coCnt) / float64(coCnt+5)

		score := 0.50 * jaccard
		if samePart {
			score += 0.25
		}
		if sameSubPart {
			score += 0.15
		}
		score += 0.35 * coScore
		hot := HotScore(cand, in.Config, in.NowMillis)
		score += 0.05 * (math.Log1p(maxFloat(hot, 0)) / (math.Log1p(maxFloat(hot, 0)) + 5.0))
		score = applyDemotion(score, cand.DemotionFactor)
		score *= in.Filter.AuthorMultiplier(cand.AuthorAccountID, cand.AuthorUID)

		if score <= 0 && !samePart && jaccard == 0 && coCnt == 0 {
			continue
		}
		out = append(out, RelatedItem{
			Item:               cand,
			Score:              score,
			JaccardSimilarity:  jaccard,
			SamePartition:      samePart,
			CoConsumptionCount: coCnt,
		})
	}

	slices.SortFunc(out, func(a, b RelatedItem) int {
		if a.Score != b.Score {
			if a.Score > b.Score {
				return -1
			}
			return 1
		}
		if a.Item.PublishedAt != b.Item.PublishedAt {
			if a.Item.PublishedAt > b.Item.PublishedAt {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Item.ItemKey, b.Item.ItemKey)
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

// JaccardTags computes |A ∩ B| / |A ∪ B| over normalized tag sets.
func JaccardTags(a, b map[string]bool) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	inter := 0
	for k := range a {
		if b[k] {
			inter++
		}
	}
	union := len(a) + len(b) - inter
	if union <= 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

func normalizedTagSet(tags []string) map[string]bool {
	out := make(map[string]bool, len(tags))
	for _, t := range tags {
		if norm := normalizeToken(t); norm != "" {
			out[norm] = true
		}
	}
	return out
}

func normalizeToken(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

func canonicalItemKey(it api.DiscoveryItem) string {
	if it.ItemKey != "" {
		return it.ItemKey
	}
	if it.Kind != "" && it.TargetID != "" {
		return api.MakeItemKey(it.Kind, it.TargetID)
	}
	return ""
}

// EncodeGeoHashes encodes (lat, lng) into GeoHash precisions 4, 5, 6, and 9.
func EncodeGeoHashes(lat, lng float64) (h4, h5, h6, h9 string) {
	return geohash.EncodeWithPrecision(lat, lng, 4),
		geohash.EncodeWithPrecision(lat, lng, 5),
		geohash.EncodeWithPrecision(lat, lng, 6),
		geohash.EncodeWithPrecision(lat, lng, 9)
}

// GeoHashQueryCells returns the center GeoHash cell and all 8 surrounding neighbor cells
// to eliminate cell-boundary misses in proximity queries.
func GeoHashQueryCells(lat, lng float64, precision uint) (string, []string) {
	if precision < config.MinGeoPrecision {
		precision = config.MinGeoPrecision
	}
	if precision > config.MaxGeoPrecision {
		precision = config.MaxGeoPrecision
	}
	center := geohash.EncodeWithPrecision(lat, lng, precision)
	neighbors := geohash.Neighbors(center)
	cells := make([]string, 0, 9)
	seen := make(map[string]bool, 9)
	seen[center] = true
	cells = append(cells, center)
	for _, n := range neighbors {
		if n != "" && !seen[n] {
			seen[n] = true
			cells = append(cells, n)
		}
	}
	return center, cells
}

// HaversineKM computes the great-circle distance in kilometers between two WGS-84 coordinates.
func HaversineKM(lat1, lng1, lat2, lng2 float64) float64 {
	toRad := func(deg float64) float64 { return deg * math.Pi / 180.0 }
	dLat := toRad(lat2 - lat1)
	dLng := toRad(lng2 - lng1)
	rLat1 := toRad(lat1)
	rLat2 := toRad(lat2)

	sinLat := math.Sin(dLat / 2.0)
	sinLng := math.Sin(dLng / 2.0)
	a := sinLat*sinLat + math.Cos(rLat1)*math.Cos(rLat2)*sinLng*sinLng
	if a > 1.0 {
		a = 1.0
	}
	c := 2.0 * math.Atan2(math.Sqrt(a), math.Sqrt(1.0-a))
	return earthRadiusKM * c
}

// NearbyRanked pairs a geo-tagged item with its computed distance and combined proximity+recency score.
type NearbyRanked struct {
	Item        api.GeoItem
	DistanceKM  float64
	HasDistance bool
	Score       float64
}

// RankNearby filters geo items by compliance/blocking/negative-feedback, computes Haversine
// distance in km when coordinates are supplied, and sorts by proximity + recency.
func RankNearby(items []api.GeoItem, hasCoords bool, lat, lng float64, filter *ContentFilter, nowMillis int64) []NearbyRanked {
	out := make([]NearbyRanked, 0, len(items))
	for _, item := range items {
		if !filter.AllowGeoItem(item) {
			continue
		}
		var dist float64
		var score float64
		ageDays := 0.0
		if nowMillis > item.CreatedAt && item.CreatedAt > 0 {
			ageDays = float64(nowMillis-item.CreatedAt) / float64(24*millisPerHour)
		}
		recency := 1.0 / (1.0 + ageDays)
		if hasCoords {
			dist = HaversineKM(lat, lng, item.Lat, item.Lng)
			// Proximity dominates; recency breaks ties and gently favors fresher nearby posts.
			score = 1.0/(1.0+dist) + 0.10*recency
		} else {
			score = recency
		}
		score *= filter.AuthorMultiplier(item.AuthorAccountID, item.AuthorUID)
		out = append(out, NearbyRanked{
			Item:        item,
			DistanceKM:  dist,
			HasDistance: hasCoords,
			Score:       score,
		})
	}
	slices.SortFunc(out, func(a, b NearbyRanked) int {
		if a.Score != b.Score {
			if a.Score > b.Score {
				return -1
			}
			return 1
		}
		if a.HasDistance && b.HasDistance && a.DistanceKM != b.DistanceKM {
			if a.DistanceKM < b.DistanceKM {
				return -1
			}
			return 1
		}
		if a.Item.CreatedAt != b.Item.CreatedAt {
			if a.Item.CreatedAt > b.Item.CreatedAt {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Item.GeoItemID, b.Item.GeoItemID)
	})
	return out
}
