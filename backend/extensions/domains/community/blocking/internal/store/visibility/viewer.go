package visibility

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/dlclark/regexp2/v2"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/rules"
)

const regexMatchTimeout = 5 * time.Millisecond

// CompileTextMatcher compiles lowercased keywords and ECMAScript regex rules
// with a bounded per-match timeout. Returns nil when no text rules exist.
func CompileTextMatcher(rawKeywords []string, expressions []*string) func(string) bool {
	keywords := make([]string, 0, len(rawKeywords))
	for _, kw := range rawKeywords {
		if t := strings.ToLower(strings.TrimSpace(kw)); t != "" {
			keywords = append(keywords, t)
		}
	}
	regexes := make([]*regexp2.Regexp, 0, len(expressions))
	for _, expr := range expressions {
		if expr == nil {
			continue
		}
		trimmed := strings.TrimSpace(*expr)
		if trimmed == "" {
			continue
		}
		re, err := regexp2.Compile(trimmed, regexp2.ECMAScript)
		if err != nil {
			continue
		}
		re.MatchTimeout = regexMatchTimeout
		regexes = append(regexes, re)
	}
	if len(keywords) == 0 && len(regexes) == 0 {
		return nil
	}
	return func(text string) bool {
		if text == "" {
			return false
		}
		if len(keywords) > 0 {
			lower := strings.ToLower(text)
			for _, kw := range keywords {
				if strings.Contains(lower, kw) {
					return true
				}
			}
		}
		for _, re := range regexes {
			matched, err := re.MatchString(text)
			if err == nil && matched {
				return true
			}
		}
		return false
	}
}

// CompiledForAccount loads active block rules for a verified accountID and
// compiles its keyword and regex matcher once per cache fill.
func CompiledForAccount(ctx context.Context, ds datastore.Store, accountID string, observer telemetry.Observer) (api.CachedPolicy, error) {
	if accountID == "" {
		return api.CachedPolicy{}, nil
	}
	if ds == nil {
		return api.CachedPolicy{}, errors.New("blocking datastore unavailable")
	}
	var active rules.Stored
	outcome := "unknown"
	if observer != nil {
		start := time.Now()
		defer func() { telemetry.RecordWork(ctx, observer, "stored_regex", outcome, time.Since(start)) }()
	}
	type ruleRow struct {
		Type  rules.BlockKind `store:"type"`
		Value *string         `store:"value"`
	}
	var rows []ruleRow
	if err := ds.Collection("blocklists").Find(
		ctx,
		datastore.Eq("operatorUUID", accountID),
		datastore.FindOptions{Projection: []string{"type", "value"}},
		&rows,
	); err != nil {
		return api.CachedPolicy{}, err
	}
	for _, row := range rows {
		if err := active.Add(row.Type, row.Value); err != nil {
			return api.CachedPolicy{}, err
		}
	}
	if observer != nil {
		outcome = active.RegexWork()
	}
	facts := active.Facts(accountID)
	return api.CachedPolicy{
		Rules:     facts,
		MatchText: CompileTextMatcher(active.RawKeywords(), facts.Expressions),
	}, nil
}

// FactsForAccount loads active block rules directly for a verified accountID.
func FactsForAccount(ctx context.Context, ds datastore.Store, accountID string, observer telemetry.Observer) (api.RuleSet, error) {
	compiled, err := CompiledForAccount(ctx, ds, accountID, observer)
	if err != nil {
		return api.RuleSet{}, err
	}
	return compiled.Rules, nil
}
