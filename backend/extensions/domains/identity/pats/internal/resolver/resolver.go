// Package resolver implements Personal Access Token verification
// and throttled async lastUsedAt flushing with quiescent host.Unit draining.
package resolver

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/pats/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/pats/internal/config"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

const (
	maxPendingLastUsed  = 4096
	maxTrackedThrottle  = 8192
	flushTickInterval   = 5 * time.Second
	flushWriteTimeout   = 5 * time.Second
	rawTokenSecretBytes = 32
)

// HashToken returns the lowercase SHA-256 hex digest of rawToken.
func HashToken(rawToken string) string {
	sum := sha256.Sum256([]byte(rawToken))
	return hex.EncodeToString(sum[:])
}

// GenerateToken creates a new cryptographically random PAT with prefix "dk_pat_".
func GenerateToken(rng io.Reader) (rawToken, displayPrefix, tokenHash string, err error) {
	if rng == nil {
		rng = rand.Reader
	}
	buf := make([]byte, rawTokenSecretBytes)
	if _, err := io.ReadFull(rng, buf); err != nil {
		return "", "", "", err
	}
	rawToken = api.TokenPrefix + base64.RawURLEncoding.EncodeToString(buf)
	displayPrefix = rawToken
	if len(displayPrefix) > api.DisplayPrefixLen {
		displayPrefix = displayPrefix[:api.DisplayPrefixLen]
	}
	return rawToken, displayPrefix, HashToken(rawToken), nil
}

// Options configures a Resolver instance.
type Options struct {
	Store         api.Store
	Restrictions  api.AccountRestrictions
	RuntimeCfg    runtimecfg.Reader
	Clock         clock.Source
	Logger        *slog.Logger
	FlushInterval time.Duration
}

// Resolver verifies dk_pat_ tokens and batches lastUsedAt updates safely.
type Resolver struct {
	store         api.Store
	runtimeCfg    runtimecfg.Reader
	clk           clock.Source
	logger        *slog.Logger
	restrictions  api.AccountRestrictions
	flushInterval time.Duration
	lastFlushSec  atomic.Int64

	mu           sync.Mutex
	pending      map[string]int64
	lastRecorded map[string]int64
	active       bool
	closed       bool
	signal       chan struct{}
	stop         chan struct{}
	done         chan struct{}
}

// New requires an authoritative account status reader.
func New(opts Options) (*Resolver, error) {
	if opts.Restrictions == nil {
		return nil, errors.New("pat resolver requires accounts.restrictions")
	}
	interval := opts.FlushInterval
	if interval <= 0 {
		interval = flushTickInterval
	}
	r := &Resolver{
		store:         opts.Store,
		restrictions:  opts.Restrictions,
		runtimeCfg:    opts.RuntimeCfg,
		clk:           opts.Clock,
		logger:        opts.Logger,
		flushInterval: interval,
		pending:       make(map[string]int64),
		lastRecorded:  make(map[string]int64),
		signal:        make(chan struct{}, 1),
		stop:          make(chan struct{}),
		done:          make(chan struct{}),
	}
	return r, nil
}

// Unit returns the supervised host.Unit that flushes throttled lastUsedAt updates
// periodically and drains all pending writes during Quiesce.
func (r *Resolver) Unit(id string) host.Unit {
	return host.Unit{
		ID:      id,
		Start:   r.start,
		Quiesce: r.quiesce,
	}
}

func (r *Resolver) start(_ context.Context, _ host.ResourceScope, tasks host.TaskScope) error {
	r.mu.Lock()
	if r.active || r.closed {
		r.mu.Unlock()
		return api.ErrClosed
	}
	if err := tasks.Go("pats-last-used-flusher", true, r.runFlusher); err != nil {
		r.mu.Unlock()
		return err
	}
	r.active = true
	r.mu.Unlock()
	return nil
}

func (r *Resolver) quiesce(ctx context.Context) error {
	r.mu.Lock()
	wasActive := r.active
	if !r.closed {
		r.closed = true
		close(r.stop)
	}
	r.mu.Unlock()

	if !wasActive {
		return r.FlushPending(ctx)
	}

	select {
	case <-r.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *Resolver) runFlusher(ctx context.Context) error {
	defer close(r.done)
	ticker := time.NewTicker(r.flushInterval)
	defer ticker.Stop()

	flush := func(parent context.Context) {
		runCtx := parent
		if runCtx == nil || runCtx.Err() != nil {
			runCtx = context.Background()
		}
		writeCtx, cancel := context.WithTimeout(runCtx, flushWriteTimeout)
		defer cancel()
		if err := r.FlushPending(writeCtx); err != nil && r.logger != nil {
			r.logger.Warn("pats lastUsedAt flush failed", "error", err)
		}
	}

	for {
		select {
		case <-r.stop:
			flush(context.Background())
			return nil
		case <-ctx.Done():
			flush(context.Background())
			return nil
		case <-ticker.C:
			flush(ctx)
		case <-r.signal:
			// Periodic flush batches writes; only flush immediately when buffer reaches half capacity.
			r.mu.Lock()
			highWater := len(r.pending) >= maxPendingLastUsed/2
			r.mu.Unlock()
			if highWater {
				flush(ctx)
			}
		}
	}
}

// FlushPending persists all buffered lastUsedAt timestamps in a single batch write.
func (r *Resolver) FlushPending(ctx context.Context) error {
	if r.store == nil {
		return nil
	}
	r.mu.Lock()
	if len(r.pending) == 0 {
		r.mu.Unlock()
		return nil
	}
	batch := r.pending
	r.pending = make(map[string]int64)
	r.mu.Unlock()

	return r.store.BatchUpdateLastUsed(ctx, batch)
}

// ResolverFunc returns the access.PATResolver callback contributed to sessionguard.
func (r *Resolver) ResolverFunc() access.PATResolver {
	return r.Resolve
}

// RecordUseFunc returns the access.PATUseRecorder callback contributed to sessionguard.
func (r *Resolver) RecordUseFunc() access.PATUseRecorder {
	return r.RecordUse
}

// RecordUse buffers a throttled lastUsedAt update for an accepted PAT request.
func (r *Resolver) RecordUse(tokenID string, atMillis int64) {
	if tokenID == "" {
		return
	}
	if atMillis <= 0 {
		atMillis = clock.Now(r.clk).UTC().UnixMilli()
	}
	flushSec := int(r.lastFlushSec.Load())
	if flushSec <= 0 {
		flushSec = config.DefaultLastUsedFlushSeconds
	}
	r.recordLastUsed(tokenID, atMillis, flushSec)
}

// Resolve verifies rawToken and enforces enabled/revoked/expired checks without
// mutating lastUsedAt; accepted usage is recorded via RecordUse after downstream
// scope, restriction, and admission gates pass.
func (r *Resolver) Resolve(ctx context.Context, rawToken string) (access.Principal, bool, error) {
	if r.store == nil || !strings.HasPrefix(rawToken, api.TokenPrefix) || len(rawToken) <= len(api.TokenPrefix)+8 {
		return access.Principal{}, false, nil
	}
	cfg, err := config.Load(ctx, r.runtimeCfg)
	if err != nil || !cfg.Enabled {
		return access.Principal{}, false, err
	}
	if cfg.LastUsedFlushSeconds > 0 {
		r.lastFlushSec.Store(int64(cfg.LastUsedFlushSeconds))
	}

	// Revocations and account restrictions can be committed on another node.
	rec, found, err := r.store.FindByHash(ctx, HashToken(rawToken))
	if err != nil || !found {
		return access.Principal{}, false, err
	}
	now := clock.Now(r.clk).UTC().UnixMilli()
	if rec.TokenID == "" || rec.AccountID == "" || rec.RevokedAt != nil || now >= rec.ExpiresAt || len(rec.Scopes) == 0 {
		return access.Principal{}, false, nil
	}
	allowed := config.ParseAllowedScopes(cfg.AllowedScopes)
	for _, scope := range rec.Scopes {
		if !slices.Contains(allowed, scope) {
			return access.Principal{}, false, nil
		}
	}
	state, found, err := r.restrictions.LookupAccessState(ctx, rec.AccountID)
	if err != nil || !found || state.UID <= 0 {
		return access.Principal{}, false, err
	}

	return access.Principal{
		AccountID:      rec.AccountID,
		UID:            state.UID,
		SessionID:      "pat:" + rec.TokenID,
		AuthMethod:     access.AuthPAT,
		MutedUntil:     state.MutedUntil,
		BannedUntil:    state.BannedUntil,
		LifecycleState: state.LifecycleState,
		ScopeList:      strings.Join(rec.Scopes, " "),
		TokenID:        rec.TokenID,
	}, true, nil
}

func (r *Resolver) recordLastUsed(tokenID string, nowMillis int64, flushSeconds int) {
	if tokenID == "" {
		return
	}
	minGapMs := int64(flushSeconds) * 1000
	if minGapMs <= 0 {
		minGapMs = int64(config.DefaultLastUsedFlushSeconds) * 1000
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return
	}
	if prev, ok := r.lastRecorded[tokenID]; ok && nowMillis-prev < minGapMs {
		return
	}
	if len(r.lastRecorded) >= maxTrackedThrottle {
		clear(r.lastRecorded)
	}
	r.lastRecorded[tokenID] = nowMillis
	if len(r.pending) < maxPendingLastUsed {
		if existing, ok := r.pending[tokenID]; !ok || nowMillis > existing {
			r.pending[tokenID] = nowMillis
		}
	}
	select {
	case r.signal <- struct{}{}:
	default:
	}
}
