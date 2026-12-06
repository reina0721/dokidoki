package visibility

import (
	"context"
	"strings"
	"time"

	"github.com/dlclark/regexp2/v2"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/rules"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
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
func CompiledForAccount(ctx context.Context, db *mongo.Database, accountID string, observer telemetry.Observer) (api.CachedPolicy, error) {
	if accountID == "" {
		return api.CachedPolicy{}, nil
	}
	var active rules.Stored
	outcome := "unknown"
	if observer != nil {
		start := time.Now()
		defer func() { telemetry.RecordWork(ctx, observer, "stored_regex", outcome, time.Since(start)) }()
	}
	projection := bson.M{"_id": 0, "type": 1, "value": 1}
	cur, err := db.Collection("blocklists").Find(ctx, bson.M{"operatorUUID": accountID}, options.Find().SetProjection(projection))
	if err != nil {
		return api.CachedPolicy{}, err
	}
	defer cur.Close(ctx)
	for cur.Next(ctx) {
		var row struct {
			Type  rules.BlockKind `bson:"type"`
			Value *string         `bson:"value"`
		}
		if err := cur.Decode(&row); err != nil {
			return api.CachedPolicy{}, err
		}
		if err := active.Add(row.Type, row.Value); err != nil {
			return api.CachedPolicy{}, err
		}
	}
	if err := cur.Err(); err != nil {
		return api.CachedPolicy{}, err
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
func FactsForAccount(ctx context.Context, db *mongo.Database, accountID string, observer telemetry.Observer) (api.RuleSet, error) {
	compiled, err := CompiledForAccount(ctx, db, accountID, observer)
	if err != nil {
		return api.RuleSet{}, err
	}
	return compiled.Rules, nil
}
