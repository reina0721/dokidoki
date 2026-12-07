package store

import (
	"context"
	"io"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

const (
	capCacheName       = "moderation-capability-restrictions"
	capCacheTTL        = 30 * time.Second
	capCacheMaxEntries = 8192
)

type cachedCapability struct {
	found       bool
	restriction api.CapabilityRestriction
}

// ModerationStore implements api.Store and api.DemotionChecker over the 15 private
// moderation & community governance collections.
type ModerationStore struct {
	DB       docconn.Connection
	Tx       transaction.Transactor
	Clock    clock.Source
	Random   io.Reader
	capCache hotcache.Namespace
}

// InitCache configures the bounded L1 cache for capability restriction lookups.
func (s *ModerationStore) InitCache(factory hotcache.Factory) error {
	if factory == nil {
		return nil
	}
	ns, err := factory.Namespace(hotcache.Spec{
		Name:       capCacheName,
		MaxEntries: capCacheMaxEntries,
		DefaultTTL: capCacheTTL,
	})
	if err != nil {
		return err
	}
	s.capCache = ns
	return nil
}

// IsDemoted implements moderation.demotion@1 by checking for an active recommend_demote restriction.
func (s *ModerationStore) IsDemoted(ctx context.Context, accountID string) (bool, error) {
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return false, nil
	}
	now := clock.Now(s.Clock).UnixMilli()
	r, found, err := s.GetActiveCapabilityRestriction(ctx, accountID, api.CapRecommendDemote, now)
	if err != nil {
		return false, err
	}
	return found && r.IsActiveAt(now), nil
}

func (s *ModerationStore) database() (*mongo.Database, error) {
	if s == nil || s.DB == nil {
		return nil, api.ErrStorageUnavailable
	}
	db := docconn.Database(s.DB)
	if db == nil {
		return nil, api.ErrStorageUnavailable
	}
	return db, nil
}

func (s *ModerationStore) primaryCol(db *mongo.Database, name string) *mongo.Collection {
	return db.Collection(name, options.Collection().SetReadPreference(readpref.Primary()))
}

func (s *ModerationStore) readCol(db *mongo.Database, name string) *mongo.Collection {
	return db.Collection(name, options.Collection().SetReadPreference(readpref.SecondaryPreferred()))
}

func (s *ModerationStore) withTx(ctx context.Context, fn func(context.Context) error) error {
	if s.Tx != nil {
		return s.Tx.Within(ctx, fn)
	}
	return fn(ctx)
}

func (s *ModerationStore) nowMillis(explicit int64) int64 {
	if explicit > 0 {
		return explicit
	}
	return clock.Now(s.Clock).UnixMilli()
}

func (s *ModerationStore) newID(now int64) (string, error) {
	ts := time.UnixMilli(s.nowMillis(now)).UTC()
	return entropy.UUIDv7At(s.Random, ts)
}

func normalizePage(page, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	return page, pageSize
}

func capCacheKey(accountID, capability string) string {
	return strings.TrimSpace(accountID) + ":" + strings.ToLower(strings.TrimSpace(capability))
}

func closeCursor(ctx context.Context, cur *mongo.Cursor) {
	if cur == nil {
		return
	}
	// Cursor rows are already exhausted or abandoned on error; close only releases server cursor state.
	_ = cur.Close(ctx)
}
