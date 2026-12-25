package httpapi

import (
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/search"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/indexing"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/textnorm"
)

func (h Handlers) adminGetStats(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "search.service_unavailable")
		return
	}
	ctx := r.Context()
	cfg := h.settings(ctx)

	engineMode := "local_fallback"
	if h.IndexClient != nil && h.IndexClient.Enabled() {
		engineMode = "external"
	}

	regSources := h.Sources.Kinds()
	if regSources == nil {
		regSources = []string{}
	}
	regSet := make(map[string]bool, len(regSources))
	for _, k := range regSources {
		regSet[k] = true
	}

	byKindMap := make(map[string]*SearchKindStatDTO, len(api.AllKinds()))
	for _, k := range api.AllKinds() {
		byKindMap[k] = &SearchKindStatDTO{
			Kind:             k,
			SourceRegistered: regSet[k],
		}
	}

	var totalDocs, vectorDocs, imageDocs int64
	cursor := ""
	const batchSize = 500
	for scanned := 0; scanned < 20000; scanned += batchSize {
		batch, err := h.Store.ScanDocuments(ctx, nil, cursor, batchSize)
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "search.service_unavailable")
			return
		}
		if len(batch) == 0 {
			break
		}
		for _, d := range batch {
			cursor = d.DocKey
			totalDocs++
			st, ok := byKindMap[d.Kind]
			if !ok {
				st = &SearchKindStatDTO{Kind: d.Kind, SourceRegistered: regSet[d.Kind]}
				byKindMap[d.Kind] = st
			}
			st.Documents++
			if len(d.Embedding) > 0 {
				vectorDocs++
				st.WithEmbedding++
			}
			if d.HasPHash || d.HasDHash || d.ImageHash != "" || len(d.FeatureVector) > 0 {
				imageDocs++
				st.WithImageHash++
			}
		}
		if len(batch) < batchSize {
			break
		}
	}

	byKind := make([]SearchKindStatDTO, 0, len(byKindMap))
	for _, k := range api.AllKinds() {
		if st := byKindMap[k]; st != nil {
			byKind = append(byKind, *st)
		}
	}

	syns, _ := h.Store.ListSynonyms(ctx, false)
	hotTerms, _ := h.Store.ListHotBoard(ctx, true, 200)
	blockedHot := 0
	for _, ht := range hotTerms {
		if ht.Blocked {
			blockedHot++
		}
	}

	h.Responder.OK(w, r, SearchAdminStatsDTO{
		EngineMode:             engineMode,
		EmbedderEnabled:        h.Embedder != nil,
		DegradeToLocal:         cfg.DegradeToLocal,
		AutoEmbedOnIndex:       cfg.AutoEmbedOnIndex,
		TotalDocuments:         totalDocs,
		VectorCoveredDocuments: vectorDocs,
		ImageCoveredDocuments:  imageDocs,
		SynonymGroupsCount:     len(syns),
		HotTermsCount:          len(hotTerms),
		BlockedHotTermsCount:   blockedHot,
		RegisteredSources:      regSources,
		ByKind:                 byKind,
	})
}

func (h Handlers) adminSyncSchema(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	ctx := r.Context()
	actor := audit.UUID(p.AccountID)
	obj := audit.Ref("search_schema", "primary")

	qReindex := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("reindex")))
	wantReindex := qReindex == "true" || qReindex == "1"

	var filterKinds []string
	if rawKind := strings.TrimSpace(r.URL.Query().Get("kind")); rawKind != "" {
		normKind, ok := api.NormalizeKind(rawKind)
		if !ok {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_kind")
			return
		}
		if normKind != api.KindAll {
			filterKinds = []string{normKind}
		}
	}

	var groups []api.SynonymGroup
	if h.Store != nil {
		loaded, err := h.Store.ListSynonyms(ctx, true)
		if err != nil {
			_ = audit.Emit(ctx, h.Audit, audit.Event{
				Action:  auditActionSchemaSync,
				Actor:   actor,
				Object:  obj,
				Outcome: audit.Failed,
			})
			h.writeErr(w, r, http.StatusServiceUnavailable, "search.service_unavailable")
			return
		}
		groups = loaded
	}
	lines := textnorm.FormatSynonymLines(groups)

	if h.IndexClient == nil || !h.IndexClient.Enabled() {
		if wantReindex && h.Store != nil {
			svc := &indexing.Service{
				Store:      h.Store,
				Embedder:   h.Embedder,
				Jobs:       h.Jobs,
				RuntimeCfg: h.RuntimeCfg,
				Clock:      h.Clock,
			}
			rep, rErr := svc.BackfillLocal(ctx, filterKinds, h.Sources)
			if rErr != nil {
				_ = audit.Emit(ctx, h.Audit, audit.Event{
					Action:  auditActionSchemaSync,
					Actor:   actor,
					Object:  obj,
					Outcome: audit.Failed,
				})
				h.writeErr(w, r, http.StatusServiceUnavailable, "search.service_unavailable")
				return
			}
			h.purgeSuggestCache()
			_ = audit.Emit(ctx, h.Audit, audit.Event{
				Action:  auditActionSchemaSync,
				Actor:   actor,
				Object:  obj,
				Outcome: audit.Succeeded,
			})
			h.Responder.OK(w, r, SchemaSyncResponseDTO{
				Synced:             false,
				Mode:               "local_fallback",
				SynonymRulesCount:  len(lines),
				ReindexedDocuments: rep.ReindexedDocuments,
			})
			return
		}
		_ = audit.Emit(ctx, h.Audit, audit.Event{
			Action:  auditActionSchemaSync,
			Actor:   actor,
			Object:  obj,
			Outcome: audit.Failed,
		})
		h.writeErr(w, r, http.StatusServiceUnavailable, "search.index_unavailable")
		return
	}

	if err := h.IndexClient.EnsureSchema(ctx, lines); err != nil {
		_ = audit.Emit(ctx, h.Audit, audit.Event{
			Action:  auditActionSchemaSync,
			Actor:   actor,
			Object:  obj,
			Outcome: audit.Failed,
		})
		h.writeErr(w, r, http.StatusServiceUnavailable, "search.index_unavailable")
		return
	}

	var reindexedDocs, queuedRetries int
	if wantReindex && h.Store != nil {
		svc := &indexing.Service{
			Store:       h.Store,
			IndexClient: h.IndexClient,
			Embedder:    h.Embedder,
			Jobs:        h.Jobs,
			RuntimeCfg:  h.RuntimeCfg,
			Clock:       h.Clock,
		}
		rep, rErr := svc.ReindexExternal(ctx, filterKinds, h.Sources)
		if rErr != nil {
			_ = audit.Emit(ctx, h.Audit, audit.Event{
				Action:  auditActionSchemaSync,
				Actor:   actor,
				Object:  obj,
				Outcome: audit.Failed,
			})
			h.writeErr(w, r, http.StatusServiceUnavailable, "search.index_unavailable")
			return
		}
		reindexedDocs = rep.ReindexedDocuments
		queuedRetries = rep.QueuedRetries
	}

	_ = audit.Emit(ctx, h.Audit, audit.Event{
		Action:  auditActionSchemaSync,
		Actor:   actor,
		Object:  obj,
		Outcome: audit.Succeeded,
	})
	h.Responder.OK(w, r, SchemaSyncResponseDTO{
		Synced:             true,
		Mode:               "external",
		SynonymRulesCount:  len(lines),
		ReindexedDocuments: reindexedDocs,
		QueuedRetries:      queuedRetries,
	})
}

func (h Handlers) adminListHotTerms(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "search.service_unavailable")
		return
	}
	limit, ok := parseLimitParam(r.URL.Query().Get("limit"), 100, 200)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_pagination")
		return
	}
	terms, err := h.Store.ListHotBoard(r.Context(), true, limit)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "search.service_unavailable")
		return
	}
	items := make([]HotTermDTO, 0, len(terms))
	var latestUpdate int64
	for i, t := range terms {
		if t.UpdatedAt > latestUpdate {
			latestUpdate = t.UpdatedAt
		}
		items = append(items, toHotTermDTO(i+1, t, true))
	}
	h.Responder.OK(w, r, HotBoardResponseDTO{
		Items:     items,
		UpdatedAt: formatTime(latestUpdate),
	})
}

func (h Handlers) adminListDocuments(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "search.service_unavailable")
		return
	}
	q := r.URL.Query()
	pg, errs := transport.ParseOffsetPage(q, defaultPageSize, maxPageSize, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_pagination", errs...)
		return
	}
	kinds, ok := parseKindsParam(q.Get("kind"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_kind")
		return
	}
	searchText := textnorm.Normalize(strings.TrimSpace(q.Get("q")))

	allDocs, err := h.Store.ListDocuments(r.Context(), api.DocumentFilter{
		Kinds: kinds,
		Limit: 2000,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "search.service_unavailable")
		return
	}

	filtered := make([]api.SearchDocument, 0, len(allDocs))
	for _, d := range allDocs {
		if searchText != "" {
			matchID := strings.Contains(strings.ToLower(d.ID), searchText)
			matchTitle := strings.Contains(d.NormalizedTitle, searchText) || strings.Contains(strings.ToLower(d.Title), searchText)
			matchBody := strings.Contains(d.NormalizedBody, searchText)
			matchCode := strings.Contains(strings.ToLower(d.ShortCode), searchText)
			if !matchID && !matchTitle && !matchBody && !matchCode {
				continue
			}
		}
		filtered = append(filtered, d)
	}

	total := int64(len(filtered))
	start := (pg.Page - 1) * pg.PageSize
	if start > len(filtered) {
		start = len(filtered)
	}
	end := min(start+pg.PageSize, len(filtered))
	pageDocs := filtered[start:end]

	items := make([]SearchAdminDocumentDTO, 0, len(pageDocs))
	for _, d := range pageDocs {
		items = append(items, SearchAdminDocumentDTO{
			DocKey:       d.DocKey,
			ID:           d.ID,
			Kind:         d.Kind,
			ShortCode:    d.ShortCode,
			Title:        d.Title,
			AuthorUID:    d.AuthorUID,
			Partition:    d.Partition,
			Tags:         slices.Clone(d.Tags),
			Views:        d.Views,
			HasEmbedding: len(d.Embedding) > 0,
			HasImageHash: d.HasPHash || d.HasDHash || d.ImageHash != "" || len(d.FeatureVector) > 0,
			PublishedAt:  formatTime(d.PublishedAt),
			UpdatedAt:    formatTime(d.UpdatedAt),
		})
	}

	h.Responder.OK(w, r, items, &transport.Meta{
		Page: &transport.PageMeta{
			Page:     pg.Page,
			PageSize: pg.PageSize,
			Total:    total,
			HasMore:  int64(end) < total,
		},
	})
}

func (h Handlers) adminReindexDocument(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	normKind, ok := api.NormalizeKind(r.PathValue("kind"))
	if !ok || normKind == api.KindAll {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_kind")
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_input")
		return
	}
	if h.Indexer == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "search.service_unavailable")
		return
	}

	ctx := r.Context()
	docKey := api.MakeDocKey(normKind, id)
	actor := audit.UUID(p.AccountID)
	obj := audit.Ref("search_document", docKey)

	var targetDoc search.Document
	found := false
	sourceRefreshed := false

	// 1. Prefer pulling authoritative live entity from registered search.sources@1.
	if h.Sources != nil {
		if src, hasSrc := h.Sources.Get(normKind); hasSrc && src.SearchLocal != nil {
			for _, qStr := range []string{id, ""} {
				items, sErr := src.SearchLocal(ctx, content.SearchFallbackQuery{Keyword: qStr, Limit: 500})
				if sErr != nil {
					continue
				}
				for _, it := range items {
					if strings.TrimSpace(it.ID) == id {
						targetDoc = indexing.SearchItemToDocument(normKind, it)
						found = true
						sourceRefreshed = true
						break
					}
				}
				if found {
					break
				}
			}
		}
	}

	// 2. Fallback to re-enriching and re-pushing existing local search-documents projection.
	if !found && h.Store != nil {
		if existing, exists, gErr := h.Store.GetDocument(ctx, normKind, id); gErr == nil && exists {
			targetDoc = indexing.ToExternalDocument(existing)
			found = true
		}
	}

	if !found {
		h.writeErr(w, r, http.StatusNotFound, "search.document_not_found")
		return
	}

	if err := h.Indexer.UpsertDocument(ctx, targetDoc); err != nil {
		_ = audit.Emit(ctx, h.Audit, audit.Event{
			Action:  auditActionDocReindex,
			Actor:   actor,
			Object:  obj,
			Outcome: audit.WriteFailure(err),
		})
		h.writeErr(w, r, http.StatusServiceUnavailable, "search.service_unavailable")
		return
	}

	h.purgeSuggestCache()
	_ = audit.Emit(ctx, h.Audit, audit.Event{
		Action:  auditActionDocReindex,
		Actor:   actor,
		Object:  obj,
		Outcome: audit.Succeeded,
	})
	h.Responder.OK(w, r, UpsertDocumentResponseDTO{
		Indexed:         true,
		SourceRefreshed: sourceRefreshed,
		DocKey:          docKey,
		Kind:            normKind,
		ID:              id,
	})
}

func (h Handlers) adminListSynonyms(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "search.service_unavailable")
		return
	}
	groups, err := h.Store.ListSynonyms(r.Context(), false)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "search.service_unavailable")
		return
	}
	out := make([]SynonymGroupDTO, 0, len(groups))
	for _, g := range groups {
		out = append(out, toSynonymGroupDTO(g))
	}
	h.Responder.OK(w, r, SynonymsResponseDTO{Groups: out})
}

func (h Handlers) adminUpdateSynonyms(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in UpdateSynonymsRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if len(in.Groups) > 500 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_input")
		return
	}
	prepared := make([]api.SynonymGroup, 0, len(in.Groups))
	for _, raw := range in.Groups {
		seen := map[string]bool{}
		cleanTerms := make([]string, 0, len(raw.Terms))
		normTerms := make([]string, 0, len(raw.Terms))
		for _, t := range raw.Terms {
			trimmed := strings.TrimSpace(t)
			nt := textnorm.Normalize(trimmed)
			if trimmed == "" || nt == "" || seen[nt] {
				continue
			}
			seen[nt] = true
			cleanTerms = append(cleanTerms, trimmed)
			normTerms = append(normTerms, nt)
		}
		if len(cleanTerms) < 2 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_input")
			return
		}
		enabled := true
		if raw.Enabled != nil {
			enabled = *raw.Enabled
		}
		prepared = append(prepared, api.SynonymGroup{
			GroupID:         strings.TrimSpace(raw.GroupID),
			Terms:           cleanTerms,
			NormalizedTerms: normTerms,
			Enabled:         enabled,
		})
	}

	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "search.service_unavailable")
		return
	}
	ctx := r.Context()
	actor := audit.UUID(p.AccountID)
	obj := audit.Ref("search_synonyms", "global")

	saved, err := h.Store.ReplaceSynonyms(ctx, prepared, h.nowMillis())
	if err != nil {
		_ = audit.Emit(ctx, h.Audit, audit.Event{
			Action:  auditActionSynonymsUpdate,
			Actor:   actor,
			Object:  obj,
			Outcome: audit.WriteFailure(err),
		})
		h.writeErr(w, r, http.StatusServiceUnavailable, "search.service_unavailable")
		return
	}

	h.purgeSuggestCache()
	_ = audit.Emit(ctx, h.Audit, audit.Event{
		Action:  auditActionSynonymsUpdate,
		Actor:   actor,
		Object:  obj,
		Outcome: audit.Succeeded,
	})

	out := make([]SynonymGroupDTO, 0, len(saved))
	for _, g := range saved {
		out = append(out, toSynonymGroupDTO(g))
	}
	h.Responder.OK(w, r, SynonymsResponseDTO{Groups: out})
}

func (h Handlers) adminUpdateHotTerms(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in UpdateHotTermsRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if len(in.Items) == 0 || len(in.Items) > 200 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_input")
		return
	}
	mutations := make([]api.HotTermMutation, 0, len(in.Items))
	for _, it := range in.Items {
		q := strings.TrimSpace(it.Query)
		norm := textnorm.Normalize(q)
		if q == "" || norm == "" {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_input")
			return
		}
		mutations = append(mutations, api.HotTermMutation{
			Query:           q,
			NormalizedQuery: norm,
			Pinned:          it.Pinned,
			PinOrder:        it.PinOrder,
			Blocked:         it.Blocked,
			Boost:           it.Boost,
			Remove:          it.Remove,
		})
	}

	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "search.service_unavailable")
		return
	}
	ctx := r.Context()
	actor := audit.UUID(p.AccountID)
	obj := audit.Ref("search_hot_term", "board")

	updated, err := h.Store.ApplyHotTermMutations(ctx, mutations, h.nowMillis())
	if err != nil {
		_ = audit.Emit(ctx, h.Audit, audit.Event{
			Action:  auditActionHotTermsUpdate,
			Actor:   actor,
			Object:  obj,
			Outcome: audit.WriteFailure(err),
		})
		h.writeErr(w, r, http.StatusServiceUnavailable, "search.service_unavailable")
		return
	}

	h.purgeHotBoardCache()
	h.purgeSuggestCache()
	_ = audit.Emit(ctx, h.Audit, audit.Event{
		Action:  auditActionHotTermsUpdate,
		Actor:   actor,
		Object:  obj,
		Outcome: audit.Succeeded,
	})

	items := make([]HotTermDTO, 0, len(updated))
	for i, t := range updated {
		items = append(items, toHotTermDTO(i+1, t, true))
	}
	h.Responder.OK(w, r, HotBoardResponseDTO{
		Items:     items,
		UpdatedAt: formatTime(h.nowMillis()),
	})
}

func (h Handlers) adminUpsertDocument(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in UpsertDocumentRequest
	if !decodeBoundedJSON(r, maxJSONImageBody, &in) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_input")
		return
	}

	normKind, ok := api.NormalizeKind(in.Kind)
	if !ok || normKind == api.KindAll {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_kind")
		return
	}
	id := strings.TrimSpace(in.ID)
	title := strings.TrimSpace(in.Title)
	if id == "" || title == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_input")
		return
	}

	extra := maps.Clone(in.Extra)
	if extra == nil {
		extra = map[string]any{}
	}
	if sc := strings.TrimSpace(in.ShortCode); sc != "" {
		extra["shortCode"] = sc
	}
	if cu := strings.TrimSpace(in.CoverURL); cu != "" {
		extra["coverUrl"] = cu
	}
	if len(in.Topics) > 0 {
		extra["topics"] = slices.Clone(in.Topics)
	}
	if b64 := strings.TrimSpace(in.ImageBase64); b64 != "" {
		extra["imageBase64"] = b64
	}
	if len(in.FeatureVector) > 0 {
		extra["featureVector"] = slices.Clone(in.FeatureVector)
	}

	doc := search.Document{
		ID:              id,
		Kind:            normKind,
		Title:           title,
		Body:            strings.TrimSpace(in.Body),
		Tags:            slices.Clone(in.Tags),
		Pinyin:          strings.TrimSpace(in.Pinyin),
		AuthorAccountID: strings.TrimSpace(in.AuthorAccountID),
		AuthorUID:       in.AuthorUID,
		Partition:       strings.ToLower(strings.TrimSpace(in.Partition)),
		SubPartition:    strings.ToLower(strings.TrimSpace(in.SubPartition)),
		HasSubtitles:    in.HasSubtitles,
		DurationSeconds: in.DurationSeconds,
		Views:           in.Views,
		DanmakuCount:    in.DanmakuCount,
		FavoriteCount:   in.FavoriteCount,
		HotScore:        in.HotScore,
		PublishedAt:     in.PublishedAt,
		Embedding:       slices.Clone(in.Embedding),
		ImageHash:       strings.TrimSpace(in.ImageHash),
		Extra:           extra,
	}

	docKey := api.MakeDocKey(normKind, id)
	ctx := r.Context()
	actor := audit.UUID(p.AccountID)
	obj := audit.Ref("search_document", docKey)

	if in.Async && h.Jobs != nil {
		svc := &indexing.Service{Jobs: h.Jobs}
		jobID, err := svc.EnqueueUpsert(ctx, doc, in.ImageBase64, in.FeatureVector)
		if err != nil {
			_ = audit.Emit(ctx, h.Audit, audit.Event{
				Action:  auditActionDocUpsert,
				Actor:   actor,
				Object:  obj,
				Outcome: audit.Failed,
			})
			h.writeErr(w, r, http.StatusServiceUnavailable, "search.service_unavailable")
			return
		}
		_ = audit.Emit(ctx, h.Audit, audit.Event{
			Action:  auditActionDocUpsert,
			Actor:   actor,
			Object:  obj,
			Outcome: audit.Succeeded,
		})
		h.Responder.OK(w, r, UpsertDocumentResponseDTO{
			Indexed: false,
			Queued:  true,
			JobID:   jobID,
			DocKey:  docKey,
			Kind:    normKind,
			ID:      id,
		})
		return
	}

	if h.Indexer == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "search.service_unavailable")
		return
	}
	if err := h.Indexer.UpsertDocument(ctx, doc); err != nil {
		_ = audit.Emit(ctx, h.Audit, audit.Event{
			Action:  auditActionDocUpsert,
			Actor:   actor,
			Object:  obj,
			Outcome: audit.WriteFailure(err),
		})
		switch {
		case errors.Is(err, api.ErrInvalidImage):
			h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_image")
		case errors.Is(err, api.ErrInvalidKind):
			h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_kind")
		case errors.Is(err, api.ErrInvalidInput):
			h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_input")
		default:
			h.writeErr(w, r, http.StatusServiceUnavailable, "search.service_unavailable")
		}
		return
	}

	h.purgeSuggestCache()
	_ = audit.Emit(ctx, h.Audit, audit.Event{
		Action:  auditActionDocUpsert,
		Actor:   actor,
		Object:  obj,
		Outcome: audit.Succeeded,
	})
	h.Responder.OK(w, r, UpsertDocumentResponseDTO{
		Indexed: true,
		DocKey:  docKey,
		Kind:    normKind,
		ID:      id,
	})
}

func (h Handlers) adminDeleteDocument(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	normKind, ok := api.NormalizeKind(r.PathValue("kind"))
	if !ok || normKind == api.KindAll {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_kind")
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "search.invalid_input")
		return
	}
	if h.Indexer == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "search.service_unavailable")
		return
	}

	ctx := r.Context()
	docKey := api.MakeDocKey(normKind, id)
	actor := audit.UUID(p.AccountID)
	obj := audit.Ref("search_document", docKey)

	if h.Store != nil {
		_, found, err := h.Store.GetDocument(ctx, normKind, id)
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "search.service_unavailable")
			return
		}
		if !found {
			h.writeErr(w, r, http.StatusNotFound, "search.document_not_found")
			return
		}
	}

	if err := h.Indexer.DeleteDocument(ctx, normKind, id); err != nil {
		_ = audit.Emit(ctx, h.Audit, audit.Event{
			Action:  auditActionDocDelete,
			Actor:   actor,
			Object:  obj,
			Outcome: audit.WriteFailure(err),
		})
		h.writeErr(w, r, http.StatusServiceUnavailable, "search.service_unavailable")
		return
	}

	h.purgeSuggestCache()
	_ = audit.Emit(ctx, h.Audit, audit.Event{
		Action:  auditActionDocDelete,
		Actor:   actor,
		Object:  obj,
		Outcome: audit.Succeeded,
	})
	h.Responder.NoContent(w, r)
}
