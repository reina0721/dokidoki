// Package indexing implements search.indexer@1 (document enrichment with CJK/T2S
// normalization, pinyin, optional embeddings, perceptual image hashes, local persistence,
// external search.index@1 sync, and async job execution).
package indexing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/infra/search"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/registry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/textnorm"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/vision"
)

const (
	ActionUpsert    = "upsert"
	ActionDelete    = "delete"
	maxEmbedRunes   = 4000
	extraImageB64   = "imageBase64"
	extraShortCode  = "shortCode"
	extraCoverURL   = "coverUrl"
	extraTopics     = "topics"
	extraFeatureVec = "featureVector"
)

// JobPayload carries one async indexing task on jobs.handlers@1 ("search.index-document").
type JobPayload struct {
	Action        string          `json:"action"`
	Kind          string          `json:"kind"`
	ID            string          `json:"id"`
	Document      search.Document `json:"document"`
	ImageBase64   string          `json:"imageBase64,omitempty"`
	FeatureVector []float32       `json:"featureVector,omitempty"`
}

// Service implements api.Indexer (search.indexer@1) and async document index job execution.
type Service struct {
	Store       api.Store
	IndexClient search.IndexClient
	Embedder    search.Embedder
	Jobs        jobs.Enqueuer
	RuntimeCfg  runtimecfg.Reader
	Clock       clock.Source
}

// UpsertDocument enriches a cross-genre document (pinyin, optional embedding, optional
// perceptual image hash), stores it locally, and syncs it to external search.index@1 when enabled.
func (s *Service) UpsertDocument(ctx context.Context, doc search.Document) error {
	return s.UpsertDocumentWithMedia(ctx, doc, "", nil)
}

// UpsertDocumentWithMedia performs document enrichment with optional raw imageBase64 and featureVector.
func (s *Service) UpsertDocumentWithMedia(ctx context.Context, doc search.Document, imageBase64 string, featureVector []float32) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	cfg := config.Load(ctx, s.RuntimeCfg)
	localDoc, enrichedDoc, err := s.EnrichDocument(ctx, doc, imageBase64, featureVector, cfg.AutoEmbedOnIndex)
	if err != nil {
		return err
	}
	if s.Store != nil {
		if err := s.Store.UpsertDocument(ctx, localDoc); err != nil {
			return err
		}
	}
	if s.IndexClient != nil && s.IndexClient.Enabled() {
		if err := s.IndexClient.Upsert(ctx, enrichedDoc); err != nil {
			if s.Jobs != nil {
				// Always persist a durable retry job when external indexing fails so local and external projections converge.
				_ = s.enqueueRetry(ctx, JobPayload{
					Action:   ActionUpsert,
					Kind:     enrichedDoc.Kind,
					ID:       enrichedDoc.ID,
					Document: enrichedDoc,
				})
				if cfg.DegradeToLocal {
					return nil
				}
			}
			if !cfg.DegradeToLocal {
				return err
			}
		}
	}
	return nil
}

// DeleteDocument removes a document from local search storage and external search.index@1 when enabled.
func (s *Service) DeleteDocument(ctx context.Context, kind, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	normKind, ok := api.NormalizeKind(kind)
	if !ok || normKind == api.KindAll {
		return api.ErrInvalidKind
	}
	cleanID := strings.TrimSpace(id)
	if cleanID == "" {
		return api.ErrInvalidInput
	}
	cfg := config.Load(ctx, s.RuntimeCfg)
	if s.Store != nil {
		if _, err := s.Store.DeleteDocument(ctx, normKind, cleanID); err != nil {
			return err
		}
	}
	if s.IndexClient != nil && s.IndexClient.Enabled() {
		if err := s.IndexClient.Delete(ctx, normKind, cleanID); err != nil {
			if s.Jobs != nil {
				_ = s.enqueueRetry(ctx, JobPayload{
					Action: ActionDelete,
					Kind:   normKind,
					ID:     cleanID,
				})
				if cfg.DegradeToLocal {
					return nil
				}
			}
			if !cfg.DegradeToLocal {
				return err
			}
		}
	}
	return nil
}

// ReindexReport summarizes one offline bulk reindex sweep across local documents and search.sources@1.
type ReindexReport struct {
	ReindexedDocuments int
	QueuedRetries      int
}

// BackfillLocal refreshes local search-documents projections from registered search.sources@1
// contributors (even when external search.index@1 is not configured).
func (s *Service) BackfillLocal(ctx context.Context, kinds []string, sources *registry.Registry) (ReindexReport, error) {
	if s.Store == nil {
		return ReindexReport{}, api.ErrUnavailable
	}
	var cleanKinds []string
	for _, raw := range kinds {
		norm, ok := api.NormalizeKind(raw)
		if !ok || norm == api.KindAll {
			continue
		}
		if !slices.Contains(cleanKinds, norm) {
			cleanKinds = append(cleanKinds, norm)
		}
	}
	var report ReindexReport
	if sources == nil {
		return report, nil
	}
	cfg := config.Load(ctx, s.RuntimeCfg)
	for _, src := range sources.ForKinds(cleanKinds) {
		if src.SearchLocal == nil {
			continue
		}
		items, err := src.SearchLocal(ctx, content.SearchFallbackQuery{Limit: 500})
		if err != nil {
			continue
		}
		for _, it := range items {
			if err := ctx.Err(); err != nil {
				return report, err
			}
			if strings.TrimSpace(it.ID) == "" || strings.TrimSpace(it.Title) == "" {
				continue
			}
			doc := SearchItemToDocument(src.Kind, it)
			localDoc, _, eErr := s.EnrichDocument(ctx, doc, "", nil, cfg.AutoEmbedOnIndex)
			if eErr != nil {
				continue
			}
			if uErr := s.Store.UpsertDocument(ctx, localDoc); uErr == nil {
				report.ReindexedDocuments++
			}
		}
	}
	return report, nil
}

// SearchItemToDocument converts one search.sources@1 fallback item into a search.Document.
func SearchItemToDocument(kind string, it content.SearchItem) search.Document {
	var extra map[string]any
	if it.ShortCode != "" {
		extra = map[string]any{extraShortCode: it.ShortCode}
	}
	if it.CoverURL != "" {
		if extra == nil {
			extra = map[string]any{}
		}
		extra[extraCoverURL] = it.CoverURL
	}
	return search.Document{
		ID:              it.ID,
		Kind:            kind,
		Title:           it.Title,
		Body:            it.Snippet,
		Tags:            it.Tags,
		AuthorAccountID: it.AuthorAccountID,
		AuthorUID:       it.AuthorUID,
		Partition:       it.Partition,
		HasSubtitles:    it.HasSubtitles,
		DurationSeconds: it.DurationSeconds,
		Views:           it.Views,
		DanmakuCount:    it.DanmakuCount,
		FavoriteCount:   it.FavoriteCount,
		PublishedAt:     it.PublishedAt,
		Extra:           extra,
	}
}

// ReindexExternal backfills unindexed domain items from search.sources@1 into local projections
// and streams cursor-paginated batches of local SearchDocuments to external search.index@1.
func (s *Service) ReindexExternal(ctx context.Context, kinds []string, sources *registry.Registry) (ReindexReport, error) {
	if s.Store == nil {
		return ReindexReport{}, api.ErrUnavailable
	}
	if s.IndexClient == nil || !s.IndexClient.Enabled() {
		return ReindexReport{}, api.ErrIndexDisabled
	}

	var cleanKinds []string
	for _, raw := range kinds {
		norm, ok := api.NormalizeKind(raw)
		if !ok || norm == api.KindAll {
			continue
		}
		if !slices.Contains(cleanKinds, norm) {
			cleanKinds = append(cleanKinds, norm)
		}
	}

	// 1. Pull candidate items from registered search.sources@1 contributors so any rows created
	// while search was offline are materialized in search-documents before external push.
	if sources != nil {
		for _, src := range sources.ForKinds(cleanKinds) {
			if src.SearchLocal == nil {
				continue
			}
			items, err := src.SearchLocal(ctx, content.SearchFallbackQuery{Limit: 500})
			if err != nil {
				continue
			}
			for _, it := range items {
				if strings.TrimSpace(it.ID) == "" || strings.TrimSpace(it.Title) == "" {
					continue
				}
				if _, exists, gErr := s.Store.GetDocument(ctx, src.Kind, it.ID); gErr == nil && exists {
					continue
				}
				var extra map[string]any
				if it.ShortCode != "" {
					extra = map[string]any{extraShortCode: it.ShortCode}
				}
				if it.CoverURL != "" {
					if extra == nil {
						extra = map[string]any{}
					}
					extra[extraCoverURL] = it.CoverURL
				}
				localDoc, _, eErr := s.EnrichDocument(ctx, search.Document{
					ID:              it.ID,
					Kind:            src.Kind,
					Title:           it.Title,
					Body:            it.Snippet,
					Tags:            it.Tags,
					AuthorAccountID: it.AuthorAccountID,
					AuthorUID:       it.AuthorUID,
					Partition:       it.Partition,
					HasSubtitles:    it.HasSubtitles,
					DurationSeconds: it.DurationSeconds,
					Views:           it.Views,
					DanmakuCount:    it.DanmakuCount,
					FavoriteCount:   it.FavoriteCount,
					PublishedAt:     it.PublishedAt,
					Extra:           extra,
				}, "", nil, false)
				if eErr == nil {
					_ = s.Store.UpsertDocument(ctx, localDoc)
				}
			}
		}
	}

	// 2. Cursor-scan local search-documents and push each projection to external search.index@1.
	const batchSize = 200
	var report ReindexReport
	cursor := ""
	for {
		if err := ctx.Err(); err != nil {
			return report, err
		}
		batch, err := s.Store.ScanDocuments(ctx, cleanKinds, cursor, batchSize)
		if err != nil {
			return report, err
		}
		if len(batch) == 0 {
			break
		}
		for _, d := range batch {
			cursor = d.DocKey
			extDoc := ToExternalDocument(d)
			if err := s.IndexClient.Upsert(ctx, extDoc); err != nil {
				if s.Jobs != nil {
					if qErr := s.enqueueRetry(ctx, JobPayload{
						Action:   ActionUpsert,
						Kind:     extDoc.Kind,
						ID:       extDoc.ID,
						Document: extDoc,
					}); qErr == nil {
						report.QueuedRetries++
						continue
					}
				}
				return report, err
			}
			report.ReindexedDocuments++
		}
		if len(batch) < batchSize {
			break
		}
	}
	return report, nil
}

// ToExternalDocument converts a persisted local SearchDocument into an external search.Document.
func ToExternalDocument(d api.SearchDocument) search.Document {
	extra := maps.Clone(d.Extra)
	if d.ShortCode != "" {
		if extra == nil {
			extra = map[string]any{}
		}
		extra[extraShortCode] = d.ShortCode
	}
	if d.CoverURL != "" {
		if extra == nil {
			extra = map[string]any{}
		}
		extra[extraCoverURL] = d.CoverURL
	}
	if len(d.Topics) > 0 {
		if extra == nil {
			extra = map[string]any{}
		}
		extra[extraTopics] = slices.Clone(d.Topics)
	}
	if len(d.FeatureVector) > 0 {
		if extra == nil {
			extra = map[string]any{}
		}
		extra[extraFeatureVec] = slices.Clone(d.FeatureVector)
	}
	return search.Document{
		ID:              d.ID,
		Kind:            d.Kind,
		Title:           d.Title,
		Body:            d.Body,
		Tags:            slices.Clone(d.Tags),
		Pinyin:          d.Pinyin,
		AuthorAccountID: d.AuthorAccountID,
		AuthorUID:       d.AuthorUID,
		Partition:       d.Partition,
		SubPartition:    d.SubPartition,
		HasSubtitles:    d.HasSubtitles,
		DurationSeconds: d.DurationSeconds,
		Views:           d.Views,
		DanmakuCount:    d.DanmakuCount,
		FavoriteCount:   d.FavoriteCount,
		HotScore:        d.HotScore,
		PublishedAt:     d.PublishedAt,
		Embedding:       slices.Clone(d.Embedding),
		ImageHash:       d.ImageHash,
		Extra:           extra,
	}
}

// EnqueueUpsert queues an asynchronous "search.index-document" upsert job.
func (s *Service) EnqueueUpsert(ctx context.Context, doc search.Document, imageBase64 string, featureVector []float32) (string, error) {
	if s.Jobs == nil {
		return "", jobs.ErrUnavailable
	}
	normKind, ok := api.NormalizeKind(doc.Kind)
	if !ok || normKind == api.KindAll {
		return "", api.ErrInvalidKind
	}
	doc.Kind = normKind
	doc.ID = strings.TrimSpace(doc.ID)
	if doc.ID == "" {
		return "", api.ErrInvalidInput
	}
	raw, err := json.Marshal(JobPayload{
		Action:        ActionUpsert,
		Kind:          doc.Kind,
		ID:            doc.ID,
		Document:      doc,
		ImageBase64:   imageBase64,
		FeatureVector: featureVector,
	})
	if err != nil {
		return "", err
	}
	id, err := s.Jobs.Enqueue(ctx, jobs.Request{
		Queue:       jobs.QueueGeneral,
		Kind:        api.JobKindIndexDocument,
		DedupeKey:   fmt.Sprintf("search-index:upsert:%s:%s", doc.Kind, doc.ID),
		Payload:     raw,
		MaxAttempts: 5,
	})
	if errors.Is(err, jobs.ErrDuplicateJob) {
		return "", nil
	}
	return id, err
}

// ProcessJob executes one queued "search.index-document" payload.
func (s *Service) ProcessJob(ctx context.Context, raw []byte) error {
	var payload JobPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return err
	}
	switch strings.ToLower(strings.TrimSpace(payload.Action)) {
	case "", ActionUpsert:
		doc := payload.Document
		if doc.Kind == "" {
			doc.Kind = payload.Kind
		}
		if doc.ID == "" {
			doc.ID = payload.ID
		}
		return s.UpsertDocumentWithMedia(ctx, doc, payload.ImageBase64, payload.FeatureVector)
	case ActionDelete:
		kind := payload.Kind
		if kind == "" {
			kind = payload.Document.Kind
		}
		id := payload.ID
		if id == "" {
			id = payload.Document.ID
		}
		return s.DeleteDocument(ctx, kind, id)
	default:
		return api.ErrInvalidInput
	}
}

// EnrichDocument computes normalized text fields, CJK pinyin, optional embedding vector,
// and optional perceptual pHash/dHash fingerprints for a document.
func (s *Service) EnrichDocument(
	ctx context.Context,
	doc search.Document,
	imageBase64 string,
	featureVector []float32,
	autoEmbed bool,
) (api.SearchDocument, search.Document, error) {
	normKind, ok := api.NormalizeKind(doc.Kind)
	if !ok || normKind == api.KindAll {
		return api.SearchDocument{}, search.Document{}, api.ErrInvalidKind
	}
	cleanID := strings.TrimSpace(doc.ID)
	if cleanID == "" {
		return api.SearchDocument{}, search.Document{}, api.ErrInvalidInput
	}
	doc.Kind = normKind
	doc.ID = cleanID
	doc.Title = strings.TrimSpace(doc.Title)
	doc.Body = strings.TrimSpace(doc.Body)
	doc.Partition = strings.ToLower(strings.TrimSpace(doc.Partition))
	doc.SubPartition = strings.ToLower(strings.TrimSpace(doc.SubPartition))
	doc.Tags = cleanStrings(doc.Tags)

	now := clock.Now(s.Clock).UTC().UnixMilli()
	if doc.PublishedAt <= 0 {
		doc.PublishedAt = now
	}

	var extra map[string]any
	if len(doc.Extra) > 0 {
		extra = maps.Clone(doc.Extra)
	}
	var shortCode, coverURL string
	var topics []string
	if extra != nil {
		if v, ok := extra[extraShortCode].(string); ok {
			shortCode = strings.TrimSpace(v)
		}
		if v, ok := extra[extraCoverURL].(string); ok {
			coverURL = strings.TrimSpace(v)
		}
		if imageBase64 == "" {
			if v, ok := extra[extraImageB64].(string); ok && strings.TrimSpace(v) != "" {
				imageBase64 = v
			}
		}
		delete(extra, extraImageB64)
		topics = extractStringSlice(extra[extraTopics])
		if len(featureVector) == 0 {
			featureVector = extractFloat32Slice(extra[extraFeatureVec])
		}
	}
	doc.Extra = extra

	if strings.TrimSpace(doc.Pinyin) == "" {
		doc.Pinyin = textnorm.BuildPinyin(doc.Title, doc.Tags)
	}

	var pHash, dHash uint64
	var hasP, hasD bool
	if strings.TrimSpace(imageBase64) != "" {
		hashes, err := vision.ComputeHashesFromBase64(imageBase64)
		if err != nil {
			return api.SearchDocument{}, search.Document{}, fmt.Errorf("%w: %v", api.ErrInvalidImage, err)
		}
		pHash, hasP = hashes.PHash, true
		dHash, hasD = hashes.DHash, true
		doc.ImageHash = hashes.Combined
	} else if strings.TrimSpace(doc.ImageHash) != "" {
		p, hp, d, hd, err := vision.ParseImageHash(doc.ImageHash)
		if err == nil {
			pHash, hasP, dHash, hasD = p, hp, d, hd
			doc.ImageHash = vision.FormatCombinedHash(p, hp, d, hd)
		}
	}

	if len(doc.Embedding) == 0 && autoEmbed && s.Embedder != nil {
		embedText := buildEmbedInput(doc.Title, doc.Body, doc.Tags)
		if embedText != "" {
			if vecs, err := s.Embedder.Embed(ctx, []string{embedText}); err == nil && len(vecs) > 0 && len(vecs[0]) > 0 {
				doc.Embedding = slices.Clone(vecs[0])
			}
		}
	}

	localDoc := api.SearchDocument{
		DocKey:          api.MakeDocKey(doc.Kind, doc.ID),
		ID:              doc.ID,
		Kind:            doc.Kind,
		ShortCode:       shortCode,
		Title:           doc.Title,
		NormalizedTitle: textnorm.Normalize(doc.Title),
		Body:            doc.Body,
		NormalizedBody:  textnorm.Normalize(doc.Body),
		Tags:            slices.Clone(doc.Tags),
		Topics:          cleanStrings(topics),
		Pinyin:          doc.Pinyin,
		CoverURL:        coverURL,
		AuthorAccountID: strings.TrimSpace(doc.AuthorAccountID),
		AuthorUID:       doc.AuthorUID,
		Partition:       doc.Partition,
		SubPartition:    doc.SubPartition,
		HasSubtitles:    doc.HasSubtitles,
		DurationSeconds: doc.DurationSeconds,
		Views:           doc.Views,
		DanmakuCount:    doc.DanmakuCount,
		FavoriteCount:   doc.FavoriteCount,
		HotScore:        doc.HotScore,
		PublishedAt:     doc.PublishedAt,
		UpdatedAt:       now,
		Embedding:       slices.Clone(doc.Embedding),
		ImageHash:       doc.ImageHash,
		PHash:           pHash,
		HasPHash:        hasP,
		DHash:           dHash,
		HasDHash:        hasD,
		FeatureVector:   slices.Clone(featureVector),
		Extra:           maps.Clone(doc.Extra),
	}
	return localDoc, doc, nil
}

func (s *Service) enqueueRetry(ctx context.Context, payload JobPayload) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = s.Jobs.Enqueue(ctx, jobs.Request{
		Queue:       jobs.QueueGeneral,
		Kind:        api.JobKindIndexDocument,
		DedupeKey:   fmt.Sprintf("search-index:%s:%s:%s", payload.Action, payload.Kind, payload.ID),
		Payload:     raw,
		MaxAttempts: 5,
	})
	if errors.Is(err, jobs.ErrDuplicateJob) {
		return nil
	}
	return err
}

func buildEmbedInput(title, body string, tags []string) string {
	parts := make([]string, 0, 3)
	if title != "" {
		parts = append(parts, title)
	}
	if body != "" {
		parts = append(parts, body)
	}
	if len(tags) > 0 {
		parts = append(parts, strings.Join(tags, " "))
	}
	combined := strings.TrimSpace(strings.Join(parts, "\n"))
	if utf8.RuneCountInString(combined) > maxEmbedRunes {
		combined = string([]rune(combined)[:maxEmbedRunes])
	}
	return combined
}

func cleanStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, v := range in {
		clean := strings.TrimSpace(v)
		if clean == "" {
			continue
		}
		key := strings.ToLower(clean)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, clean)
	}
	return out
}

func extractStringSlice(raw any) []string {
	switch v := raw.(type) {
	case []string:
		return cleanStrings(v)
	case []any:
		out := make([]string, 0, len(v))
		for _, elem := range v {
			if s, ok := elem.(string); ok {
				out = append(out, s)
			}
		}
		return cleanStrings(out)
	default:
		return nil
	}
}

func extractFloat32Slice(raw any) []float32 {
	switch v := raw.(type) {
	case []float32:
		return slices.Clone(v)
	case []float64:
		out := make([]float32, len(v))
		for i, f := range v {
			out[i] = float32(f)
		}
		return out
	case []any:
		out := make([]float32, 0, len(v))
		for _, elem := range v {
			switch f := elem.(type) {
			case float64:
				out = append(out, float32(f))
			case float32:
				out = append(out, f)
			case int:
				out = append(out, float32(f))
			}
		}
		return out
	default:
		return nil
	}
}
