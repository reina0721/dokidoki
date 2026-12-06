package store

import (
	"context"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/api"
)

const (
	RuntimeNamespace                 = "relationships"
	DefaultMaxFollowing              = 2000
	DefaultMaxSpecialFollowing       = 100
	DefaultMaxWhisperFollowing       = 200
	DefaultPeerRecommendCacheSeconds = 300
	DefaultPeerRecommendLimit        = 20
	MaxPeerRecommendCandidates       = 50
	MaxPeerRecommendSampleFollowers  = 3
)

// RuntimePolicy holds live console-configurable limits for namespace "relationships".
// Exported field names match the camelCase runtimecfg schema keys case-insensitively
// without embedding wire serialization tags outside internal/http.
type RuntimePolicy struct {
	MaxFollowing              int
	MaxSpecialFollowing       int
	MaxWhisperFollowing       int
	PeerRecommendCacheSeconds int
	PeerRecommendLimit        int
}

func DefaultRuntimePolicy(staticMaxFollowing int) RuntimePolicy {
	maxFollow := staticMaxFollowing
	if maxFollow <= 0 {
		maxFollow = DefaultMaxFollowing
	}
	return RuntimePolicy{
		MaxFollowing:              maxFollow,
		MaxSpecialFollowing:       DefaultMaxSpecialFollowing,
		MaxWhisperFollowing:       DefaultMaxWhisperFollowing,
		PeerRecommendCacheSeconds: DefaultPeerRecommendCacheSeconds,
		PeerRecommendLimit:        DefaultPeerRecommendLimit,
	}
}

func normalizeRuntimePolicy(p RuntimePolicy, fallbackMaxFollowing int) RuntimePolicy {
	def := DefaultRuntimePolicy(fallbackMaxFollowing)
	if p.MaxFollowing < 1 || p.MaxFollowing > 100000 {
		p.MaxFollowing = def.MaxFollowing
	}
	if p.MaxSpecialFollowing < 1 || p.MaxSpecialFollowing > 5000 {
		p.MaxSpecialFollowing = def.MaxSpecialFollowing
	}
	if p.MaxWhisperFollowing < 1 || p.MaxWhisperFollowing > 5000 {
		p.MaxWhisperFollowing = def.MaxWhisperFollowing
	}
	if p.PeerRecommendCacheSeconds < 0 || p.PeerRecommendCacheSeconds > 3600 {
		p.PeerRecommendCacheSeconds = def.PeerRecommendCacheSeconds
	}
	if p.PeerRecommendLimit < 1 || p.PeerRecommendLimit > MaxPeerRecommendCandidates {
		p.PeerRecommendLimit = def.PeerRecommendLimit
	}
	return p
}

// LoadRuntimePolicy overlays persisted runtimecfg overrides onto defaults.
func LoadRuntimePolicy(ctx context.Context, reader runtimecfg.Reader, staticMaxFollowing int) RuntimePolicy {
	def := DefaultRuntimePolicy(staticMaxFollowing)
	if reader == nil {
		return def
	}
	loaded, _, err := runtimecfg.Load(ctx, reader, RuntimeNamespace, def)
	if err != nil {
		return def
	}
	return normalizeRuntimePolicy(loaded, staticMaxFollowing)
}

// SchemaSpec declares the runtimecfg.schemas@1 specification for namespace "relationships".
func SchemaSpec() runtimecfg.SchemaSpec {
	minOne := 1.0
	minZero := 0.0
	maxFollow := 100000.0
	maxTier := 5000.0
	maxCacheSec := 3600.0
	maxRecLimit := float64(MaxPeerRecommendCandidates)
	return runtimecfg.SchemaSpec{
		Namespace: RuntimeNamespace,
		Owner:     "domains.relationships",
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "maxFollowing",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMaxFollowing,
				Min:            &minOne,
				Max:            &maxFollow,
				HotReload:      true,
				DescriptionKey: "relationships.cfg.max_following",
			},
			{
				Key:            "maxSpecialFollowing",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMaxSpecialFollowing,
				Min:            &minOne,
				Max:            &maxTier,
				HotReload:      true,
				DescriptionKey: "relationships.cfg.max_special_following",
			},
			{
				Key:            "maxWhisperFollowing",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMaxWhisperFollowing,
				Min:            &minOne,
				Max:            &maxTier,
				HotReload:      true,
				DescriptionKey: "relationships.cfg.max_whisper_following",
			},
			{
				Key:            "peerRecommendCacheSeconds",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultPeerRecommendCacheSeconds,
				Min:            &minZero,
				Max:            &maxCacheSec,
				HotReload:      true,
				DescriptionKey: "relationships.cfg.peer_recommend_cache_seconds",
			},
			{
				Key:            "peerRecommendLimit",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultPeerRecommendLimit,
				Min:            &minOne,
				Max:            &maxRecLimit,
				HotReload:      true,
				DescriptionKey: "relationships.cfg.peer_recommend_limit",
			},
		},
	}
}

// ValidateRelationType checks whether raw is one of the canonical follow relation types.
func ValidateRelationType(raw string) (string, bool) {
	switch strings.TrimSpace(raw) {
	case api.RelationNormal:
		return api.RelationNormal, true
	case api.RelationSpecial:
		return api.RelationSpecial, true
	case api.RelationWhisper:
		return api.RelationWhisper, true
	default:
		return "", false
	}
}

// NormalizeRelationType resolves canonical relationType with backward compatibility
// for legacy documents that only populate followingType or omit both fields.
func NormalizeRelationType(relationType, followingType string) string {
	if v, ok := ValidateRelationType(relationType); ok {
		return v
	}
	if v, ok := ValidateRelationType(followingType); ok {
		return v
	}
	return api.RelationNormal
}

// NormalizeAlias trims and validates a private follow alias (1..30 runes, no control chars).
func NormalizeAlias(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	n := utf8.RuneCountInString(trimmed)
	if n == 0 || n > api.MaxAliasRunes {
		return "", api.ErrInvalidAlias
	}
	for _, r := range trimmed {
		if unicode.IsControl(r) {
			return "", api.ErrInvalidAlias
		}
	}
	return trimmed, nil
}

// PeerCandidateRaw represents one 2-hop candidate and the distinct viewer-followed seeds pointing to it.
type PeerCandidateRaw struct {
	AccountID string
	SeedIDs   []string
}

// ScoredPeerCandidate holds the deterministic ranking output for a 2-hop peer candidate.
type ScoredPeerCandidate struct {
	AccountID       string
	Score           float64
	CoFollowCount   int
	MutualCount     int
	SpecialCount    int
	SampleSeedIDs   []string
}

// RankPeerCandidates scores and deterministically ranks 2-hop co-follow candidates
// by co-follow overlap score + mutual friend count + special follow weight.
func RankPeerCandidates(
	seedCount int,
	mutualSeeds map[string]bool,
	specialSeeds map[string]bool,
	raw []PeerCandidateRaw,
	maxCandidates int,
) []ScoredPeerCandidate {
	if seedCount <= 0 || len(raw) == 0 {
		return nil
	}
	if maxCandidates <= 0 || maxCandidates > MaxPeerRecommendCandidates {
		maxCandidates = MaxPeerRecommendCandidates
	}
	scored := make([]ScoredPeerCandidate, 0, len(raw))
	for _, item := range raw {
		if item.AccountID == "" || len(item.SeedIDs) == 0 {
			continue
		}
		seen := make(map[string]struct{}, len(item.SeedIDs))
		uniqueSeeds := make([]string, 0, len(item.SeedIDs))
		mutualCount := 0
		specialCount := 0
		for _, sid := range item.SeedIDs {
			if sid == "" {
				continue
			}
			if _, dup := seen[sid]; dup {
				continue
			}
			seen[sid] = struct{}{}
			uniqueSeeds = append(uniqueSeeds, sid)
			if mutualSeeds[sid] {
				mutualCount++
			}
			if specialSeeds[sid] {
				specialCount++
			}
		}
		coFollow := len(uniqueSeeds)
		if coFollow == 0 {
			continue
		}
		// Order sample seeds: mutual friends first, then special follows, then lexical ID.
		slices.SortFunc(uniqueSeeds, func(a, b string) int {
			am, bm := mutualSeeds[a], mutualSeeds[b]
			if am != bm {
				if am {
					return -1
				}
				return 1
			}
			as, bs := specialSeeds[a], specialSeeds[b]
			if as != bs {
				if as {
					return -1
				}
				return 1
			}
			return strings.Compare(a, b)
		})
		sample := uniqueSeeds
		if len(sample) > MaxPeerRecommendSampleFollowers {
			sample = sample[:MaxPeerRecommendSampleFollowers]
		}
		overlap := float64(coFollow) / float64(seedCount)
		score := float64(coFollow) + 1.5*float64(mutualCount) + 0.5*float64(specialCount) + overlap
		scored = append(scored, ScoredPeerCandidate{
			AccountID:     item.AccountID,
			Score:         score,
			CoFollowCount: coFollow,
			MutualCount:   mutualCount,
			SpecialCount:  specialCount,
			SampleSeedIDs: sample,
		})
	}
	slices.SortFunc(scored, func(a, b ScoredPeerCandidate) int {
		if a.Score != b.Score {
			if a.Score > b.Score {
				return -1
			}
			return 1
		}
		if a.MutualCount != b.MutualCount {
			if a.MutualCount > b.MutualCount {
				return -1
			}
			return 1
		}
		if a.CoFollowCount != b.CoFollowCount {
			if a.CoFollowCount > b.CoFollowCount {
				return -1
			}
			return 1
		}
		return strings.Compare(a.AccountID, b.AccountID)
	})
	if len(scored) > maxCandidates {
		scored = scored[:maxCandidates]
	}
	return scored
}
