// Package captcha implements the adaptive risk-triggered human-verification guard
// contributed to sessionguard.captcha-guard@1 and shared with HTTP challenge/verify routes.
package captcha

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"math"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	captchacontract "github.com/reina0721/dokidoki/backend/contracts/infra/captcha"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/internal/signal"
)

const (
	velocityCacheName  = "riskcontrol-velocity"
	receiptCacheName   = "riskcontrol-receipts"
	challengeCacheName = "riskcontrol-challenges"

	defaultCacheMaxEntries = 8192
	maxTimestampsPerKey    = 256
	passTicketPrefix       = "rkpt_"
)

// ErrCaptchaUnavailable reports that no human-verification provider is configured or reachable.
var ErrCaptchaUnavailable = api.ErrCaptchaUnavailable

// QuarantineChecker is the narrow read port needed by the captcha guard to elevate risk for quarantined actors.
type QuarantineChecker interface {
	IsAnyActorQuarantined(ctx context.Context, actorKeys []string, nowMillis int64) (bool, error)
}

// Options configures a GuardEngine instance.
type Options struct {
	Verifier   captchacontract.Verifier
	RuntimeCfg runtimecfg.Reader
	HotCache   hotcache.Factory
	Clock      clock.Source
	Random     io.Reader
	Quarantine QuarantineChecker
}

type velocityBucket struct {
	timestamps []int64
}

type challengeRecord struct {
	action     string
	remotePeer string
	accountID  string
	expiresAt  int64
}

type receiptRecord struct {
	action     string
	remotePeer string
	accountID  string
	provider   string
	score      float64
	expiresAt  int64
}

type fallbackEntry struct {
	value     any
	expiresAt int64
	touchedAt int64
}

type boundedStore struct {
	ns         hotcache.Namespace
	mu         sync.Mutex
	maxEntries int
	fallback   map[string]fallbackEntry
}

func newBoundedStore(factory hotcache.Factory, name string, maxEntries int, defaultTTL time.Duration) (*boundedStore, error) {
	if maxEntries <= 0 {
		maxEntries = defaultCacheMaxEntries
	}
	bs := &boundedStore{maxEntries: maxEntries}
	if factory != nil {
		ns, err := factory.Namespace(hotcache.Spec{
			Name:       name,
			MaxEntries: maxEntries,
			DefaultTTL: defaultTTL,
		})
		if err != nil {
			return nil, err
		}
		bs.ns = ns
		return bs, nil
	}
	bs.fallback = make(map[string]fallbackEntry)
	return bs, nil
}

func (b *boundedStore) get(ctx context.Context, key string, nowMillis int64) (any, bool) {
	if b.ns != nil {
		return b.ns.Get(ctx, key)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	ent, ok := b.fallback[key]
	if !ok {
		return nil, false
	}
	if ent.expiresAt > 0 && nowMillis >= ent.expiresAt {
		delete(b.fallback, key)
		return nil, false
	}
	ent.touchedAt = nowMillis
	b.fallback[key] = ent
	return ent.value, true
}

func (b *boundedStore) set(ctx context.Context, key string, val any, ttl time.Duration, nowMillis int64) {
	if b.ns != nil {
		b.ns.Set(ctx, key, hotcache.Entry{Value: val, TTL: ttl})
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, exists := b.fallback[key]; !exists && len(b.fallback) >= b.maxEntries {
		b.evictLocked(nowMillis)
	}
	var exp int64
	if ttl > 0 {
		exp = nowMillis + ttl.Milliseconds()
	}
	b.fallback[key] = fallbackEntry{
		value:     val,
		expiresAt: exp,
		touchedAt: nowMillis,
	}
}

func (b *boundedStore) delete(key string) {
	if b.ns != nil {
		b.ns.Delete(key)
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.fallback, key)
}

func (b *boundedStore) evictLocked(nowMillis int64) {
	for k, ent := range b.fallback {
		if ent.expiresAt > 0 && nowMillis >= ent.expiresAt {
			delete(b.fallback, k)
		}
	}
	if len(b.fallback) < b.maxEntries {
		return
	}
	var oldestKey string
	var oldestTouch int64
	first := true
	for k, ent := range b.fallback {
		if first || ent.touchedAt < oldestTouch {
			first = false
			oldestKey = k
			oldestTouch = ent.touchedAt
		}
	}
	if oldestKey != "" {
		delete(b.fallback, oldestKey)
	}
}

// GuardEngine evaluates adaptive velocity/quarantine risk and enforces human-verification challenges.
type GuardEngine struct {
	verifier   captchacontract.Verifier
	runtimeCfg runtimecfg.Reader
	clk        clock.Source
	random     io.Reader
	quarantine QuarantineChecker

	velMu      sync.Mutex
	velocity   *boundedStore
	receiptMu  sync.Mutex
	receipts   *boundedStore
	challenges *boundedStore
}

// NewGuardEngine constructs a bounded GuardEngine backed by hotcache when available or a bounded in-memory map otherwise.
func NewGuardEngine(opts Options) (*GuardEngine, error) {
	vel, err := newBoundedStore(opts.HotCache, velocityCacheName, defaultCacheMaxEntries, time.Hour)
	if err != nil {
		return nil, err
	}
	rec, err := newBoundedStore(opts.HotCache, receiptCacheName, defaultCacheMaxEntries, 15*time.Minute)
	if err != nil {
		return nil, err
	}
	ch, err := newBoundedStore(opts.HotCache, challengeCacheName, defaultCacheMaxEntries, 10*time.Minute)
	if err != nil {
		return nil, err
	}
	return &GuardEngine{
		verifier:   opts.Verifier,
		runtimeCfg: opts.RuntimeCfg,
		clk:        opts.Clock,
		random:     opts.Random,
		quarantine: opts.Quarantine,
		velocity:   vel,
		receipts:   rec,
		challenges: ch,
	}, nil
}

// GuardFunc returns the access.CaptchaGuard callback contributed to sessionguard.captcha-guard@1.
func (e *GuardEngine) GuardFunc() access.CaptchaGuard {
	return e.Check
}

// Check evaluates dynamic policy, sliding-window velocity, and actor quarantine state for an action.
// When verification is required, it accepts either a short-lived verified pass ticket or a valid token
// confirmed by captcha.provider@1.
func (e *GuardEngine) Check(ctx context.Context, action, remotePeer, accountID, token string) (allowed bool, required bool, err error) {
	if err := ctx.Err(); err != nil {
		return false, false, err
	}
	cfg := config.Load(ctx, e.runtimeCfg)
	if !cfg.Enabled {
		return true, false, nil
	}

	normAction := normalizeAction(action)
	peer := signal.NormalizeRemotePeer(remotePeer)
	acct := strings.TrimSpace(accountID)
	tok := strings.TrimSpace(token)
	nowMillis := clock.Now(e.clk).UTC().UnixMilli()
	windowMillis := int64(cfg.VelocityWindowSeconds) * 1000

	peerCount, accountCount := e.observeVelocity(ctx, normAction, peer, acct, nowMillis, windowMillis)
	quarantined := e.isQuarantined(ctx, peer, acct, nowMillis)
	_, required, _ = assessRisk(cfg, normAction, peerCount, accountCount, quarantined)
	if !required {
		return true, false, nil
	}
	if tok == "" {
		return false, true, nil
	}
	if e.consumePassTicket(ctx, tok, normAction, peer, acct, nowMillis) {
		return true, true, nil
	}
	if e.verifier == nil {
		return false, true, nil
	}
	res, verifyErr := e.verifier.Verify(ctx, captchacontract.VerifyRequest{
		Token:      tok,
		RemotePeer: peer,
		Action:     normAction,
	})
	if verifyErr != nil {
		return false, true, verifyErr
	}
	return res.Passed, true, nil
}

// IssueChallenge evaluates current risk without inflating velocity counters and returns nonce/expiry challenge parameters.
func (e *GuardEngine) IssueChallenge(ctx context.Context, action, remotePeer, accountID string) (api.ChallengeGrant, error) {
	if err := ctx.Err(); err != nil {
		return api.ChallengeGrant{}, err
	}
	normAction := normalizeAction(action)
	if normAction == "" {
		return api.ChallengeGrant{}, api.ErrInvalidInput
	}
	cfg := config.Load(ctx, e.runtimeCfg)
	peer := signal.NormalizeRemotePeer(remotePeer)
	acct := strings.TrimSpace(accountID)
	nowMillis := clock.Now(e.clk).UTC().UnixMilli()
	windowMillis := int64(cfg.VelocityWindowSeconds) * 1000

	var score float64
	var required bool
	var reasons []string
	if cfg.Enabled {
		peerCount, accountCount := e.peekVelocity(ctx, normAction, peer, acct, nowMillis, windowMillis)
		quarantined := e.isQuarantined(ctx, peer, acct, nowMillis)
		score, required, reasons = assessRisk(cfg, normAction, peerCount, accountCount, quarantined)
	}
	if reasons == nil {
		reasons = []string{}
	}

	nonce, err := e.randomHex(16)
	if err != nil {
		return api.ChallengeGrant{}, err
	}
	ttl := time.Duration(cfg.ChallengeTTLSeconds) * time.Second
	expiresAt := nowMillis + ttl.Milliseconds()
	e.challenges.set(ctx, nonce, challengeRecord{
		action:     normAction,
		remotePeer: peer,
		accountID:  acct,
		expiresAt:  expiresAt,
	}, ttl, nowMillis)

	return api.ChallengeGrant{
		Action:      normAction,
		Required:    required,
		RiskScore:   score,
		Reasons:     reasons,
		Nonce:       nonce,
		ExpiresAt:   expiresAt,
		ExpiresUnix: expiresAt / 1000,
		TTLSeconds:  cfg.ChallengeTTLSeconds,
	}, nil
}

// VerifyToken validates a client-submitted challenge token against captcha.provider@1
// and returns a short-lived single-use verified pass ticket stored in the receipt cache.
func (e *GuardEngine) VerifyToken(ctx context.Context, action, remotePeer, accountID, token, nonce string) (api.VerifyOutcome, error) {
	if err := ctx.Err(); err != nil {
		return api.VerifyOutcome{}, err
	}
	tok := strings.TrimSpace(token)
	if tok == "" {
		return api.VerifyOutcome{}, api.ErrInvalidInput
	}
	normAction := normalizeAction(action)
	peer := signal.NormalizeRemotePeer(remotePeer)
	acct := strings.TrimSpace(accountID)
	nowMillis := clock.Now(e.clk).UTC().UnixMilli()
	cfg := config.Load(ctx, e.runtimeCfg)

	if trimmedNonce := strings.TrimSpace(nonce); trimmedNonce != "" {
		if !e.consumeChallengeNonce(ctx, trimmedNonce, normAction, peer, nowMillis) {
			return api.VerifyOutcome{
				Verified: false,
				Action:   normAction,
				Reason:   "invalid_or_expired_nonce",
			}, nil
		}
	}

	if e.verifier == nil {
		return api.VerifyOutcome{}, ErrCaptchaUnavailable
	}
	res, err := e.verifier.Verify(ctx, captchacontract.VerifyRequest{
		Token:      tok,
		RemotePeer: peer,
		Action:     normAction,
	})
	if err != nil {
		return api.VerifyOutcome{}, ErrCaptchaUnavailable
	}
	if !res.Passed {
		return api.VerifyOutcome{
			Verified: false,
			Action:   normAction,
			Provider: res.Provider,
			Score:    res.Score,
			Reason:   res.Reason,
		}, nil
	}

	rawTicket, err := e.randomHex(24)
	if err != nil {
		return api.VerifyOutcome{}, err
	}
	passTicket := passTicketPrefix + rawTicket
	ttl := time.Duration(cfg.PassTicketTTLSeconds) * time.Second
	expiresAt := nowMillis + ttl.Milliseconds()

	e.receiptMu.Lock()
	e.receipts.set(ctx, ticketDigest(passTicket), receiptRecord{
		action:     normAction,
		remotePeer: peer,
		accountID:  acct,
		provider:   res.Provider,
		score:      res.Score,
		expiresAt:  expiresAt,
	}, ttl, nowMillis)
	e.receiptMu.Unlock()

	return api.VerifyOutcome{
		Verified:   true,
		Action:     normAction,
		Provider:   res.Provider,
		Score:      res.Score,
		PassTicket: passTicket,
		ExpiresAt:  expiresAt,
		TTLSeconds: cfg.PassTicketTTLSeconds,
	}, nil
}

// RecordVelocity ingests an action signal into the sliding-window velocity tracker.
func (e *GuardEngine) RecordVelocity(action, remotePeer, accountID string, nowMillis int64) {
	normAction := normalizeAction(action)
	if normAction == "" {
		return
	}
	peer := signal.NormalizeRemotePeer(remotePeer)
	acct := strings.TrimSpace(accountID)
	if nowMillis <= 0 {
		nowMillis = clock.Now(e.clk).UTC().UnixMilli()
	}
	cfg := config.Load(context.Background(), e.runtimeCfg)
	windowMillis := int64(cfg.VelocityWindowSeconds) * 1000
	e.observeVelocity(context.Background(), normAction, peer, acct, nowMillis, windowMillis)
}

func (e *GuardEngine) observeVelocity(ctx context.Context, action, peer, accountID string, nowMillis, windowMillis int64) (peerCount int, accountCount int) {
	e.velMu.Lock()
	defer e.velMu.Unlock()
	cutoff := nowMillis - windowMillis
	ttl := time.Duration(windowMillis)*time.Millisecond + 30*time.Second
	if peer != "" {
		peerCount = e.bumpKeyLocked(ctx, "peer:"+action+":"+peer, nowMillis, cutoff, ttl)
	}
	if accountID != "" {
		accountCount = e.bumpKeyLocked(ctx, "acct:"+action+":"+accountID, nowMillis, cutoff, ttl)
	}
	return peerCount, accountCount
}

func (e *GuardEngine) peekVelocity(ctx context.Context, action, peer, accountID string, nowMillis, windowMillis int64) (peerCount int, accountCount int) {
	e.velMu.Lock()
	defer e.velMu.Unlock()
	cutoff := nowMillis - windowMillis
	if peer != "" {
		peerCount = e.countKeyLocked(ctx, "peer:"+action+":"+peer, nowMillis, cutoff)
	}
	if accountID != "" {
		accountCount = e.countKeyLocked(ctx, "acct:"+action+":"+accountID, nowMillis, cutoff)
	}
	return peerCount, accountCount
}

func (e *GuardEngine) bumpKeyLocked(ctx context.Context, key string, nowMillis, cutoff int64, ttl time.Duration) int {
	var ts []int64
	if raw, ok := e.velocity.get(ctx, key, nowMillis); ok {
		if bucket, ok := raw.(velocityBucket); ok {
			ts = pruneTimestamps(bucket.timestamps, cutoff)
		}
	}
	ts = append(ts, nowMillis)
	if len(ts) > maxTimestampsPerKey {
		ts = ts[len(ts)-maxTimestampsPerKey:]
	}
	e.velocity.set(ctx, key, velocityBucket{timestamps: ts}, ttl, nowMillis)
	return len(ts)
}

func (e *GuardEngine) countKeyLocked(ctx context.Context, key string, nowMillis, cutoff int64) int {
	raw, ok := e.velocity.get(ctx, key, nowMillis)
	if !ok {
		return 0
	}
	bucket, ok := raw.(velocityBucket)
	if !ok {
		return 0
	}
	return len(pruneTimestamps(bucket.timestamps, cutoff))
}

func pruneTimestamps(in []int64, cutoff int64) []int64 {
	if len(in) == 0 {
		return nil
	}
	out := make([]int64, 0, len(in))
	for _, ts := range in {
		if ts >= cutoff {
			out = append(out, ts)
		}
	}
	return out
}

func (e *GuardEngine) isQuarantined(ctx context.Context, peer, accountID string, nowMillis int64) bool {
	if e.quarantine == nil {
		return false
	}
	keys := signal.ActorLookupKeys(peer, accountID)
	if len(keys) == 0 {
		return false
	}
	flagged, err := e.quarantine.IsAnyActorQuarantined(ctx, keys, nowMillis)
	if err != nil {
		return false
	}
	return flagged
}

func (e *GuardEngine) consumeChallengeNonce(ctx context.Context, nonce, action, peer string, nowMillis int64) bool {
	e.receiptMu.Lock()
	defer e.receiptMu.Unlock()
	raw, ok := e.challenges.get(ctx, nonce, nowMillis)
	if !ok {
		return false
	}
	rec, ok := raw.(challengeRecord)
	if !ok || nowMillis >= rec.expiresAt {
		e.challenges.delete(nonce)
		return false
	}
	if action != "" && rec.action != "" && rec.action != action {
		return false
	}
	if peer != "" && rec.remotePeer != "" && rec.remotePeer != peer {
		return false
	}
	e.challenges.delete(nonce)
	return true
}

func (e *GuardEngine) consumePassTicket(ctx context.Context, token, action, peer, accountID string, nowMillis int64) bool {
	if !strings.HasPrefix(token, passTicketPrefix) {
		return false
	}
	key := ticketDigest(token)
	e.receiptMu.Lock()
	defer e.receiptMu.Unlock()
	raw, ok := e.receipts.get(ctx, key, nowMillis)
	if !ok {
		return false
	}
	rec, ok := raw.(receiptRecord)
	if !ok || nowMillis >= rec.expiresAt {
		e.receipts.delete(key)
		return false
	}
	if rec.action != "" && action != "" && rec.action != action {
		return false
	}
	if rec.remotePeer != "" && peer != "" && rec.remotePeer != peer {
		return false
	}
	if rec.accountID != "" && accountID != "" && rec.accountID != accountID {
		return false
	}
	e.receipts.delete(key)
	return true
}

func (e *GuardEngine) randomHex(numBytes int) (string, error) {
	buf := make([]byte, numBytes)
	src := e.random
	if src == nil {
		src = rand.Reader
	}
	if _, err := io.ReadFull(src, buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func ticketDigest(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func normalizeAction(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

func actionThreshold(cfg config.Settings, action string) int {
	switch action {
	case "register", "signup", "account.register":
		return cfg.RegisterMaxPerWindow
	case "login", "login_fail", "auth.login", "auth.login_fail":
		return cfg.LoginFailMaxPerWindow
	case "comment", "comment_burst", "danmaku", "post_comment":
		return cfg.CommentBurstMaxPerWindow
	default:
		if cfg.CommentBurstMaxPerWindow > 0 {
			return cfg.CommentBurstMaxPerWindow
		}
		return config.DefaultCommentBurstMaxPerWindow
	}
}

func assessRisk(cfg config.Settings, action string, peerCount, accountCount int, quarantined bool) (score float64, required bool, reasons []string) {
	reasons = make([]string, 0, 4)
	if slices.Contains(cfg.AlwaysRequireActions, action) {
		score = 1.0
		required = true
		reasons = append(reasons, "always_required")
	}
	if quarantined {
		if score < 0.95 {
			score = 0.95
		}
		required = true
		reasons = append(reasons, "actor_quarantined")
	}

	threshold := actionThreshold(cfg, action)
	if threshold < 1 {
		threshold = 1
	}
	peerRatio := float64(peerCount) / float64(threshold)
	accountRatio := float64(accountCount) / float64(threshold)
	maxRatio := math.Max(peerRatio, accountRatio)

	velocityScore := math.Min(1.0, maxRatio*config.DefaultRiskScoreThreshold)
	if peerRatio >= 0.6 && accountRatio >= 0.6 {
		velocityScore = math.Min(1.0, velocityScore+0.15)
	}
	if velocityScore > score {
		score = velocityScore
	}
	if peerCount >= threshold {
		reasons = append(reasons, "peer_velocity_exceeded")
	}
	if accountCount >= threshold {
		reasons = append(reasons, "account_velocity_exceeded")
	}
	score = math.Round(score*1000) / 1000
	if score >= cfg.RiskScoreThreshold {
		required = true
		if len(reasons) == 0 {
			reasons = append(reasons, "risk_score_exceeded")
		}
	}
	return score, required, reasons
}
