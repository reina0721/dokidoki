// Package tickets implements stateless HMAC-SHA256 signed, single-use short-lived tickets
// for authenticating WebSocket and SSE handshakes across single-binary and multi-process deployments.
package tickets

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/realtime/gateway/api"
)

const (
	CacheNamespaceName = "realtime-gateway-tickets"
	DefaultTTL         = 30 * time.Second
	DefaultMaxEntries  = 16384
	tokenPrefix        = "rt1."
	consumedPrefix     = "consumed:"
)

// ErrCapacityExceeded is returned when the bounded replay tombstone table is full.
var ErrCapacityExceeded = errors.New("realtime ticket capacity exceeded")

type signedClaims struct {
	JTI       string   `json:"j"`
	AccountID string   `json:"a"`
	UID       int64    `json:"u"`
	Channels  []string `json:"c,omitempty"`
	ExpiresAt int64    `json:"e"`
}

// Store issues stateless HMAC-SHA256 signed tickets and enforces atomic single-use replay protection.
type Store struct {
	storeID     string
	claimSeq    atomic.Uint64
	ttl         time.Duration
	maxEntries  int
	clock       clock.Source
	random      io.Reader
	signingKey  []byte
	keyResolver func() ([]byte, error)
	keyOnce     sync.Once
	keyErr      error
	cache       hotcache.Namespace

	mu       sync.Mutex
	consumed map[string]time.Time
}

// Options configures ticket Store construction.
type Options struct {
	HotCache           hotcache.Factory
	Clock              clock.Source
	Random             io.Reader
	SigningKey         []byte
	SigningKeyResolver func() ([]byte, error)
	TTL                time.Duration
	MaxEntries         int
}

// NewStore creates a stateless HMAC-signed ticket store with bounded single-use replay tombstones.
func NewStore(opts Options) (*Store, error) {
	ttl := opts.TTL
	if ttl <= 0 {
		ttl = DefaultTTL
	}
	maxEntries := opts.MaxEntries
	if maxEntries <= 0 {
		maxEntries = DefaultMaxEntries
	}
	var idBytes [8]byte
	if _, err := io.ReadFull(entropy.Reader(opts.Random), idBytes[:]); err != nil {
		return nil, err
	}
	key := slices.Clone(opts.SigningKey)
	if len(key) > 0 && len(key) < 32 {
		derived := sha256.Sum256(key)
		key = derived[:]
	} else if len(key) == 0 && opts.SigningKeyResolver == nil {
		var generated [32]byte
		if _, err := io.ReadFull(entropy.Reader(opts.Random), generated[:]); err != nil {
			return nil, err
		}
		key = generated[:]
	}
	s := &Store{
		storeID:     hex.EncodeToString(idBytes[:]),
		ttl:         ttl,
		maxEntries:  maxEntries,
		clock:       opts.Clock,
		random:      opts.Random,
		signingKey:  key,
		keyResolver: opts.SigningKeyResolver,
		consumed:    make(map[string]time.Time, 128),
	}
	if opts.HotCache != nil {
		ns, err := opts.HotCache.Namespace(hotcache.Spec{
			Name:       CacheNamespaceName,
			MaxEntries: maxEntries,
			DefaultTTL: ttl,
		})
		if err != nil {
			return nil, err
		}
		s.cache = ns
	}
	return s, nil
}

// Issue signs a short-lived one-time ticket bound to accountID, uid, and allowed channels.
func (s *Store) Issue(_ context.Context, accountID string, uid int64, channels []string) (api.TicketGrant, error) {
	if strings.TrimSpace(accountID) == "" {
		return api.TicketGrant{}, errors.New("accountID is required to issue a realtime ticket")
	}
	var jtiBuf [16]byte
	if _, err := io.ReadFull(entropy.Reader(s.random), jtiBuf[:]); err != nil {
		return api.TicketGrant{}, err
	}
	jti := base64.RawURLEncoding.EncodeToString(jtiBuf[:])
	now := clock.Now(s.clock).UTC()
	expiresAt := now.Add(s.ttl)

	rawPayload, err := json.Marshal(signedClaims{
		JTI:       jti,
		AccountID: accountID,
		UID:       uid,
		Channels:  slices.Clone(channels),
		ExpiresAt: expiresAt.UnixMilli(),
	})
	if err != nil {
		return api.TicketGrant{}, err
	}
	payloadB64 := base64.RawURLEncoding.EncodeToString(rawPayload)
	macBytes, err := s.computeMAC(payloadB64)
	if err != nil {
		return api.TicketGrant{}, err
	}
	sigB64 := base64.RawURLEncoding.EncodeToString(macBytes)
	token := tokenPrefix + payloadB64 + "." + sigB64

	return api.TicketGrant{
		Ticket:    token,
		ExpiresAt: expiresAt.UnixMilli(),
		Channels:  slices.Clone(channels),
	}, nil
}

// Consume verifies the ticket signature and expiration, and atomically marks its JTI
// consumed under both the in-process mutex and singleflight cache claim so replayed
// or racing redemptions never succeed more than once.
func (s *Store) Consume(ctx context.Context, token string) (api.TicketIdentity, bool) {
	if err := ctx.Err(); err != nil {
		return api.TicketIdentity{}, false
	}
	if !strings.HasPrefix(token, tokenPrefix) {
		return api.TicketIdentity{}, false
	}
	rest := strings.TrimPrefix(token, tokenPrefix)
	payloadB64, sigB64, ok := strings.Cut(rest, ".")
	if !ok || payloadB64 == "" || sigB64 == "" || strings.Contains(sigB64, ".") {
		return api.TicketIdentity{}, false
	}
	gotSig, err := base64.RawURLEncoding.DecodeString(sigB64)
	if err != nil {
		return api.TicketIdentity{}, false
	}
	wantSig, err := s.computeMAC(payloadB64)
	if err != nil || !hmac.Equal(gotSig, wantSig) {
		return api.TicketIdentity{}, false
	}
	rawPayload, err := base64.RawURLEncoding.DecodeString(payloadB64)
	if err != nil {
		return api.TicketIdentity{}, false
	}
	var claims signedClaims
	if err := json.Unmarshal(rawPayload, &claims); err != nil {
		return api.TicketIdentity{}, false
	}
	if claims.JTI == "" || claims.AccountID == "" {
		return api.TicketIdentity{}, false
	}
	expiresAt := time.UnixMilli(claims.ExpiresAt).UTC()

	s.mu.Lock()
	defer s.mu.Unlock()

	now := clock.Now(s.clock).UTC()
	if !now.Before(expiresAt) {
		return api.TicketIdentity{}, false
	}
	if exp, seen := s.consumed[claims.JTI]; seen && now.Before(exp) {
		return api.TicketIdentity{}, false
	}
	if len(s.consumed) >= s.maxEntries {
		s.sweepLocked(now)
		if len(s.consumed) >= s.maxEntries {
			return api.TicketIdentity{}, false
		}
	}

	remaining := expiresAt.Sub(now)
	if s.cache != nil {
		claimToken := s.storeID + ":" + strconv.FormatUint(s.claimSeq.Add(1), 36)
		val, loadErr := s.cache.GetOrLoad(ctx, consumedPrefix+claims.JTI, func(context.Context) (hotcache.Entry, error) {
			return hotcache.Entry{
				Value: claimToken,
				TTL:   remaining,
			}, nil
		})
		if loadErr != nil {
			return api.TicketIdentity{}, false
		}
		if gotToken, ok := val.(string); !ok || gotToken != claimToken {
			s.consumed[claims.JTI] = expiresAt
			return api.TicketIdentity{}, false
		}
	}

	s.consumed[claims.JTI] = expiresAt
	return api.TicketIdentity{
		AccountID: claims.AccountID,
		UID:       claims.UID,
		Channels:  slices.Clone(claims.Channels),
		ExpiresAt: expiresAt,
	}, true
}

// Redeem is an alias for Consume satisfying the gateway ticket redemption contract.
func (s *Store) Redeem(ctx context.Context, token string) (api.TicketIdentity, bool) {
	return s.Consume(ctx, token)
}

func (s *Store) resolveSigningKey() ([]byte, error) {
	if len(s.signingKey) > 0 {
		return s.signingKey, nil
	}
	s.keyOnce.Do(func() {
		var resolved []byte
		if s.keyResolver != nil {
			resolved, s.keyErr = s.keyResolver()
			if s.keyErr != nil {
				return
			}
		}
		if len(resolved) == 0 {
			var generated [32]byte
			if _, err := io.ReadFull(entropy.Reader(s.random), generated[:]); err != nil {
				s.keyErr = err
				return
			}
			resolved = generated[:]
		} else if len(resolved) < 32 {
			derived := sha256.Sum256(resolved)
			resolved = derived[:]
		}
		s.signingKey = slices.Clone(resolved)
	})
	if s.keyErr != nil {
		return nil, s.keyErr
	}
	return s.signingKey, nil
}

func (s *Store) computeMAC(payloadB64 string) ([]byte, error) {
	key, err := s.resolveSigningKey()
	if err != nil {
		return nil, err
	}
	mac := hmac.New(sha256.New, key)
	_, _ = io.WriteString(mac, payloadB64)
	return mac.Sum(nil), nil
}

func (s *Store) sweepLocked(now time.Time) {
	for k, exp := range s.consumed {
		if !now.Before(exp) {
			delete(s.consumed, k)
		}
	}
}
