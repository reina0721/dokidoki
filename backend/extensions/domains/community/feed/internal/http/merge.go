package httpapi

import (
	"context"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/api"
)

type parsedUnifiedCursor struct {
	T                 int64
	ID                string
	Prefix            string
	RawID             string
	VideoID           int64
	HasNumericVideoID bool
}

type mergedEntry struct {
	kind   string
	rawID  string
	altKey string
	t      int64
	id     string
	video  *AuthorFeedItem
	moment *MomentFeedItem
	item   *content.FeedItem
}

func videoMergeID(videoID int64) string {
	return api.VideoMergeID(videoID)
}

func momentMergeID(momentID string) string {
	return "m:" + momentID
}

func parseUnifiedCursor(token string) (parsedUnifiedCursor, bool) {
	var cur unifiedCursor
	if err := transport.DecodeCursor(token, &cur); err != nil || cur.T < 0 {
		return parsedUnifiedCursor{}, false
	}
	cur.ID = strings.TrimSpace(cur.ID)
	if cur.ID == "" {
		return parsedUnifiedCursor{}, false
	}
	prefix, suffix, ok := strings.Cut(cur.ID, ":")
	suffix = strings.TrimSpace(suffix)
	if !ok || suffix == "" {
		return parsedUnifiedCursor{}, false
	}
	out := parsedUnifiedCursor{
		T:      cur.T,
		ID:     cur.ID,
		Prefix: prefix + ":",
		RawID:  suffix,
	}
	switch prefix {
	case "v":
		if isDigits(suffix) {
			vid, err := strconv.ParseInt(suffix, 10, 64)
			if err != nil || vid < 0 {
				return parsedUnifiedCursor{}, false
			}
			out.VideoID = vid
			out.HasNumericVideoID = true
		} else if strings.HasPrefix(suffix, "-") {
			return parsedUnifiedCursor{}, false
		}
	case "m", api.KindArticle, api.KindPost, api.KindRepost, api.KindLive, api.KindAnswer,
		api.KindIllustration, api.KindManga, api.KindPhoto, api.KindQuestion, api.KindEntry:
	default:
		return parsedUnifiedCursor{}, false
	}
	return out, true
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func compareMerged(a, b mergedEntry) int {
	if a.t != b.t {
		if a.t > b.t {
			return -1
		}
		return 1
	}
	if a.id != b.id {
		if a.id > b.id {
			return -1
		}
		return 1
	}
	return 0
}

func afterParsedCursor(t int64, id string, cur parsedUnifiedCursor) bool {
	return t < cur.T || (t == cur.T && id < cur.ID)
}

func sourceCursorForKind(kind string, cur parsedUnifiedCursor, hasCursor bool) (beforeCreatedAt int64, beforeID string, active bool) {
	if !hasCursor {
		return 0, "", false
	}
	srcPrefix := api.MergePrefix(kind)
	switch {
	case srcPrefix == cur.Prefix:
		if kind == api.KindVideo && cur.HasNumericVideoID {
			return cur.T, strconv.FormatInt(cur.VideoID, 10), true
		}
		return cur.T, cur.RawID, true
	case srcPrefix > cur.Prefix:
		// All items of this kind at cur.T sort before cur.ID (already emitted); strictly < cur.T.
		return cur.T, "", true
	default:
		// All items of this kind at cur.T sort after cur.ID (not yet emitted); include cur.T via < cur.T+1.
		t := cur.T
		if t < math.MaxInt64 {
			t++
		}
		return t, "", true
	}
}

func entryFromVideo(it AuthorFeedItem) mergedEntry {
	copyIt := it
	rawID := strings.TrimSpace(it.VideoUUID)
	if rawID == "" {
		rawID = strconv.FormatInt(it.VideoID, 10)
	}
	var altKey string
	if it.VideoID > 0 {
		altKey = "video:#" + strconv.FormatInt(it.VideoID, 10)
	}
	return mergedEntry{
		kind:   api.KindVideo,
		rawID:  rawID,
		altKey: altKey,
		t:      it.UploadedAt,
		id:     videoMergeID(it.VideoID),
		video:  &copyIt,
	}
}

func entryFromMoment(it MomentFeedItem) mergedEntry {
	copyIt := it
	return mergedEntry{
		kind:   api.KindMoment,
		rawID:  strings.TrimSpace(it.MomentID),
		t:      it.CreatedAt,
		id:     momentMergeID(it.MomentID),
		moment: &copyIt,
	}
}

func entryFromFeedItem(it content.FeedItem) mergedEntry {
	copyIt := it
	normKind, ok := api.NormalizeKind(it.Kind)
	if !ok || normKind == api.KindAll {
		normKind = strings.ToLower(strings.TrimSpace(it.Kind))
	}
	copyIt.Kind = normKind
	copyIt.ID = strings.TrimSpace(it.ID)
	rawID := copyIt.ID
	var altKey string
	if normKind == api.KindVideo {
		if uuid := extractString(copyIt.Extra, "videoUuid"); uuid != "" {
			rawID = uuid
		}
		if vid := api.ExtractInt64(copyIt.Extra, "videoId"); vid > 0 {
			altKey = "video:#" + strconv.FormatInt(vid, 10)
		} else if vid, err := strconv.ParseInt(copyIt.ID, 10, 64); err == nil && vid > 0 {
			altKey = "video:#" + strconv.FormatInt(vid, 10)
		}
	}
	return mergedEntry{
		kind:   normKind,
		rawID:  rawID,
		altKey: altKey,
		t:      copyIt.CreatedAt,
		id:     api.MergeID(copyIt),
		item:   &copyIt,
	}
}

func entryDedupKeys(e mergedEntry) (primary, secondary string) {
	if e.rawID != "" {
		primary = e.kind + ":" + e.rawID
	} else {
		primary = e.kind + ":" + e.id
	}
	secondary = e.altKey
	if secondary == primary {
		secondary = ""
	}
	return primary, secondary
}

// mergeAndDeduplicate merges candidates from all N streams (write-fanout inbox, passive
// feed.sources@1, and legacy readers) in deterministic (createdAt DESC, mergeID DESC) order,
// deduplicating by (kind, id) while preserving the richest payload when duplicate streams overlap.
func mergeAndDeduplicate(candidates []mergedEntry) []mergedEntry {
	if len(candidates) == 0 {
		return nil
	}
	slices.SortStableFunc(candidates, compareMerged)
	indexByKey := make(map[string]int, len(candidates)*2)
	unique := make([]mergedEntry, 0, len(candidates))
	for _, c := range candidates {
		k1, k2 := entryDedupKeys(c)
		existingIdx := -1
		if idx, ok := indexByKey[k1]; ok {
			existingIdx = idx
		} else if k2 != "" {
			if idx, ok := indexByKey[k2]; ok {
				existingIdx = idx
			}
		}
		if existingIdx >= 0 {
			dst := &unique[existingIdx]
			if dst.video == nil && c.video != nil {
				dst.video = c.video
			}
			if dst.moment == nil && c.moment != nil {
				dst.moment = c.moment
			}
			if dst.item == nil && c.item != nil {
				dst.item = c.item
			}
			indexByKey[k1] = existingIdx
			if k2 != "" {
				indexByKey[k2] = existingIdx
			}
			continue
		}
		idx := len(unique)
		unique = append(unique, c)
		indexByKey[k1] = idx
		if k2 != "" {
			indexByKey[k2] = idx
		}
	}
	return unique
}

func extractString(extra map[string]any, key string) string {
	if extra == nil {
		return ""
	}
	if s, ok := extra[key].(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

func extractFloat64(extra map[string]any, key string) float64 {
	if extra == nil {
		return 0
	}
	switch n := extra[key].(type) {
	case float64:
		return n
	case float32:
		return float64(n)
	case int64:
		return float64(n)
	case int:
		return float64(n)
	case int32:
		return float64(n)
	}
	return 0
}

type resolvedBlockPolicy struct {
	blockedAuthors    []string
	excludedTagIDs    []int64
	blockedTagIDSet   map[int64]struct{}
	blockedTagTermSet map[string]struct{}
	blockedTagTokens  []string
	textMatch         func(string) bool
}

func (p resolvedBlockPolicy) hasFeedItemFilter() bool {
	return p.textMatch != nil || len(p.blockedTagIDSet) > 0 || len(p.blockedTagTermSet) > 0
}

func parsePositiveTagID(v any) (int64, bool) {
	switch n := v.(type) {
	case int64:
		return n, n > 0
	case int:
		return int64(n), n > 0
	case int32:
		return int64(n), n > 0
	case uint64:
		if n > 0 && n <= math.MaxInt64 {
			return int64(n), true
		}
	case uint32:
		return int64(n), n > 0
	case float64:
		if !math.IsNaN(n) && !math.IsInf(n, 0) && n > 0 && n == math.Trunc(n) && n <= float64(math.MaxInt64) {
			return int64(n), true
		}
	case float32:
		f := float64(n)
		if !math.IsNaN(f) && !math.IsInf(f, 0) && f > 0 && f == math.Trunc(f) {
			return int64(f), true
		}
	case string:
		s := strings.TrimSpace(n)
		if strings.HasPrefix(strings.ToLower(s), "tag:") {
			s = strings.TrimSpace(s[4:])
		}
		if parsed, err := strconv.ParseInt(s, 10, 64); err == nil && parsed > 0 {
			return parsed, true
		}
	}
	return 0, false
}

func extractInt64Slice(extra map[string]any, key string) []int64 {
	if extra == nil {
		return nil
	}
	raw, ok := extra[key]
	if !ok || raw == nil {
		return nil
	}
	switch s := raw.(type) {
	case []int64:
		out := make([]int64, 0, len(s))
		for _, v := range s {
			if v > 0 {
				out = append(out, v)
			}
		}
		return out
	case []int:
		out := make([]int64, 0, len(s))
		for _, v := range s {
			if v > 0 {
				out = append(out, int64(v))
			}
		}
		return out
	case []int32:
		out := make([]int64, 0, len(s))
		for _, v := range s {
			if v > 0 {
				out = append(out, int64(v))
			}
		}
		return out
	case []float64:
		out := make([]int64, 0, len(s))
		for _, v := range s {
			if id, ok := parsePositiveTagID(v); ok {
				out = append(out, id)
			}
		}
		return out
	case []string:
		out := make([]int64, 0, len(s))
		for _, v := range s {
			if id, ok := parsePositiveTagID(v); ok {
				out = append(out, id)
			}
		}
		return out
	case []any:
		out := make([]int64, 0, len(s))
		for _, v := range s {
			if id, ok := parsePositiveTagID(v); ok {
				out = append(out, id)
			}
		}
		return out
	default:
		rv := reflect.ValueOf(raw)
		if rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array {
			out := make([]int64, 0, rv.Len())
			for i := 0; i < rv.Len(); i++ {
				if id, ok := parsePositiveTagID(rv.Index(i).Interface()); ok {
					out = append(out, id)
				}
			}
			return out
		}
	}
	return nil
}

func feedItemMatchesText(it content.FeedItem, match func(string) bool) bool {
	if match == nil {
		return false
	}
	if match(it.Title) || match(it.Summary) {
		return true
	}
	if body := extractString(it.Extra, "body"); body != "" && match(body) {
		return true
	}
	return false
}

func feedItemMatchesBlockedTags(it content.FeedItem, policy resolvedBlockPolicy) bool {
	if len(policy.blockedTagIDSet) == 0 && len(policy.blockedTagTermSet) == 0 {
		return false
	}
	if len(policy.blockedTagIDSet) > 0 {
		for _, tid := range extractInt64Slice(it.Extra, "tagIds") {
			if _, blocked := policy.blockedTagIDSet[tid]; blocked {
				return true
			}
		}
	}
	for _, rawTag := range it.Tags {
		trimmed := strings.TrimSpace(rawTag)
		if trimmed == "" {
			continue
		}
		lower := strings.ToLower(trimmed)
		if _, blocked := policy.blockedTagTermSet[lower]; blocked {
			return true
		}
		if len(policy.blockedTagIDSet) > 0 {
			if tid, ok := parsePositiveTagID(trimmed); ok {
				if _, blocked := policy.blockedTagIDSet[tid]; blocked {
					return true
				}
			}
		}
	}
	return false
}

func feedItemBlocked(it content.FeedItem, policy resolvedBlockPolicy) bool {
	return feedItemMatchesText(it, policy.textMatch) || feedItemMatchesBlockedTags(it, policy)
}

func filterFeedItemsBlocked(items []content.FeedItem, policy resolvedBlockPolicy) []content.FeedItem {
	if !policy.hasFeedItemFilter() || len(items) == 0 {
		return items
	}
	kept := make([]content.FeedItem, 0, len(items))
	for _, it := range items {
		if feedItemBlocked(it, policy) {
			continue
		}
		kept = append(kept, it)
	}
	return kept
}

func promotedSlotToUnifiedItem(slot PromotedSlot) UnifiedFeedItem {
	kind := strings.ToLower(strings.TrimSpace(slot.TargetKind))
	if norm, ok := api.NormalizeKind(kind); ok && norm != api.KindAll {
		kind = norm
	}
	if kind == "" {
		kind = "promoted"
	}
	targetID := strings.TrimSpace(slot.TargetID)
	if targetID == "" {
		targetID = strings.TrimSpace(slot.CreativeID)
	}
	if targetID == "" {
		targetID = strings.TrimSpace(slot.CampaignID)
	}
	badge := strings.TrimSpace(slot.Badge)
	if badge == "" {
		badge = "sponsored"
	}
	return UnifiedFeedItem{
		ItemType: kind,
		ID:       "promo:" + strings.TrimSpace(slot.CampaignID) + ":" + strings.TrimSpace(slot.CreativeID),
		Content: &FeedContentData{
			Kind:      kind,
			ItemID:    targetID,
			Title:     slot.Title,
			Summary:   slot.Summary,
			CoverURL:  slot.CoverURL,
			AuthorUID: slot.AdvertiserUID,
		},
		Sponsored: &SponsoredInfoDTO{
			IsSponsored:     true,
			Badge:           badge,
			DisclosureText:  slot.DisclosureText,
			CampaignID:      slot.CampaignID,
			CreativeID:      slot.CreativeID,
			ImpressionToken: slot.ImpressionToken,
			LandingURL:      slot.LandingURL,
		},
	}
}

func splicePromotedSlots(organic []UnifiedFeedItem, slots []PromotedSlot) []UnifiedFeedItem {
	if len(slots) == 0 {
		return organic
	}
	type indexedSlot struct {
		pos  int
		ord  int
		slot PromotedSlot
	}
	ordered := make([]indexedSlot, 0, len(slots))
	for i, s := range slots {
		pos := s.InsertIndex
		if pos < 0 {
			pos = 0
		} else if pos > len(organic) {
			pos = len(organic)
		}
		ordered = append(ordered, indexedSlot{pos: pos, ord: i, slot: s})
	}
	slices.SortStableFunc(ordered, func(a, b indexedSlot) int {
		if a.pos != b.pos {
			if a.pos < b.pos {
				return -1
			}
			return 1
		}
		if a.ord < b.ord {
			return -1
		}
		if a.ord > b.ord {
			return 1
		}
		return 0
	})
	out := make([]UnifiedFeedItem, 0, len(organic)+len(ordered))
	si := 0
	for i := 0; i <= len(organic); i++ {
		for si < len(ordered) && ordered[si].pos == i {
			out = append(out, promotedSlotToUnifiedItem(ordered[si].slot))
			si++
		}
		if i < len(organic) {
			out = append(out, organic[i])
		}
	}
	return out
}

func feedItemToVideoDTO(it content.FeedItem, profiles map[string]ProfileCard, aliases map[string]string) FeedVideoData {
	vid := api.ExtractInt64(it.Extra, "videoId")
	if vid == 0 {
		if parsed, err := strconv.ParseInt(strings.TrimSpace(it.ID), 10, 64); err == nil && parsed > 0 {
			vid = parsed
		}
	}
	vUUID := extractString(it.Extra, "videoUuid")
	if vUUID == "" && vid == 0 {
		vUUID = it.ID
	} else if vUUID == "" && it.ID != strconv.FormatInt(vid, 10) {
		vUUID = it.ID
	}
	card := FeedVideoData{
		VideoUUID:    vUUID,
		VideoID:      vid,
		Title:        it.Title,
		Cover:        it.CoverURL,
		Description:  it.Summary,
		Duration:     extractFloat64(it.Extra, "duration"),
		WatchedCount: api.ExtractInt64(it.Extra, "watchedCount"),
		Partition:    it.Partition,
		UploaderUID:  it.AuthorUID,
		UploadedAt:   formatMillis(it.CreatedAt),
		UpdatedAt:    formatMillis(api.ExtractInt64(it.Extra, "editedAt")),
	}
	if prof, ok := profiles[it.AuthorAccountID]; ok {
		card.UploaderUsername = prof.Username
		card.UploaderNickname = prof.Nickname
		card.UploaderAvatar = prof.Avatar
		if card.UploaderUID == 0 {
			card.UploaderUID = prof.UID
		}
	}
	if alias, ok := aliases[it.AuthorAccountID]; ok && alias != "" {
		card.UploaderAlias = alias
	}
	return card
}

func feedItemToMomentDTO(it content.FeedItem, profiles map[string]ProfileCard, aliases map[string]string) FeedMomentData {
	mid := extractString(it.Extra, "momentId")
	if mid == "" {
		mid = it.ID
	}
	body := extractString(it.Extra, "body")
	if body == "" {
		body = it.Summary
	}
	card := FeedMomentData{
		MomentID:     mid,
		AuthorUID:    it.AuthorUID,
		Kind:         extractString(it.Extra, "momentKind"),
		Title:        it.Title,
		Body:         body,
		CoverURL:     it.CoverURL,
		MediaCount:   int(api.ExtractInt64(it.Extra, "mediaCount")),
		Visibility:   extractString(it.Extra, "visibility"),
		RepostCount:  api.ExtractInt64(it.Extra, "repostCount"),
		CommentCount: api.ExtractInt64(it.Extra, "commentCount"),
		CreatedAt:    formatMillis(it.CreatedAt),
	}
	if prof, ok := profiles[it.AuthorAccountID]; ok {
		card.AuthorUsername = prof.Username
		card.AuthorNickname = prof.Nickname
		card.AuthorAvatar = prof.Avatar
		if card.AuthorUID == 0 {
			card.AuthorUID = prof.UID
		}
	}
	if alias, ok := aliases[it.AuthorAccountID]; ok && alias != "" {
		card.AuthorAlias = alias
	}
	return card
}

func toContentDTO(it content.FeedItem, profiles map[string]ProfileCard, aliases map[string]string) FeedContentData {
	card := FeedContentData{
		Kind:      it.Kind,
		ItemID:    it.ID,
		ShortCode: it.ShortCode,
		Title:     it.Title,
		Summary:   it.Summary,
		CoverURL:  it.CoverURL,
		AuthorUID: it.AuthorUID,
		Partition: it.Partition,
		Tags:      slices.Clone(it.Tags),
		CreatedAt: formatMillis(it.CreatedAt),
		Extra:     it.Extra,
	}
	if prof, ok := profiles[it.AuthorAccountID]; ok {
		card.AuthorUsername = prof.Username
		card.AuthorNickname = prof.Nickname
		card.AuthorAvatar = prof.Avatar
		if card.AuthorUID == 0 {
			card.AuthorUID = prof.UID
		}
	}
	if alias, ok := aliases[it.AuthorAccountID]; ok && alias != "" {
		card.AuthorAlias = alias
	}
	return card
}

func (h Handlers) fetchAliases(ctx context.Context, viewerAccountID string, authorIDs []string) map[string]string {
	if h.Aliases == nil || viewerAccountID == "" || len(authorIDs) == 0 {
		return nil
	}
	aliases, err := h.Aliases.BatchAliases(ctx, viewerAccountID, authorIDs)
	if err != nil {
		return nil
	}
	return aliases
}

func entryAuthorAccountID(e mergedEntry) string {
	switch {
	case e.video != nil && e.video.AuthorAccountID != "":
		return e.video.AuthorAccountID
	case e.moment != nil && e.moment.AuthorAccountID != "":
		return e.moment.AuthorAccountID
	case e.item != nil:
		return e.item.AuthorAccountID
	default:
		return ""
	}
}
