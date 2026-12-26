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
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/search"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/hotboard"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/queryparser"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/textnorm"
)

func (h Handlers) federatedSearch(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	started := time.Now()
	q := r.URL.Query()

	rawQ := strings.TrimSpace(q.Get("q"))
	if utf8.RuneCountInString(rawQ) > maxQueryRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_input")
		return
	}

	kinds, ok := parseKindsParam(q.Get("type"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_kind")
		return
	}

	pubFrom, ok := parseTimestampParam(q.Get("publishedFrom"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_time_range")
		return
	}
	pubTo, ok := parseTimestampParam(q.Get("publishedTo"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_time_range")
		return
	}
	if pubFrom != nil && pubTo != nil && *pubFrom > *pubTo {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_time_range")
		return
	}

	minDur, maxDur, ok := api.DurationBucketBounds(q.Get("durationBucket"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_duration")
		return
	}
	expMinDur, ok := parseOptionalFloatParam(q.Get("minDuration"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_duration")
		return
	}
	expMaxDur, ok := parseOptionalFloatParam(q.Get("maxDuration"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_duration")
		return
	}
	if expMinDur != nil {
		minDur = expMinDur
	}
	if expMaxDur != nil {
		maxDur = expMaxDur
	}
	if minDur != nil && maxDur != nil && *minDur > *maxDur {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_duration")
		return
	}

	hasSubtitles, ok := parseOptionalBoolParam(q.Get("hasSubtitles"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_input")
		return
	}

	sortBy, ok := api.NormalizeSort(q.Get("sort"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_sort")
		return
	}

	page := 1
	if rawPage := strings.TrimSpace(q.Get("page")); rawPage != "" {
		n, err := strconv.Atoi(rawPage)
		if err != nil || n < 1 || n > 1000 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_pagination")
			return
		}
		page = n
	}
	pageSize, ok := parseLimitParam(q.Get("pageSize"), defaultPageSize, maxPageSize)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_pagination")
		return
	}

	partition := strings.ToLower(strings.TrimSpace(q.Get("partition")))
	subPartition := strings.ToLower(strings.TrimSpace(q.Get("subPartition")))

	ctx := r.Context()
	cfg := h.settings(ctx)
	parsed := queryparser.Parse(rawQ)

	// Resolve direct numeric ID, cv<articleNo>, or DK1/DA1 short-code jump via optional resolvers.
	var directMatch *DirectMatchDTO
	if parsed.DirectJump != nil {
		switch parsed.DirectJump.Kind {
		case queryparser.DirectJumpArticleNo, queryparser.DirectJumpArticleShortCode:
			if h.Articles != nil {
				if ra, found, err := h.Articles.Resolve(ctx, parsed.DirectJump.Ref); err == nil && found && ra.Published {
					matchType := "article_no"
					if parsed.DirectJump.Kind == queryparser.DirectJumpArticleShortCode {
						matchType = "short_code"
					}
					directMatch = &DirectMatchDTO{
						Kind:      api.KindArticle,
						ID:        ra.ArticleID,
						ArticleNo: ra.ArticleNo,
						ShortCode: ra.ShortCode,
						Title:     ra.Title,
						CoverURL:  ra.CoverURL,
						AuthorUID: ra.AuthorUID,
						CircleID:  ra.CircleID,
						MatchType: matchType,
					}
				}
			}
		default:
			if h.Videos != nil {
				if rv, found, err := h.Videos.Resolve(ctx, parsed.DirectJump.Ref); err == nil && found && rv.Published {
					directMatch = &DirectMatchDTO{
						Kind:      api.KindVideo,
						ID:        rv.VideoUUID,
						VideoID:   rv.VideoID,
						ShortCode: rv.ShortCode,
						AuthorUID: rv.AuthorUID,
						MatchType: parsed.DirectJump.Kind,
					}
				}
			}
			if directMatch == nil && parsed.DirectJump.Kind == queryparser.DirectJumpVideoID && h.Articles != nil {
				if ra, found, err := h.Articles.Resolve(ctx, parsed.DirectJump.Ref); err == nil && found && ra.Published {
					directMatch = &DirectMatchDTO{
						Kind:      api.KindArticle,
						ID:        ra.ArticleID,
						ArticleNo: ra.ArticleNo,
						ShortCode: ra.ShortCode,
						Title:     ra.Title,
						CoverURL:  ra.CoverURL,
						AuthorUID: ra.AuthorUID,
						CircleID:  ra.CircleID,
						MatchType: "article_no",
					}
				}
			}
		}
	}

	sq := search.Query{
		Keyword:       parsed.Keyword,
		Kinds:         kinds,
		AuthorUID:     parsed.AuthorUID,
		ExactPhrases:  parsed.ExactPhrases,
		ExcludeTerms:  parsed.ExcludeTerms,
		Partition:     partition,
		SubPartition:  subPartition,
		HasSubtitles:  hasSubtitles,
		MinDuration:   minDur,
		MaxDuration:   maxDur,
		PublishedFrom: pubFrom,
		PublishedTo:   pubTo,
		SortBy:        sortBy,
		Page:          page,
		PageSize:      pageSize,
	}

	var (
		hits     []SearchHitDTO
		total    int64
		degraded bool
		source   string
	)

	if h.IndexClient != nil && h.IndexClient.Enabled() {
		res, err := h.IndexClient.Search(ctx, sq)
		if err == nil {
			hits = make([]SearchHitDTO, 0, len(res.Hits))
			for _, hit := range res.Hits {
				hits = append(hits, SearchHitDTO{
					ID:          hit.ID,
					Kind:        hit.Kind,
					Score:       hit.Score,
					Title:       hit.Title,
					Snippet:     hit.Snippet,
					AuthorUID:   hit.AuthorUID,
					PublishedAt: formatTime(hit.PublishedAt),
					Extra:       cloneExtra(hit.Extra),
				})
			}
			total = res.Total
			degraded = res.Degraded
			source = "index"
		} else {
			if !cfg.DegradeToLocal {
				h.writeErr(w, r, http.StatusServiceUnavailable, "search.index_unavailable")
				return
			}
			localHits, localTotal, localErr := h.executeLocalFederatedSearch(ctx, parsed, sq)
			if localErr != nil {
				h.writeErr(w, r, http.StatusServiceUnavailable, "search.service_unavailable")
				return
			}
			hits = localHits
			total = localTotal
			degraded = true
			source = "local_fallback"
		}
	} else {
		if !cfg.DegradeToLocal {
			h.writeErr(w, r, http.StatusServiceUnavailable, "search.index_unavailable")
			return
		}
		localHits, localTotal, localErr := h.executeLocalFederatedSearch(ctx, parsed, sq)
		if localErr != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "search.service_unavailable")
			return
		}
		hits = localHits
		total = localTotal
		degraded = true
		source = "local_fallback"
	}

	if hits == nil {
		hits = []SearchHitDTO{}
	}

	// Best-effort side effects on first page of non-empty queries: anti-spam hot event + user history.
	if page == 1 && rawQ != "" && h.Store != nil {
		now := h.nowMillis()
		trackTerm := strings.TrimSpace(parsed.Keyword)
		if trackTerm == "" {
			trackTerm = rawQ
		}
		normTerm := textnorm.Normalize(trackTerm)
		if normTerm != "" {
			var accountID string
			if viewer != nil {
				accountID = viewer.AccountID
			}
			_, _ = h.Store.RecordHotEvent(ctx, api.HotEvent{
				BucketHour:      hotboard.TruncateHourUTC(now),
				Query:           trackTerm,
				NormalizedQuery: normTerm,
				ActorKey:        hotboard.ActorKey(accountID, clientPeerAddr(r)),
				CreatedAt:       now,
			})
			if accountID != "" && !h.isRecentSearchOptedOut(ctx, accountID) {
				_, _ = h.Store.UpsertHistory(ctx, accountID, rawQ, textnorm.Normalize(rawQ), cfg.MaxHistoryPerUser, now)
			}
		}
	}

	hasMore := int64(page*pageSize) < total
	tookMs := time.Since(started).Milliseconds()
	h.Responder.OK(w, r, SearchResponseDTO{
		Query:       rawQ,
		Parsed:      toParsedQueryDTO(parsed),
		DirectMatch: directMatch,
		Hits:        hits,
		Total:       total,
		TookMs:      tookMs,
		Degraded:    degraded,
		Source:      source,
	}, &transport.Meta{
		Page: &transport.PageMeta{
			Page:     page,
			PageSize: pageSize,
			Total:    total,
			HasMore:  hasMore,
		},
	})
}

type scoredHit struct {
	key             string
	dto             SearchHitDTO
	views           int64
	danmaku         int64
	favorites       int64
	publishedAtMs   int64
}

func (h Handlers) executeLocalFederatedSearch(ctx context.Context, parsed queryparser.ParsedQuery, sq search.Query) ([]SearchHitDTO, int64, error) {
	merged := make(map[string]scoredHit)

	var synonyms []api.SynonymGroup
	if h.Store != nil {
		if syns, err := h.Store.ListSynonyms(ctx, true); err == nil {
			synonyms = syns
		}
		docs, err := h.Store.ListDocuments(ctx, api.DocumentFilter{
			Kinds:         sq.Kinds,
			AuthorUID:     sq.AuthorUID,
			Partition:     sq.Partition,
			SubPartition:  sq.SubPartition,
			HasSubtitles:  sq.HasSubtitles,
			MinDuration:   sq.MinDuration,
			MaxDuration:   sq.MaxDuration,
			PublishedFrom: sq.PublishedFrom,
			PublishedTo:   sq.PublishedTo,
			Limit:         1500,
		})
		if err != nil {
			return nil, 0, err
		}
		for _, doc := range docs {
			score, matched := textnorm.LexicalScore(
				doc,
				parsed.Keyword,
				parsed.ExactPhrases,
				parsed.ExcludeTerms,
				parsed.Topics,
				synonyms,
			)
			if !matched {
				continue
			}
			key := doc.DocKey
			if key == "" {
				key = api.MakeDocKey(doc.Kind, doc.ID)
			}
			merged[key] = scoredHit{
				key: key,
				dto: SearchHitDTO{
					ID:              doc.ID,
					Kind:            doc.Kind,
					ShortCode:       doc.ShortCode,
					Score:           score,
					Title:           doc.Title,
					Snippet:         textnorm.ExtractSnippet(doc.Title, doc.Body, parsed.Keyword, parsed.ExactPhrases, 160),
					CoverURL:        doc.CoverURL,
					AuthorUID:       doc.AuthorUID,
					Partition:       doc.Partition,
					SubPartition:    doc.SubPartition,
					Tags:            slices.Clone(doc.Tags),
					HasSubtitles:    doc.HasSubtitles,
					DurationSeconds: doc.DurationSeconds,
					Views:           doc.Views,
					DanmakuCount:    doc.DanmakuCount,
					FavoriteCount:   doc.FavoriteCount,
					PublishedAt:     formatTime(doc.PublishedAt),
					Extra:           cloneExtra(doc.Extra),
				},
				views:         doc.Views,
				danmaku:       doc.DanmakuCount,
				favorites:     doc.FavoriteCount,
				publishedAtMs: doc.PublishedAt,
			}
		}
	}

	// Fan out to passive search.sources@1 contributors and merge deduplicated results.
	if h.Sources != nil {
		fallbackLimit := sq.Page*sq.PageSize + 50
		if fallbackLimit > 500 {
			fallbackLimit = 500
		}
		fbQuery := content.SearchFallbackQuery{
			Keyword:       parsed.Keyword,
			AuthorUID:     sq.AuthorUID,
			Partition:     sq.Partition,
			HasSubtitles:  sq.HasSubtitles,
			MinDuration:   sq.MinDuration,
			MaxDuration:   sq.MaxDuration,
			PublishedFrom: sq.PublishedFrom,
			PublishedTo:   sq.PublishedTo,
			SortBy:        sq.SortBy,
			Limit:         fallbackLimit,
		}
		for _, src := range h.Sources.ForKinds(sq.Kinds) {
			if src.SearchLocal == nil {
				continue
			}
			items, err := src.SearchLocal(ctx, fbQuery)
			if err != nil {
				continue
			}
			for _, it := range items {
				kind := strings.ToLower(strings.TrimSpace(it.Kind))
				if kind == "" {
					kind = src.Kind
				}
				if !matchesFallbackFilters(it, sq) {
					continue
				}
				asDoc := api.SearchDocument{
					ID:              it.ID,
					Kind:            kind,
					ShortCode:       it.ShortCode,
					Title:           it.Title,
					Body:            it.Snippet,
					Tags:            it.Tags,
					AuthorUID:       it.AuthorUID,
					Partition:       it.Partition,
					Views:           it.Views,
					DanmakuCount:    it.DanmakuCount,
					FavoriteCount:   it.FavoriteCount,
					DurationSeconds: it.DurationSeconds,
					HasSubtitles:    it.HasSubtitles,
					PublishedAt:     it.PublishedAt,
				}
				lexScore, matched := textnorm.LexicalScore(
					asDoc,
					parsed.Keyword,
					parsed.ExactPhrases,
					parsed.ExcludeTerms,
					parsed.Topics,
					synonyms,
				)
				if !matched {
					continue
				}
				score := lexScore
				if it.Score > score {
					score = it.Score
				}
				key := api.MakeDocKey(kind, it.ID)
				if existing, exists := merged[key]; exists && existing.dto.Score >= score {
					continue
				}
				snippet := strings.TrimSpace(it.Snippet)
				if snippet == "" {
					snippet = textnorm.ExtractSnippet(it.Title, "", parsed.Keyword, parsed.ExactPhrases, 160)
				}
				merged[key] = scoredHit{
					key: key,
					dto: SearchHitDTO{
						ID:              it.ID,
						Kind:            kind,
						ShortCode:       it.ShortCode,
						Score:           score,
						Title:           it.Title,
						Snippet:         snippet,
						CoverURL:        it.CoverURL,
						AuthorUID:       it.AuthorUID,
						Partition:       it.Partition,
						Tags:            slices.Clone(it.Tags),
						HasSubtitles:    it.HasSubtitles,
						DurationSeconds: it.DurationSeconds,
						Views:           it.Views,
						DanmakuCount:    it.DanmakuCount,
						FavoriteCount:   it.FavoriteCount,
						PublishedAt:     formatTime(it.PublishedAt),
					},
					views:         it.Views,
					danmaku:       it.DanmakuCount,
					favorites:     it.FavoriteCount,
					publishedAtMs: it.PublishedAt,
				}
			}
		}
	}

	rows := make([]scoredHit, 0, len(merged))
	for _, row := range merged {
		rows = append(rows, row)
	}
	sortScoredHits(rows, sq.SortBy)

	total := int64(len(rows))
	start := (sq.Page - 1) * sq.PageSize
	if start >= len(rows) {
		return []SearchHitDTO{}, total, nil
	}
	end := min(start+sq.PageSize, len(rows))
	out := make([]SearchHitDTO, 0, end-start)
	for _, row := range rows[start:end] {
		out = append(out, row.dto)
	}
	return out, total, nil
}

func matchesFallbackFilters(it content.SearchItem, sq search.Query) bool {
	if sq.AuthorUID != nil && it.AuthorUID != *sq.AuthorUID {
		return false
	}
	if sq.Partition != "" && !strings.EqualFold(it.Partition, sq.Partition) {
		return false
	}
	if sq.HasSubtitles != nil && it.HasSubtitles != *sq.HasSubtitles {
		return false
	}
	if sq.MinDuration != nil && it.DurationSeconds < *sq.MinDuration {
		return false
	}
	if sq.MaxDuration != nil && it.DurationSeconds > *sq.MaxDuration {
		return false
	}
	if sq.PublishedFrom != nil && it.PublishedAt < *sq.PublishedFrom {
		return false
	}
	if sq.PublishedTo != nil && it.PublishedAt > *sq.PublishedTo {
		return false
	}
	return true
}

func sortScoredHits(rows []scoredHit, sortBy string) {
	slices.SortFunc(rows, func(a, b scoredHit) int {
		switch sortBy {
		case api.SortViews:
			if a.views != b.views {
				if a.views > b.views {
					return -1
				}
				return 1
			}
		case api.SortLatest:
			if a.publishedAtMs != b.publishedAtMs {
				if a.publishedAtMs > b.publishedAtMs {
					return -1
				}
				return 1
			}
		case api.SortDanmaku:
			if a.danmaku != b.danmaku {
				if a.danmaku > b.danmaku {
					return -1
				}
				return 1
			}
		case api.SortFavorites:
			if a.favorites != b.favorites {
				if a.favorites > b.favorites {
					return -1
				}
				return 1
			}
		}
		if a.dto.Score != b.dto.Score {
			if a.dto.Score > b.dto.Score {
				return -1
			}
			return 1
		}
		if a.publishedAtMs != b.publishedAtMs {
			if a.publishedAtMs > b.publishedAtMs {
				return -1
			}
			return 1
		}
		return strings.Compare(a.key, b.key)
	})
}

func (h Handlers) suggest(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	q := r.URL.Query()
	rawQ := strings.TrimSpace(q.Get("q"))
	if utf8.RuneCountInString(rawQ) > maxQueryRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_input")
		return
	}
	limit, ok := parseLimitParam(q.Get("limit"), defaultSuggestLim, maxSuggestLimit)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_pagination")
		return
	}
	if rawQ == "" {
		w.Header().Set("Cache-Control", "public, max-age=15")
		h.Responder.OK(w, r, SuggestResponseDTO{
			Query:       "",
			Suggestions: []SuggestItemDTO{},
		})
		return
	}

	ctx := r.Context()
	cfg := h.settings(ctx)
	cacheKey := textnorm.Normalize(rawQ) + ":" + strconv.Itoa(limit)

	resp, err := hotcache.GetOrLoad(ctx, h.suggestCache, cacheKey, func(loadCtx context.Context) (SuggestResponseDTO, error) {
		var extSuggestions []string
		if h.IndexClient != nil && h.IndexClient.Enabled() {
			if s, sErr := h.IndexClient.Suggest(loadCtx, rawQ, limit); sErr == nil {
				extSuggestions = s
			}
		}

		var hotTerms []api.HotTerm
		var docs []api.SearchDocument
		var synonyms []api.SynonymGroup
		if h.Store != nil {
			if ht, hErr := h.Store.ListHotBoard(loadCtx, false, 100); hErr == nil {
				hotTerms = ht
			}
			if ds, dErr := h.Store.ListDocuments(loadCtx, api.DocumentFilter{Limit: cfg.MaxSuggestCandidates}); dErr == nil {
				docs = ds
			}
			if syns, sErr := h.Store.ListSynonyms(loadCtx, true); sErr == nil {
				synonyms = syns
			}
		}

		cands := textnorm.BuildSuggestions(rawQ, extSuggestions, hotTerms, docs, limit)
		items := make([]SuggestItemDTO, 0, len(cands))
		for _, c := range cands {
			items = append(items, SuggestItemDTO{
				Text:   c.Text,
				Source: c.Source,
				Score:  c.Score,
			})
		}

		vocab := make([]string, 0, len(hotTerms)+len(docs)*2+len(synonyms)*2)
		for _, ht := range hotTerms {
			if !ht.Blocked && ht.DisplayQuery != "" {
				vocab = append(vocab, ht.DisplayQuery)
			}
		}
		for _, g := range synonyms {
			vocab = append(vocab, g.Terms...)
		}
		for _, doc := range docs {
			if doc.Title != "" {
				vocab = append(vocab, doc.Title)
			}
			vocab = append(vocab, doc.Tags...)
		}
		didYouMean, dist := textnorm.DidYouMean(rawQ, vocab, cfg.LevenshteinMaxDistance)

		return SuggestResponseDTO{
			Query:              rawQ,
			Suggestions:        items,
			DidYouMean:         didYouMean,
			DidYouMeanDistance: dist,
		}, nil
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "search.service_unavailable")
		return
	}

	w.Header().Set("Cache-Control", "public, max-age=15")
	h.Responder.OK(w, r, resp)
}
