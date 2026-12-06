package httpapi

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/search"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/textnorm"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/vision"
)

func (h Handlers) semanticSearch(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	started := time.Now()

	var in SemanticSearchRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	query := strings.TrimSpace(in.Query)
	if query == "" || utf8.RuneCountInString(query) > maxQueryRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_input")
		return
	}
	kinds, ok := parseKindsSlice(in.Kinds)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_kind")
		return
	}

	ctx := r.Context()
	cfg := h.settings(ctx)

	alpha := cfg.DefaultSemanticAlpha
	if in.Alpha != nil {
		if *in.Alpha < 0 || *in.Alpha > 1 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_input")
			return
		}
		alpha = *in.Alpha
	}
	limit := in.Limit
	if limit == 0 {
		limit = defaultPageSize
	}
	if limit < 1 || limit > maxPageSize {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_pagination")
		return
	}

	if h.Embedder == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "search.embedder_unavailable")
		return
	}
	vecs, err := h.Embedder.Embed(ctx, []string{query})
	if err != nil || len(vecs) == 0 || len(vecs[0]) == 0 {
		h.writeErr(w, r, http.StatusServiceUnavailable, "search.embedder_unavailable")
		return
	}
	qVec := vecs[0]
	dims := h.Embedder.Dimensions()
	if dims <= 0 {
		dims = len(qVec)
	}

	partition := strings.ToLower(strings.TrimSpace(in.Partition))
	subPartition := strings.ToLower(strings.TrimSpace(in.SubPartition))

	// When external index is enabled, attempt hybrid vector search first.
	if h.IndexClient != nil && h.IndexClient.Enabled() {
		res, sErr := h.IndexClient.Search(ctx, search.Query{
			Keyword:      query,
			Kinds:        kinds,
			Partition:    partition,
			SubPartition: subPartition,
			SortBy:       api.SortRelevance,
			Page:         1,
			PageSize:     limit,
			Vector:       qVec,
			VectorAlpha:  alpha,
		})
		if sErr == nil {
			hits := make([]SemanticHitDTO, 0, len(res.Hits))
			for _, hit := range res.Hits {
				hits = append(hits, SemanticHitDTO{
					ID:          hit.ID,
					Kind:        hit.Kind,
					Title:       hit.Title,
					Snippet:     hit.Snippet,
					AuthorUID:   hit.AuthorUID,
					Score:       hit.Score,
					PublishedAt: formatTime(hit.PublishedAt),
					Extra:       cloneExtra(hit.Extra),
				})
			}
			h.Responder.OK(w, r, SemanticSearchResponseDTO{
				Query:      query,
				Alpha:      alpha,
				Dimensions: dims,
				Degraded:   res.Degraded,
				TookMs:     time.Since(started).Milliseconds(),
				Hits:       hits,
			})
			return
		}
		if !cfg.DegradeToLocal {
			h.writeErr(w, r, http.StatusServiceUnavailable, "search.index_unavailable")
			return
		}
	}

	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "search.service_unavailable")
		return
	}

	docs, err := h.Store.ListDocuments(ctx, api.DocumentFilter{
		Kinds:        kinds,
		Partition:    partition,
		SubPartition: subPartition,
		Limit:        1500,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "search.service_unavailable")
		return
	}
	synonyms, _ := h.Store.ListSynonyms(ctx, true)

	byKey := make(map[string]api.SearchDocument, len(docs))
	var lexRanked []textnorm.RankedItem
	var vecRanked []textnorm.RankedItem

	for _, doc := range docs {
		key := doc.DocKey
		if key == "" {
			key = api.MakeDocKey(doc.Kind, doc.ID)
		}
		byKey[key] = doc

		if lexScore, matched := textnorm.LexicalScore(doc, query, nil, nil, nil, synonyms); matched && lexScore > 0 {
			lexRanked = append(lexRanked, textnorm.RankedItem{Key: key, Score: lexScore})
		}
		if len(doc.Embedding) > 0 {
			if sim := textnorm.CosineSimilarity(qVec, doc.Embedding); sim > 0 {
				vecRanked = append(vecRanked, textnorm.RankedItem{Key: key, Score: sim})
			}
		}
	}

	sortRankedDesc := func(items []textnorm.RankedItem) {
		slices.SortFunc(items, func(a, b textnorm.RankedItem) int {
			if a.Score != b.Score {
				if a.Score > b.Score {
					return -1
				}
				return 1
			}
			return strings.Compare(a.Key, b.Key)
		})
	}
	sortRankedDesc(lexRanked)
	sortRankedDesc(vecRanked)

	fused := textnorm.FuseRRF(lexRanked, vecRanked, alpha, textnorm.DefaultRRFK)
	if len(fused) > limit {
		fused = fused[:limit]
	}

	hits := make([]SemanticHitDTO, 0, len(fused))
	for _, f := range fused {
		doc := byKey[f.Key]
		hits = append(hits, SemanticHitDTO{
			ID:           doc.ID,
			Kind:         doc.Kind,
			Title:        doc.Title,
			Snippet:      textnorm.ExtractSnippet(doc.Title, doc.Body, query, nil, 180),
			AuthorUID:    doc.AuthorUID,
			Partition:    doc.Partition,
			Score:        f.Score,
			LexicalScore: f.LexicalScore,
			VectorScore:  f.VectorScore,
			PublishedAt:  formatTime(doc.PublishedAt),
			Extra:        cloneExtra(doc.Extra),
		})
	}

	h.Responder.OK(w, r, SemanticSearchResponseDTO{
		Query:      query,
		Alpha:      alpha,
		Dimensions: dims,
		Degraded:   h.IndexClient == nil || !h.IndexClient.Enabled(),
		TookMs:     time.Since(started).Milliseconds(),
		Hits:       hits,
	})
}

func (h Handlers) searchByImage(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	started := time.Now()
	ctx := r.Context()
	cfg := h.settings(ctx)

	var (
		rawImageBytes []byte
		imageBase64   string
		imageHash     string
		featureVector []float32
		maxDistance   = cfg.DefaultImageMaxDistance
		limit         = defaultPageSize
		kinds         []string
	)

	ct := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
	if strings.HasPrefix(ct, "multipart/form-data") {
		if err := r.ParseMultipartForm(vision.MaxImageBytes); err != nil {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_image")
			return
		}
		file, _, err := r.FormFile("image")
		if err != nil {
			file, _, err = r.FormFile("file")
		}
		if err == nil && file != nil {
			data, readErr := io.ReadAll(io.LimitReader(file, vision.MaxImageBytes+1))
			// Read-only uploaded multipart stream already consumed into bounded buffer.
			_ = file.Close()
			if readErr != nil || len(data) == 0 || len(data) > vision.MaxImageBytes {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_image")
				return
			}
			rawImageBytes = data
		}
		imageHash = strings.TrimSpace(r.FormValue("imageHash"))
		imageBase64 = strings.TrimSpace(r.FormValue("imageBase64"))
		if rawMaxDist := strings.TrimSpace(r.FormValue("maxDistance")); rawMaxDist != "" {
			n, convErr := strconv.Atoi(rawMaxDist)
			if convErr != nil || n < 0 || n > 64 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_input")
				return
			}
			maxDistance = n
		}
		if rawLim := strings.TrimSpace(r.FormValue("limit")); rawLim != "" {
			n, ok := parseLimitParam(rawLim, defaultPageSize, maxPageSize)
			if !ok {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_pagination")
				return
			}
			limit = n
		}
		if rawKinds := strings.TrimSpace(r.FormValue("kinds")); rawKinds != "" {
			parsedKinds, ok := parseKindsParam(rawKinds)
			if !ok {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_kind")
				return
			}
			kinds = parsedKinds
		}
		if rawVec := strings.TrimSpace(r.FormValue("featureVector")); rawVec != "" {
			if err := json.Unmarshal([]byte(rawVec), &featureVector); err != nil {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_input")
				return
			}
		}
	} else {
		var in ImageSearchRequest
		if !decodeBoundedJSON(r, maxJSONImageBody, &in) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_input")
			return
		}
		imageBase64 = strings.TrimSpace(in.ImageBase64)
		imageHash = strings.TrimSpace(in.ImageHash)
		featureVector = in.FeatureVector
		if in.MaxDistance != nil {
			if *in.MaxDistance < 0 || *in.MaxDistance > 64 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_input")
				return
			}
			maxDistance = *in.MaxDistance
		}
		if in.Limit != 0 {
			if in.Limit < 1 || in.Limit > maxPageSize {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_pagination")
				return
			}
			limit = in.Limit
		}
		parsedKinds, ok := parseKindsSlice(in.Kinds)
		if !ok {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_kind")
			return
		}
		kinds = parsedKinds
	}

	var (
		qPHash, qDHash     uint64
		hasQP, hasQD       bool
		pHashHex, dHashHex string
	)
	switch {
	case len(rawImageBytes) > 0:
		hashes, err := vision.ComputeHashesFromBytes(rawImageBytes)
		if err != nil {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_image")
			return
		}
		qPHash, hasQP = hashes.PHash, true
		qDHash, hasQD = hashes.DHash, true
		pHashHex, dHashHex = hashes.PHashHex, hashes.DHashHex
	case imageBase64 != "":
		hashes, err := vision.ComputeHashesFromBase64(imageBase64)
		if err != nil {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_image")
			return
		}
		qPHash, hasQP = hashes.PHash, true
		qDHash, hasQD = hashes.DHash, true
		pHashHex, dHashHex = hashes.PHashHex, hashes.DHashHex
	case imageHash != "":
		p, hp, d, hd, err := vision.ParseImageHash(imageHash)
		if err != nil {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_image")
			return
		}
		qPHash, hasQP, qDHash, hasQD = p, hp, d, hd
		if hasQP {
			pHashHex = formatHex64(qPHash)
		}
		if hasQD {
			dHashHex = formatHex64(qDHash)
		}
	case len(featureVector) == 0:
		h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_image")
		return
	}

	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "search.service_unavailable")
		return
	}

	docs, err := h.Store.ListDocuments(ctx, api.DocumentFilter{
		Kinds:        kinds,
		RequireImage: true,
		Limit:        2000,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "search.service_unavailable")
		return
	}

	type visualCandidate struct {
		key         string
		dto         ImageSearchHitDTO
		publishedAt int64
	}
	matched := make([]visualCandidate, 0)
	for _, doc := range docs {
		sc, ok := vision.ScoreDocument(qPHash, hasQP, qDHash, hasQD, featureVector, doc, maxDistance)
		if !ok {
			continue
		}
		hit := ImageSearchHitDTO{
			ID:            doc.ID,
			Kind:          doc.Kind,
			Title:         doc.Title,
			CoverURL:      doc.CoverURL,
			AuthorUID:     doc.AuthorUID,
			Partition:     doc.Partition,
			ImageHash:     doc.ImageHash,
			Distance:      sc.Distance,
			FeatureCosine: sc.FeatureCosine,
			Score:         sc.CombinedScore,
			PublishedAt:   formatTime(doc.PublishedAt),
		}
		if sc.PHashDistance >= 0 {
			hit.PHashDistance = sc.PHashDistance
		}
		if sc.DHashDistance >= 0 {
			hit.DHashDistance = sc.DHashDistance
		}
		matched = append(matched, visualCandidate{
			key:         api.MakeDocKey(doc.Kind, doc.ID),
			dto:         hit,
			publishedAt: doc.PublishedAt,
		})
	}

	slices.SortFunc(matched, func(a, b visualCandidate) int {
		if a.dto.Distance != b.dto.Distance {
			if a.dto.Distance < b.dto.Distance {
				return -1
			}
			return 1
		}
		if a.dto.Score != b.dto.Score {
			if a.dto.Score > b.dto.Score {
				return -1
			}
			return 1
		}
		if a.publishedAt != b.publishedAt {
			if a.publishedAt > b.publishedAt {
				return -1
			}
			return 1
		}
		return strings.Compare(a.key, b.key)
	})

	if len(matched) > limit {
		matched = matched[:limit]
	}
	hits := make([]ImageSearchHitDTO, 0, len(matched))
	for _, m := range matched {
		hits = append(hits, m.dto)
	}

	h.Responder.OK(w, r, ImageSearchResponseDTO{
		QueryPHash:     pHashHex,
		QueryDHash:     dHashHex,
		QueryImageHash: vision.FormatCombinedHash(qPHash, hasQP, qDHash, hasQD),
		MaxDistance:    maxDistance,
		TookMs:         time.Since(started).Milliseconds(),
		Hits:           hits,
	})
}

func formatHex64(v uint64) string {
	return fmt.Sprintf("%016x", v)
}
