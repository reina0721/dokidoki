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
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

const (
	blockedWordsCacheName       = "studio-blocked-words"
	blockedWordsCacheTTL        = 60 * time.Second
	blockedWordsCacheMaxEntries = 4096
)

// StudioStore implements api.Store and api.CreatorFilter over the 16 private studio collections.
type StudioStore struct {
	DB                docconn.Connection
	Tx                transaction.Transactor
	Clock             clock.Source
	Random            io.Reader
	blockedWordsCache hotcache.Namespace
}

// InitCache configures the bounded L1 cache for creator blocked-word lookups.
func (s *StudioStore) InitCache(factory hotcache.Factory) error {
	if factory == nil {
		return nil
	}
	ns, err := factory.Namespace(hotcache.Spec{
		Name:       blockedWordsCacheName,
		MaxEntries: blockedWordsCacheMaxEntries,
		DefaultTTL: blockedWordsCacheTTL,
	})
	if err != nil {
		return err
	}
	s.blockedWordsCache = ns
	return nil
}

func (s *StudioStore) database() (*mongo.Database, error) {
	db := docconn.Database(s.DB)
	if db == nil {
		return nil, api.ErrStorageUnavailable
	}
	return db, nil
}

func (s *StudioStore) primaryCol(db *mongo.Database, name string) *mongo.Collection {
	return db.Collection(name, options.Collection().SetReadPreference(readpref.Primary()))
}

func (s *StudioStore) readCol(db *mongo.Database, name string) *mongo.Collection {
	return db.Collection(name, options.Collection().SetReadPreference(readpref.SecondaryPreferred()))
}

func (s *StudioStore) withTx(ctx context.Context, fn func(context.Context) error) error {
	if s.Tx != nil {
		return s.Tx.Within(ctx, fn)
	}
	return fn(ctx)
}

func (s *StudioStore) nowMillis(override int64) int64 {
	if override > 0 {
		return override
	}
	return clock.Now(s.Clock).UnixMilli()
}

func (s *StudioStore) newID(now int64) (string, error) {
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

func sanitizeStringSlice(raw []string) []string {
	if len(raw) == 0 {
		return []string{}
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		v := strings.TrimSpace(item)
		if v == "" {
			continue
		}
		if _, dup := seen[v]; dup {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

// TruncateToMinute floors a UnixMilli timestamp to exact minute boundaries.
func TruncateToMinute(ms int64) int64 {
	if ms <= 0 {
		return 0
	}
	return (ms / 60000) * 60000
}
