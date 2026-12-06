package engine

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"unicode"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/contentfilter"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation/api"
	"golang.org/x/text/unicode/norm"
)

const (
	maxSensitiveWordRunes = 128
	maxImportWordsBatch   = 500
)

// ListSensitiveWords returns a filtered page of configured sensitive word rules.
func (s *Service) ListSensitiveWords(ctx context.Context, q api.SensitiveWordQuery) ([]api.SensitiveWord, int64, error) {
	if s.store == nil {
		return nil, 0, api.ErrStorageUnavailable
	}
	q.Tier = strings.ToLower(strings.TrimSpace(q.Tier))
	if q.Tier != "" && !api.ValidTier(q.Tier) {
		return nil, 0, api.ErrInvalidInput
	}
	q.Category = strings.TrimSpace(q.Category)
	q.Keyword = strings.TrimSpace(q.Keyword)
	return s.store.ListSensitiveWords(ctx, q)
}

// AddSensitiveWord persists a new tiered sensitive word rule and hot-reloads contentfilter.
func (s *Service) AddSensitiveWord(ctx context.Context, in api.SensitiveWordInput) (api.SensitiveWord, error) {
	if s.store == nil {
		return api.SensitiveWord{}, api.ErrStorageUnavailable
	}
	normIn, ok := normalizeSensitiveWordInput(in, s.nowMillis(in.Now))
	if !ok {
		return api.SensitiveWord{}, api.ErrInvalidInput
	}
	saved, err := s.store.CreateSensitiveWord(ctx, normIn)
	if err != nil {
		s.emitAudit(ctx, auditWordCreate, normIn.ActorID, audit.Ref("sensitive_word", normIn.Word), audit.WriteFailure(err))
		return api.SensitiveWord{}, err
	}
	s.hotReloadAndBroadcast(ctx, normIn.Now)
	s.emitAudit(ctx, auditWordCreate, normIn.ActorID, audit.Ref("sensitive_word", saved.WordID), audit.Succeeded)
	return saved, nil
}

// ImportSensitiveWords bulk-upserts sensitive word rules and triggers a single atomic hot-reload.
func (s *Service) ImportSensitiveWords(ctx context.Context, items []api.SensitiveWordInput) (int, int, error) {
	if s.store == nil {
		return 0, 0, api.ErrStorageUnavailable
	}
	if len(items) == 0 {
		return 0, 0, api.ErrInvalidInput
	}
	if len(items) > maxImportWordsBatch {
		return 0, 0, api.ErrLimitExceeded
	}
	now := s.nowMillis(items[0].Now)
	actorID := strings.TrimSpace(items[0].ActorID)
	normalized := make([]api.SensitiveWordInput, 0, len(items))
	for _, it := range items {
		if it.ActorID == "" {
			it.ActorID = actorID
		}
		if it.Now <= 0 {
			it.Now = now
		}
		n, ok := normalizeSensitiveWordInput(it, now)
		if !ok {
			return 0, 0, api.ErrInvalidInput
		}
		normalized = append(normalized, n)
	}
	created, updated, err := s.store.BulkUpsertSensitiveWords(ctx, normalized)
	if err != nil {
		s.emitAudit(ctx, auditWordImport, actorID, audit.Ref("sensitive_word_batch", "import"), audit.WriteFailure(err))
		return 0, 0, err
	}
	s.hotReloadAndBroadcast(ctx, now)
	s.emitAudit(ctx, auditWordImport, actorID, audit.Ref("sensitive_word_batch", "import"), audit.Succeeded)
	return created, updated, nil
}

// UpdateSensitiveWord updates an existing sensitive word rule and hot-reloads contentfilter.
func (s *Service) UpdateSensitiveWord(ctx context.Context, wordID string, patch api.SensitiveWordPatch) (api.SensitiveWord, error) {
	if s.store == nil {
		return api.SensitiveWord{}, api.ErrStorageUnavailable
	}
	wordID = strings.TrimSpace(wordID)
	if wordID == "" {
		return api.SensitiveWord{}, api.ErrInvalidInput
	}
	if patch.Word != nil {
		w := strings.TrimSpace(*patch.Word)
		if w == "" || len([]rune(w)) > maxSensitiveWordRunes {
			return api.SensitiveWord{}, api.ErrInvalidInput
		}
		patch.Word = &w
	}
	if patch.Tier != nil {
		t := strings.ToLower(strings.TrimSpace(*patch.Tier))
		if !api.ValidTier(t) {
			return api.SensitiveWord{}, api.ErrInvalidInput
		}
		patch.Tier = &t
	}
	if patch.Category != nil {
		c := strings.TrimSpace(*patch.Category)
		patch.Category = &c
	}
	if patch.Replacement != nil {
		r := strings.TrimSpace(*patch.Replacement)
		patch.Replacement = &r
	}
	patch.Now = s.nowMillis(patch.Now)

	updated, err := s.store.UpdateSensitiveWord(ctx, wordID, patch)
	if err != nil {
		s.emitAudit(ctx, auditWordUpdate, patch.ActorID, audit.Ref("sensitive_word", wordID), audit.WriteFailure(err))
		return api.SensitiveWord{}, err
	}
	s.hotReloadAndBroadcast(ctx, patch.Now)
	s.emitAudit(ctx, auditWordUpdate, patch.ActorID, audit.Ref("sensitive_word", updated.WordID), audit.Succeeded)
	return updated, nil
}

// DeleteSensitiveWord removes a sensitive word rule and hot-reloads contentfilter.
func (s *Service) DeleteSensitiveWord(ctx context.Context, wordID, actorID string) error {
	if s.store == nil {
		return api.ErrStorageUnavailable
	}
	wordID = strings.TrimSpace(wordID)
	if wordID == "" {
		return api.ErrInvalidInput
	}
	if err := s.store.DeleteSensitiveWord(ctx, wordID); err != nil {
		s.emitAudit(ctx, auditWordDelete, actorID, audit.Ref("sensitive_word", wordID), audit.WriteFailure(err))
		return err
	}
	s.hotReloadAndBroadcast(ctx, s.nowMillis(0))
	s.emitAudit(ctx, auditWordDelete, actorID, audit.Ref("sensitive_word", wordID), audit.Succeeded)
	return nil
}

// ReloadSensitiveWords loads all active sensitive word rules from storage and atomically
// hot-swaps them into platform/contentfilter's contentfilter.reloader@1.
func (s *Service) ReloadSensitiveWords(ctx context.Context) error {
	if s.reloader == nil || s.store == nil {
		return nil
	}
	words, err := s.store.ListAllEnabledSensitiveWords(ctx)
	if err != nil {
		return err
	}
	rules := make([]contentfilter.Rule, 0, len(words))
	for _, w := range words {
		if !w.Enabled || !api.ValidTier(w.Tier) || strings.TrimSpace(w.Word) == "" {
			continue
		}
		rules = append(rules, contentfilter.Rule{
			ID:          w.WordID,
			Word:        w.Word,
			Action:      contentfilter.Action(w.Tier),
			Category:    w.Category,
			Replacement: w.Replacement,
		})
	}
	s.reloader.Reload(rules)
	return nil
}

// DryRunSensitiveWords evaluates sample text against the live contentfilter checker
// (or active stored rules when no checker is wired) and returns variant normalization,
// matched words, categories, sanitized output, and effective highest tier.
func (s *Service) DryRunSensitiveWords(ctx context.Context, text string) (api.SensitiveWordDryRun, error) {
	normalized := NormalizeVariantText(text)
	if s.checker != nil {
		dec := s.checker.Check(ctx, text)
		effective := string(dec.Action)
		if effective == "" {
			effective = string(contentfilter.ActionAllow)
		}
		return api.SensitiveWordDryRun{
			Original:      text,
			Normalized:    normalized,
			EffectiveTier: effective,
			Sanitized:     dec.Sanitized,
			MatchedWords:  ensureStringSlice(dec.MatchedWords),
			Categories:    ensureStringSlice(dec.Categories),
		}, nil
	}

	// Standalone fallback when platform/contentfilter checker is not wired.
	if s.store == nil {
		return api.SensitiveWordDryRun{
			Original:      text,
			Normalized:    normalized,
			EffectiveTier: string(contentfilter.ActionAllow),
			Sanitized:     text,
			MatchedWords:  []string{},
			Categories:    []string{},
		}, nil
	}
	words, err := s.store.ListAllEnabledSensitiveWords(ctx)
	if err != nil {
		return api.SensitiveWordDryRun{}, err
	}
	highest := contentfilter.ActionAllow
	sanitized := text
	var matched []string
	var categories []string
	for _, w := range words {
		pat := NormalizeVariantText(w.Word)
		if pat == "" || !strings.Contains(normalized, pat) {
			continue
		}
		act := contentfilter.Action(w.Tier)
		if act.Severity() > highest.Severity() {
			highest = act
		}
		if !slices.Contains(matched, w.Word) {
			matched = append(matched, w.Word)
		}
		if w.Category != "" && !slices.Contains(categories, w.Category) {
			categories = append(categories, w.Category)
		}
		if act == contentfilter.ActionMask {
			repl := w.Replacement
			if repl == "" {
				repl = "***"
			}
			sanitized = strings.ReplaceAll(sanitized, w.Word, repl)
		}
	}
	return api.SensitiveWordDryRun{
		Original:      text,
		Normalized:    normalized,
		EffectiveTier: string(highest),
		Sanitized:     sanitized,
		MatchedWords:  ensureStringSlice(matched),
		Categories:    ensureStringSlice(categories),
	}, nil
}

func (s *Service) hotReloadAndBroadcast(ctx context.Context, now int64) {
	if err := s.ReloadSensitiveWords(ctx); err != nil && s.logger != nil {
		s.logger.Warn("moderation local sensitive word reload failed", "error", err)
	}
	if s.broker != nil {
		payload, err := json.Marshal(map[string]any{
			"event":     "sensitive_words.reload",
			"timestamp": now,
		})
		if err == nil {
			if pubErr := s.broker.Publish(ctx, sensitiveWordsReloadChannel, payload); pubErr != nil && s.logger != nil {
				s.logger.Warn("moderation sensitive word reload broadcast failed", "error", pubErr)
			}
		}
	}
}

func normalizeSensitiveWordInput(in api.SensitiveWordInput, now int64) (api.SensitiveWordInput, bool) {
	word := strings.TrimSpace(in.Word)
	tier := strings.ToLower(strings.TrimSpace(in.Tier))
	if word == "" || len([]rune(word)) > maxSensitiveWordRunes || !api.ValidTier(tier) {
		return api.SensitiveWordInput{}, false
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	repl := strings.TrimSpace(in.Replacement)
	if tier == api.TierMask && repl == "" {
		repl = "***"
	}
	return api.SensitiveWordInput{
		Word:        word,
		Tier:        tier,
		Category:    strings.TrimSpace(in.Category),
		Replacement: repl,
		Enabled:     &enabled,
		ActorID:     strings.TrimSpace(in.ActorID),
		Now:         now,
	}, true
}

// NormalizeVariantText strips whitespace, punctuation, symbols, and format/control runes
// after NFKC compatibility decomposition and case-folding for dry-run inspection.
func NormalizeVariantText(text string) string {
	if text == "" {
		return ""
	}
	folded := strings.ToLower(norm.NFKC.String(text))
	var b strings.Builder
	b.Grow(len(folded))
	for _, r := range folded {
		if unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r) || unicode.IsControl(r) || unicode.In(r, unicode.Cf) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func ensureStringSlice(in []string) []string {
	if len(in) == 0 {
		return []string{}
	}
	return in
}
