// Package datastore defines the engine-agnostic structured persistence contract
// shared across all business domains and system stores. Concrete database drivers
// (SQLite, PostgreSQL, MongoDB) live exclusively behind this contract as peer
// pluggable adapters, ensuring zero database SDK leakage into domain code.
package datastore

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
)

var (
	ErrNotFound     = errors.New("datastore: document not found")
	ErrDuplicateKey = errors.New("datastore: duplicate key violation")
	ErrUnavailable  = errors.New("datastore: store unavailable")
	ErrWriteFrozen  = errors.New("datastore: writes temporarily frozen during live migration")
	ErrInvalidQuery = errors.New("datastore: invalid filter, mutation, or query")
	ErrNotSupported = errors.New("datastore: operation not supported by active driver")
	ErrSequenceRace = errors.New("datastore: sequence allocation race detected")
)

// Document is the engine-neutral canonical map representation of one stored record.
type Document map[string]any

// RawDoc carries an engine-neutral record ID and canonical JSON/document payload for
// cross-engine live migrations and maintenance diagnostics.
type RawDoc struct {
	ID        string
	Doc       Document
	ExpiresAt *time.Time
}

// NewID generates a time-ordered 24-hex unique record identifier (12 bytes:
// 4-byte UTC seconds + 8-byte cryptographic random bytes), compatible with both
// SQL TEXT primary keys and MongoDB string/hex document IDs without importing bson.
func NewID() string {
	var b [12]byte
	now := uint32(time.Now().UTC().Unix())
	b[0] = byte(now >> 24)
	b[1] = byte(now >> 16)
	b[2] = byte(now >> 8)
	b[3] = byte(now)
	_, _ = rand.Read(b[4:])
	return hex.EncodeToString(b[:])
}

// Store is a consumer-scoped, hot-swappable handle to an extension's dynamically
// routed DataStore. Calling WithinTx isolates the local transaction strictly to
// this Store's owning extension manifest ID and active pool generation.
type Store interface {
	Owner() string
	StoreID() string
	ActiveDriver() string
	Collection(name string) Collection
	WithinTx(ctx context.Context, fn func(txCtx context.Context) error) error
	DetachTx(ctx context.Context) context.Context
	NextSequence(ctx context.Context, key string, step int64) (int64, error)
	EnsureSequenceAtLeast(ctx context.Context, key string, floor int64) (int64, error)
	Inspect(ctx context.Context, collection string) (CollectionStats, error)
	ListCollections(ctx context.Context) ([]string, error)
	ScanCollection(ctx context.Context, collection string, batchSize int, fn func(batch []RawDoc) error) error
	UpsertRawBatch(ctx context.Context, collection string, batch []RawDoc) error
	Ping(ctx context.Context) error
}

// Collection provides engine-neutral CRUD, atomic conditional mutations, batch writes,
// and grouped rollup queries over a logical collection/table owned by one extension.
type Collection interface {
	Name() string
	InsertOne(ctx context.Context, doc any) error
	InsertMany(ctx context.Context, docs []any, ordered bool) error
	FindOne(ctx context.Context, filter Filter, opts FindOneOptions, out any) error
	Find(ctx context.Context, filter Filter, opts FindOptions, outSlicePtr any) error
	Count(ctx context.Context, filter Filter) (int64, error)
	UpdateOne(ctx context.Context, filter Filter, mutation Mutation, upsert bool) (UpdateResult, error)
	UpdateMany(ctx context.Context, filter Filter, mutation Mutation) (UpdateResult, error)
	ReplaceOne(ctx context.Context, filter Filter, doc any, upsert bool) (UpdateResult, error)
	FindOneAndUpdate(ctx context.Context, filter Filter, mutation Mutation, opts FindOneAndUpdateOptions, out any) error
	FindOneAndReplace(ctx context.Context, filter Filter, doc any, opts FindOneAndUpdateOptions, out any) error
	FindOneAndDelete(ctx context.Context, filter Filter, opts FindOneOptions, out any) error
	DeleteOne(ctx context.Context, filter Filter) (int64, error)
	DeleteMany(ctx context.Context, filter Filter) (int64, error)
	BulkWrite(ctx context.Context, ops []BulkOp, ordered bool) (BulkResult, error)
	AggregateGroup(ctx context.Context, req GroupQuery, outSlicePtr any) error
}

// KeyDirection classifies one index key's ordering or multikey indexing mode.
type KeyDirection int8

const (
	KeyAsc      KeyDirection = 1
	KeyDesc     KeyDirection = -1
	KeyMultikey KeyDirection = 2 // array membership index (GIN on PG, json_each/virtual on SQLite, multikey on Mongo)
)

// IndexKey specifies one field path and ordering in a declarative IndexSpec.
type IndexKey struct {
	Field     string
	Direction KeyDirection
}

func AscKey(field string) IndexKey      { return IndexKey{Field: field, Direction: KeyAsc} }
func DescKey(field string) IndexKey     { return IndexKey{Field: field, Direction: KeyDesc} }
func MultikeyKey(field string) IndexKey { return IndexKey{Field: field, Direction: KeyMultikey} }

// IndexSpec declares one secondary, unique, partial-unique, multikey, or TTL index
// in an engine-neutral format compiled natively by SQLite, PostgreSQL, and MongoDB drivers.
type IndexSpec struct {
	Name          string
	Keys          []IndexKey
	Unique        bool
	PartialFilter Filter
	ExpireAfter   time.Duration
}

// ColumnType classifies a native projected SQL physical column alongside _doc JSON/JSONB.
type ColumnType string

const (
	ColText        ColumnType = "text"
	ColInt64       ColumnType = "int64"
	ColFloat64     ColumnType = "float64"
	ColBool        ColumnType = "bool"
	ColTimestampMs ColumnType = "timestamp_ms"
)

// ProjectedColumn declares a high-frequency scalar field materialized as a native
// typed physical column in relational engines (SQLite / PostgreSQL) to eliminate
// full-JSON row rewrite amplification and Go in-memory fallback filtering/sorting.
type ProjectedColumn struct {
	Field  string
	Column string // optional explicit SQL column identifier; derived deterministically when empty
	Type   ColumnType
}

// CollectionSpec declares one logical collection/table and its declarative indexes.
type CollectionSpec struct {
	// OwnerField partitions a shared collection by manifest ID. Such tables
	// are prepared on every data endpoint and migrate with their owning rows.
	OwnerField  string
	Name        string
	PrimaryKey  string // defaults to "_id"
	Columns     []ProjectedColumn
	Indexes     []IndexSpec
	RetentionAt string // optional timestamp field used for TTL expiry cleanup
}

// SchemaSpec is contributed passively by extensions to slot "datastore.schemas@1".
// Both initial/hot-swap preparation and the live cross-engine migrator consume it.
type SchemaSpec struct {
	// SequencePrefixes declares exact names and dynamic families ending in a colon.
	SequencePrefixes []string
	ID               string
	Order            int
	Suborder         int
	Collections      []CollectionSpec
	Seed             func(ctx context.Context, store Store) error
}

// SchemaSink collects extension persistence schemas during assembly.
type SchemaSink interface {
	AddSchema(SchemaSpec) error
}

// CollectionStats summarizes runtime collection cardinality and active indexes for diagnostics.
type CollectionStats struct {
	Name    string
	Count   int64
	Indexes []IndexInfo
}

// IndexInfo describes one physical index reported by Inspect.
type IndexInfo struct {
	Name   string
	Unique bool
	Keys   []string
}

// SequenceScanner streams an owner's high-water marks, including keys whose
// last record was deleted. The migration plan filters legacy unscoped names.
type SequenceScanner interface {
	ScanSequences(ctx context.Context, owner string, fn func(key string, value int64) error) error
}

// CollectionBatchPreparer is an optional engine capability for independent,
// uniquely named migration collections. On failure all work must drain before
// returning. Already prepared collections remain safe to retry.
type CollectionBatchPreparer interface {
	EnsureCollections(ctx context.Context, specs []CollectionSpec) error
}

// OnlineSnapshotter is an optional engine capability for non-blocking hot backups
// (e.g., SQLite online VACUUM INTO / WAL checkpoint snapshot).
type OnlineSnapshotter interface {
	ExportSnapshot(ctx context.Context, destPath string) error
}

// Backend is the low-level engine implementation instantiated by a pluggable Driver
// for one physical storage.Endpoint (SQLite file, PostgreSQL pool, or MongoDB database).
// system.datastore wraps Backend inside reference-counted EpochPools for zero-downtime hot-swaps.
type Backend interface {
	DriverName() string
	EndpointID() string
	EnsureCollection(ctx context.Context, spec CollectionSpec) error
	Collection(owner, name string) Collection
	WithinTx(ctx context.Context, owner string, fn func(txCtx context.Context) error) error
	NextSequence(ctx context.Context, owner, key string, step int64) (int64, error)
	EnsureSequenceAtLeast(ctx context.Context, owner, key string, floor int64) (int64, error)
	Inspect(ctx context.Context, name string) (CollectionStats, error)
	ListCollections(ctx context.Context) ([]string, error)
	ScanCollection(ctx context.Context, name string, batchSize int, fn func(batch []RawDoc) error) error
	UpsertRawBatch(ctx context.Context, name string, batch []RawDoc) error
	Ping(ctx context.Context) error
	Close(ctx context.Context) error
}

// DriverPlugin is contributed by pluggable engine extensions (datastore_sqlite,
// datastore_postgres, datastore_mongo) to passive slot "datastore.drivers@1".
type DriverPlugin struct {
	ID      string
	Drivers []string // canonical driver names handled (e.g. ["sqlite"], ["postgresql"], ["mongodb"])
	Open    func(ctx context.Context, ep storage.Endpoint) (Backend, error)
	Probe   func(ctx context.Context, ep storage.Endpoint) storage.ProbeResult
}

// DriverSink collects pluggable DataStore driver implementations during assembly.
type DriverSink interface {
	AddDriver(DriverPlugin) error
}
