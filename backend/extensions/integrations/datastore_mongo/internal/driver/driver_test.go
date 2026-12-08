package driver

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// assertNoBSONTypes recursively verifies that zero go.mongodb.org/mongo-driver/v2/bson
// types escape in any returned Document, map, slice, or struct field.
func assertNoBSONTypes(t *testing.T, v any, path string) {
	t.Helper()
	if v == nil {
		return
	}
	rt := reflect.TypeOf(v)
	if strings.Contains(rt.PkgPath(), "go.mongodb.org/mongo-driver") {
		t.Fatalf("BSON/driver type %s leaked at %s", rt.String(), path)
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Map:
		iter := rv.MapRange()
		for iter.Next() {
			assertNoBSONTypes(t, iter.Value().Interface(), path+"."+fmt.Sprint(iter.Key().Interface()))
		}
	case reflect.Slice, reflect.Array:
		if rv.Type().Elem().Kind() == reflect.Uint8 {
			return
		}
		for i := 0; i < rv.Len(); i++ {
			assertNoBSONTypes(t, rv.Index(i).Interface(), fmt.Sprintf("%s[%d]", path, i))
		}
	case reflect.Pointer:
		if !rv.IsNil() {
			assertNoBSONTypes(t, rv.Elem().Interface(), path)
		}
	}
}

func TestBSONCodecRoundTripAndNoTypeLeakage(t *testing.T) {
	t.Parallel()

	oid := bson.NewObjectID()
	now := time.Date(2026, 12, 8, 10, 30, 45, 123000000, time.UTC)
	dec128, err := bson.ParseDecimal128("42.75")
	if err != nil {
		t.Fatalf("ParseDecimal128: %v", err)
	}

	raw := bson.D{
		{Key: "_id", Value: oid},
		{Key: "int32Val", Value: int32(7)},
		{Key: "int64Val", Value: int64(9007199254740993)},
		{Key: "floatVal", Value: float64(3.14159)},
		{Key: "boolVal", Value: true},
		{Key: "strVal", Value: "hello"},
		{Key: "timeVal", Value: bson.NewDateTimeFromTime(now)},
		{Key: "binVal", Value: bson.Binary{Subtype: 0, Data: []byte{0xca, 0xfe, 0xba, 0xbe}}},
		{Key: "decVal", Value: dec128},
		{Key: "nestedD", Value: bson.D{{Key: "k", Value: oid}, {Key: "n", Value: int32(99)}}},
		{Key: "nestedM", Value: bson.M{"flag": true}},
		{Key: "arr", Value: bson.A{int32(1), oid, bson.D{{Key: "x", Value: "y"}}}},
		{Key: "nullVal", Value: nil},
	}

	doc := BSONToDoc(raw)
	assertNoBSONTypes(t, doc, "root")

	if doc["_id"] != oid.Hex() {
		t.Fatalf("_id = %v, want %s", doc["_id"], oid.Hex())
	}
	if doc["int32Val"] != int64(7) {
		t.Fatalf("int32Val = %T(%v), want int64(7)", doc["int32Val"], doc["int32Val"])
	}
	if doc["int64Val"] != int64(9007199254740993) {
		t.Fatalf("int64Val precision lost: %v", doc["int64Val"])
	}
	if doc["floatVal"] != float64(3.14159) || doc["boolVal"] != true || doc["strVal"] != "hello" {
		t.Fatalf("scalar mismatch: %+v", doc)
	}
	if gotTime, ok := doc["timeVal"].(time.Time); !ok || !gotTime.Equal(now) {
		t.Fatalf("timeVal = %T(%v), want %v", doc["timeVal"], doc["timeVal"], now)
	}
	if gotBin, ok := doc["binVal"].([]byte); !ok || string(gotBin) != string([]byte{0xca, 0xfe, 0xba, 0xbe}) {
		t.Fatalf("binVal = %T(%x), want cafebabe", doc["binVal"], doc["binVal"])
	}
	if doc["decVal"] != float64(42.75) {
		t.Fatalf("decVal = %v, want 42.75", doc["decVal"])
	}

	// Re-encode canonical Document -> BSON -> marshal -> unmarshal -> Document.
	reBSON, err := DocToBSON(doc)
	if err != nil {
		t.Fatalf("DocToBSON: %v", err)
	}
	wire, err := bson.Marshal(reBSON)
	if err != nil {
		t.Fatalf("bson.Marshal: %v", err)
	}
	var decoded bson.D
	if err := bson.Unmarshal(wire, &decoded); err != nil {
		t.Fatalf("bson.Unmarshal: %v", err)
	}
	back := BSONToDoc(decoded)
	assertNoBSONTypes(t, back, "roundtrip")
	if back["int64Val"] != int64(9007199254740993) || back["_id"] != oid.Hex() {
		t.Fatalf("roundtrip mismatch: %+v", back)
	}
}

func TestCompileFilterOffline(t *testing.T) {
	t.Parallel()

	t.Run("all operators", func(t *testing.T) {
		f := datastore.And(
			datastore.Eq("status", "active"),
			datastore.Ne("deleted", true),
			datastore.Gt("score", 10),
			datastore.Gte("rank", 1),
			datastore.Lt("errors", 5),
			datastore.Lte("retries", 3),
			datastore.In("tags", []string{"go", "mongo"}),
			datastore.Nin("blocked", []string{}),
			datastore.Exists("email", true),
			datastore.Contains("title", "a+b(c)", true),
			datastore.Prefix("slug", "vid_", false),
			datastore.Regex("code", "^[A-Z]+$", true),
			datastore.ElemMatch("items", datastore.And(datastore.Eq("sku", "x"), datastore.Gte("qty", 2))),
			datastore.ElemMatch("scores", datastore.And(datastore.Gte("", 80), datastore.Lt("", 90))),
			datastore.FieldCmp("spent", datastore.OpLt, "budget"),
			datastore.Or(datastore.Eq("tier", "pro"), datastore.Eq("tier", "vip")),
			datastore.Not(datastore.Eq("banned", true)),
		)
		compiled, err := CompileFilter(f)
		if err != nil {
			t.Fatalf("CompileFilter: %v", err)
		}
		if len(compiled) != 1 || compiled[0].Key != "$and" {
			t.Fatalf("expected top-level $and, got %v", compiled)
		}
		parts := compiled[0].Value.(bson.A)
		if len(parts) != 17 {
			t.Fatalf("expected 17 $and clauses, got %d", len(parts))
		}
		raw, err := bson.MarshalExtJSON(compiled, false, false)
		if err != nil {
			t.Fatalf("MarshalExtJSON: %v", err)
		}
		s := string(raw)
		for _, op := range []string{"$eq", "$ne", "$gt", "$gte", "$lt", "$lte", "$in", "$nin", "$exists", "$regex", "$options", "$elemMatch", "$expr", "$and", "$or", "$nor"} {
			if !strings.Contains(s, `"`+op+`"`) {
				t.Fatalf("compiled filter missing operator %s in %s", op, s)
			}
		}
		if !strings.Contains(s, `a\\+b\\(c\\)`) {
			t.Fatalf("Contains did not escape regex metacharacters in %s", s)
		}
	})

	t.Run("rejects unsafe field paths and unknown ops", func(t *testing.T) {
		badFilters := []datastore.Filter{
			datastore.Eq("$where", "true"),
			datastore.Eq("bad..path", 1),
			{Op: datastore.OpExists, Field: "flag", Value: "not-bool"},
			{Op: datastore.OpElemMatch, Field: "items"},
			datastore.FieldCmp("a", datastore.OpIn, "b"),
			{Op: datastore.CmpOp("bogus"), Field: "a"},
		}
		for i, bf := range badFilters {
			if _, err := CompileFilter(bf); !errors.Is(err, datastore.ErrInvalidQuery) {
				t.Fatalf("case %d: expected ErrInvalidQuery, got %v", i, err)
			}
		}
	})
}

func TestCompileMutationOffline(t *testing.T) {
	t.Parallel()

	type nestedMeta struct {
		DisplayName string `store:"displayName"`
	}

	m := datastore.NewMutation().
		Set("meta", nestedMeta{DisplayName: "Alice"}).
		SetOnInsert("createdBy", "sys").
		Unset("legacy").
		Inc("views", 3).
		Max("peak", 100).
		Min("floor", 5).
		Push("events", "e1").
		PushCapped("events", -10, "e2").
		AddToSet("tags", "a", "b").
		AddToSet("tags", "c").
		Pull("oldTags", "deprecated").
		PullFilter("items", datastore.Eq("expired", true))

	compiled, err := CompileMutation(m)
	if err != nil {
		t.Fatalf("CompileMutation: %v", err)
	}
	raw, err := bson.MarshalExtJSON(compiled, false, false)
	if err != nil {
		t.Fatalf("MarshalExtJSON: %v", err)
	}
	s := string(raw)
	for _, op := range []string{"$set", "$setOnInsert", "$unset", "$inc", "$max", "$min", "$push", "$each", "$slice", "$addToSet", "$pull", "displayName"} {
		if !strings.Contains(s, `"`+op+`"`) {
			t.Fatalf("compiled mutation missing %s in %s", op, s)
		}
	}

	if _, err := CompileMutation(datastore.NewMutation()); !errors.Is(err, datastore.ErrInvalidQuery) {
		t.Fatalf("expected ErrInvalidQuery for empty mutation, got %v", err)
	}
}

func TestCompileGroupPipelineAndIndexOffline(t *testing.T) {
	t.Parallel()

	pipe, err := CompileGroupPipeline(datastore.GroupQuery{
		Match:      datastore.Eq("status", "published"),
		UnwindPath: "tags",
		PostMatch:  datastore.Ne("tags", "muted"),
		GroupBy:    []string{"tags"},
		Metrics: []datastore.GroupMetric{
			{As: "count", Func: datastore.AggCount},
			{As: "totalSpent", Func: datastore.AggSum, Field: "spent"},
			{As: "minSpent", Func: datastore.AggMin, Field: "spent"},
			{As: "maxSpent", Func: datastore.AggMax, Field: "spent"},
			{As: "avgSpent", Func: datastore.AggAvg, Field: "spent"},
		},
		Having: datastore.Gte("count", 2),
		Sort:   []datastore.SortField{datastore.Desc("count"), datastore.Asc("tags")},
		Skip:   1,
		Limit:  10,
	})
	if err != nil {
		t.Fatalf("CompileGroupPipeline: %v", err)
	}
	raw, err := bson.MarshalExtJSON(bson.D{{Key: "pipeline", Value: pipe}}, false, false)
	if err != nil {
		t.Fatalf("MarshalExtJSON: %v", err)
	}
	s := string(raw)
	for _, stage := range []string{"$match", "$unwind", "$group", "$sum", "$min", "$max", "$avg", "$set", "$sort", "$skip", "$limit"} {
		if !strings.Contains(s, `"`+stage+`"`) {
			t.Fatalf("compiled pipeline missing %s in %s", stage, s)
		}
	}

	ci, err := compileIndex(datastore.IndexSpec{
		Name:   "idx_tenant_email_active",
		Keys:   []datastore.IndexKey{datastore.AscKey("tenantId"), datastore.DescKey("createdAt"), datastore.MultikeyKey("tags")},
		Unique: true,
		PartialFilter: datastore.And(
			datastore.Eq("status", "active"),
			datastore.Exists("email", true),
		),
		ExpireAfter: 24 * time.Hour,
	}, false)
	if err != nil {
		t.Fatalf("compileIndex: %v", err)
	}
	if len(ci.keys) != 3 || ci.keys[1].Value != int32(-1) || ci.keys[2].Value != int32(1) {
		t.Fatalf("unexpected compiled index keys: %+v", ci.keys)
	}
	if ci.expireAfterSeconds == nil || *ci.expireAfterSeconds != 86400 {
		t.Fatalf("unexpected expireAfterSeconds: %v", ci.expireAfterSeconds)
	}

	// Verify equivalence handles shorthand partial filter equality and float64 key directions.
	ttl := int32(86400)
	existing := rawIndexDoc{
		Name:   "legacy_alias_name",
		Key:    bson.D{{Key: "tenantId", Value: float64(1)}, {Key: "createdAt", Value: int64(-1)}, {Key: "tags", Value: int32(1)}},
		Unique: true,
		Partial: bson.D{
			{Key: "status", Value: "active"},
			{Key: "email", Value: bson.D{{Key: "$exists", Value: true}}},
		},
		ExpireAfterSeconds: &ttl,
	}
	if !indexEquivalent(existing, ci) {
		t.Fatal("expected indexEquivalent to match shorthand partial filter and numeric direction variants")
	}
}

func TestTLSAndEndpointParsingOffline(t *testing.T) {
	t.Parallel()

	caPEM, certPEM, keyPEM := generateTestCertPair(t)

	// Raw PEM CA + mTLS
	cfg1, err := parseEndpoint(storage.Endpoint{
		ID:          "raw-pem",
		URI:         "mongodb://127.0.0.1:27017",
		Database:    "appdb",
		Username:    "user",
		Password:    "pass",
		TLSCA:       string(caPEM),
		TLSCert:     string(certPEM),
		TLSKey:      string(keyPEM),
		MaxPoolSize: 25,
		Timeout:     "3s",
	}, true)
	if err != nil {
		t.Fatalf("parseEndpoint raw PEM: %v", err)
	}
	if cfg1.clientOpts.TLSConfig == nil || cfg1.clientOpts.TLSConfig.RootCAs == nil || len(cfg1.clientOpts.TLSConfig.Certificates) != 1 {
		t.Fatalf("expected full TLS config for raw PEM")
	}

	// Base64 PEM CA-only + URI database fallback
	cfg2, err := parseEndpoint(storage.Endpoint{
		ID:    "b64-pem",
		URI:   "mongodb://127.0.0.1:27017/fromuri",
		TLSCA: base64.StdEncoding.EncodeToString(caPEM),
	}, true)
	if err != nil {
		t.Fatalf("parseEndpoint base64 PEM: %v", err)
	}
	if cfg2.database != "fromuri" || cfg2.clientOpts.TLSConfig == nil || cfg2.clientOpts.TLSConfig.RootCAs == nil {
		t.Fatalf("unexpected cfg2: db=%q tls=%v", cfg2.database, cfg2.clientOpts.TLSConfig)
	}

	// Invalid configs
	for name, ep := range map[string]storage.Endpoint{
		"missing uri":        {ID: "bad1", Database: "db"},
		"missing db":         {ID: "bad2", URI: "mongodb://127.0.0.1:27017"},
		"half auth":          {ID: "bad3", URI: "mongodb://127.0.0.1:27017", Database: "db", Username: "u"},
		"bad timeout":        {ID: "bad4", URI: "mongodb://127.0.0.1:27017", Database: "db", Timeout: "nope"},
		"half tls keypair":   {ID: "bad5", URI: "mongodb://127.0.0.1:27017", Database: "db", TLSCert: string(certPEM)},
		"corrupt tls payload":{ID: "bad6", URI: "mongodb://127.0.0.1:27017", Database: "db", TLSCA: "not-valid-base64!!!"},
	} {
		if _, err := parseEndpoint(ep, true); err == nil {
			t.Fatalf("%s: expected error, got nil", name)
		}
	}
}

func generateTestCertPair(t *testing.T) (caPEM, certPEM, keyPEM []byte) {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "dokidoki-test"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatalf("CreateCertificate: %v", err)
	}
	keyDER, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		t.Fatalf("MarshalECPrivateKey: %v", err)
	}
	certBlock := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyBlock := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	return certBlock, certBlock, keyBlock
}

// --- Live MongoDB 8.0 Integration Suite ---

func openTestBackend(t *testing.T) (*Backend, string) {
	t.Helper()
	uri := strings.TrimSpace(os.Getenv("DOKIDOKI_TEST_MONGODB_URI"))
	if uri == "" {
		return nil, ""
	}
	dbName := "dd_mongo_drv_" + datastore.NewID()
	ep := storage.Endpoint{
		ID:          "test-mongo-" + dbName,
		Driver:      "mongodb",
		Kind:        storage.KindDocument,
		Locality:    storage.LocalityNetworkShared,
		URI:         uri,
		Database:    dbName,
		MaxPoolSize: 32,
		Timeout:     "5s",
	}
	be, err := Open(context.Background(), ep)
	if err != nil {
		t.Fatalf("Open live MongoDB (%s): %v", uri, err)
	}
	mb := be.(*Backend)
	t.Cleanup(func() {
		dropCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if !mb.closed.Load() {
			if err := mb.db.Drop(dropCtx); err != nil {
				t.Errorf("drop test db %s: %v", dbName, err)
			}
			if err := mb.Close(dropCtx); err != nil {
				t.Errorf("close backend %s: %v", dbName, err)
			}
		} else {
			// Backend was explicitly closed by the test; clean up database via a short-lived client.
			if cfg, parseErr := parseEndpoint(ep, true); parseErr == nil {
				if cli, connErr := mongo.Connect(cfg.clientOpts); connErr == nil {
					if dropErr := cli.Database(dbName).Drop(dropCtx); dropErr != nil {
						t.Errorf("drop closed test db %s: %v", dbName, dropErr)
					}
					if discErr := cli.Disconnect(dropCtx); discErr != nil {
						t.Errorf("disconnect cleanup client: %v", discErr)
					}
				}
			}
		}
	})
	return mb, uri
}

type liveItem struct {
	SKU string `store:"sku"`
	Qty int64  `store:"qty"`
}

type liveRecord struct {
	ID        string            `store:"_id,omitempty"`
	TenantID  string            `store:"tenantId"`
	Email     string            `store:"email,omitempty"`
	Status    string            `store:"status"`
	Title     string            `store:"title"`
	Tags      []string          `store:"tags,omitempty"`
	Scores    []int64           `store:"scores,omitempty"`
	Items     []liveItem        `store:"items,omitempty"`
	Score     int64             `store:"score"`
	Budget    int64             `store:"budget"`
	Spent     int64             `store:"spent"`
	Ratio     float64           `store:"ratio"`
	Active    bool              `store:"active"`
	Labels    map[string]string `store:"labels,omitempty"`
	RawBlob   []byte            `store:"rawBlob,omitempty"`
	CreatedAt time.Time         `store:"createdAt"`
	ExpiresAt *time.Time        `store:"expiresAt,omitempty"`
	Version   int64             `store:"version"`
}

func TestLiveCRUDIndexesQueriesAndLegacyObjectID(t *testing.T) {
	mb, uri := openTestBackend(t)
	if mb == nil {
		t.Log("DOKIDOKI_TEST_MONGODB_URI unset; skipping live MongoDB CRUD test")
		return
	}
	ctx := context.Background()

	// 1. EnsureCollection with compound, partial-unique, multikey, and TTL indexes + idempotency.
	spec := datastore.CollectionSpec{
		Name:        "accounts",
		RetentionAt: "expiresAt",
		Indexes: []datastore.IndexSpec{
			{
				Name:   "idx_tenant_email_active",
				Keys:   []datastore.IndexKey{datastore.AscKey("tenantId"), datastore.AscKey("email")},
				Unique: true,
				PartialFilter: datastore.And(
					datastore.Eq("status", "active"),
					datastore.Exists("email", true),
				),
			},
			{
				Name: "idx_tenant_created",
				Keys: []datastore.IndexKey{datastore.AscKey("tenantId"), datastore.DescKey("createdAt")},
			},
			{
				Name: "idx_tags_multikey",
				Keys: []datastore.IndexKey{datastore.MultikeyKey("tags")},
			},
			{
				Name:        "idx_created_ttl",
				Keys:        []datastore.IndexKey{datastore.AscKey("createdAt")},
				ExpireAfter: 365 * 24 * time.Hour,
			},
		},
	}
	if err := mb.EnsureCollection(ctx, spec); err != nil {
		t.Fatalf("EnsureCollection #1: %v", err)
	}
	// Second EnsureCollection must be completely idempotent (even with renamed index spec).
	specRenamed := spec
	specRenamed.Indexes = slices.Clone(spec.Indexes)
	specRenamed.Indexes[0].Name = "renamed_same_index"
	if err := mb.EnsureCollection(ctx, specRenamed); err != nil {
		t.Fatalf("EnsureCollection #2 (idempotent): %v", err)
	}

	col := mb.Collection("domains.accounts", "accounts")
	now := time.Date(2026, 12, 8, 12, 0, 0, 456000000, time.UTC)

	rec1 := liveRecord{
		ID:        "acc-1",
		TenantID:  "t1",
		Email:     "alice@example.com",
		Status:    "active",
		Title:     "Hello DokiDoki World",
		Tags:      []string{"anime", "go"},
		Scores:    []int64{40, 85, 95},
		Items:     []liveItem{{SKU: "sword", Qty: 1}, {SKU: "potion", Qty: 5}},
		Score:     9007199254740993,
		Budget:    500,
		Spent:     200,
		Ratio:     0.75,
		Active:    true,
		Labels:    map[string]string{"tier": "gold"},
		RawBlob:   []byte{0xde, 0xad, 0xbe, 0xef},
		CreatedAt: now,
		Version:   1,
	}
	if err := col.InsertOne(ctx, rec1); err != nil {
		t.Fatalf("InsertOne rec1: %v", err)
	}

	// Partial-unique enforcement: duplicate active email rejected with ErrDuplicateKey.
	dupActive := rec1
	dupActive.ID = "acc-dup"
	if err := col.InsertOne(ctx, dupActive); !errors.Is(err, datastore.ErrDuplicateKey) {
		t.Fatalf("expected ErrDuplicateKey for duplicate active email, got %v", err)
	}

	// Partial-unique allows same email when status != "active".
	recArchived1 := liveRecord{
		ID: "acc-2", TenantID: "t1", Email: "alice@example.com", Status: "archived",
		Title: "Archived Copy 1", Tags: []string{"manga"}, Scores: []int64{10, 20},
		Items: []liveItem{{SKU: "potion", Qty: 1}}, Score: 50, Budget: 100, Spent: 120,
		CreatedAt: now.Add(time.Second), Version: 1,
	}
	recArchived2 := liveRecord{
		ID: "acc-3", TenantID: "t1", Email: "alice@example.com", Status: "archived",
		Title: "Archived Copy 2", Tags: []string{"anime", "art"}, Scores: []int64{82},
		Items: []liveItem{{SKU: "shield", Qty: 3}}, Score: 80, Budget: 300, Spent: 150,
		CreatedAt: now.Add(2 * time.Second), Version: 1,
	}
	if err := col.InsertMany(ctx, []any{recArchived1, recArchived2}, true); err != nil {
		t.Fatalf("InsertMany archived records: %v", err)
	}

	// Exact type round-trip check.
	var got liveRecord
	if err := col.FindOne(ctx, datastore.Eq("_id", "acc-1"), datastore.FindOneOptions{}, &got); err != nil {
		t.Fatalf("FindOne acc-1: %v", err)
	}
	if got.Score != 9007199254740993 || got.Ratio != 0.75 || !got.Active || !got.CreatedAt.Equal(now) || string(got.RawBlob) != string(rec1.RawBlob) {
		t.Fatalf("exact round-trip mismatch: %+v", got)
	}

	// Verify ErrNotFound on missing document.
	if err := col.FindOne(ctx, datastore.Eq("_id", "nonexistent"), datastore.FindOneOptions{}, &got); !errors.Is(err, datastore.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}

	// Query tests: $in on array, ElemMatch (sub-doc & scalar), FieldCmp, Contains/Prefix/Regex, Not.
	var found []liveRecord
	err := col.Find(ctx, datastore.And(
		datastore.In("tags", []string{"anime"}),
		datastore.FieldCmp("spent", datastore.OpLt, "budget"),
		datastore.ElemMatch("scores", datastore.And(datastore.Gte("", 80), datastore.Lt("", 90))),
	), datastore.FindOptions{Sort: []datastore.SortField{datastore.Asc("_id")}}, &found)
	if err != nil {
		t.Fatalf("Find combined: %v", err)
	}
	if len(found) != 2 || found[0].ID != "acc-1" || found[1].ID != "acc-3" {
		t.Fatalf("unexpected combined find results: %+v", found)
	}

	// ElemMatch on sub-document array.
	var subMatched []liveRecord
	if err := col.Find(ctx, datastore.ElemMatch("items", datastore.And(datastore.Eq("sku", "potion"), datastore.Gte("qty", 5))), datastore.FindOptions{}, &subMatched); err != nil {
		t.Fatalf("Find ElemMatch sub-doc: %v", err)
	}
	if len(subMatched) != 1 || subMatched[0].ID != "acc-1" {
		t.Fatalf("expected only acc-1 for ElemMatch sub-doc, got %+v", subMatched)
	}

	// Contains (case-insensitive), Prefix, Regex, Not ($nor), Projection, Skip/Limit.
	cnt, err := col.Count(ctx, datastore.And(
		datastore.Contains("title", "dokidoki", true),
		datastore.Prefix("title", "Hello", false),
		datastore.Regex("title", "world$", true),
		datastore.Not(datastore.Eq("status", "archived")),
	))
	if err != nil || cnt != 1 {
		t.Fatalf("Count regex/not = (%d, %v), want (1, nil)", cnt, err)
	}

	var projected datastore.Document
	if err := col.FindOne(ctx, datastore.Eq("_id", "acc-1"), datastore.FindOneOptions{Projection: []string{"title", "score"}}, &projected); err != nil {
		t.Fatalf("FindOne projected: %v", err)
	}
	assertNoBSONTypes(t, projected, "projected")
	if projected["title"] != "Hello DokiDoki World" || projected["score"] != int64(9007199254740993) {
		t.Fatalf("unexpected projected doc: %+v", projected)
	}
	if _, hasEmail := projected["email"]; hasEmail {
		t.Fatalf("projection leaked unrequested field email: %+v", projected)
	}

	// Mutations: UpdateOne, UpdateMany, Push/PushCapped, AddToSet, Pull, PullFilter, Max, Min, Unset.
	ur, err := col.UpdateOne(ctx, datastore.Eq("_id", "acc-1"), datastore.NewMutation().
		Inc("spent", 25).
		Max("budget", 600).
		Min("ratio", 0.5).
		AddToSet("tags", "go", "rust").
		PushCapped("scores", -3, 100).
		PullFilter("items", datastore.Eq("sku", "sword")).
		Unset("labels"), false)
	if err != nil || ur.Matched != 1 || ur.Modified != 1 {
		t.Fatalf("UpdateOne = (%+v, %v)", ur, err)
	}
	var afterMut liveRecord
	if err := col.FindOne(ctx, datastore.Eq("_id", "acc-1"), datastore.FindOneOptions{}, &afterMut); err != nil {
		t.Fatalf("FindOne afterMut: %v", err)
	}
	if afterMut.Spent != 225 || afterMut.Budget != 600 || afterMut.Ratio != 0.5 ||
		!slices.Equal(afterMut.Tags, []string{"anime", "go", "rust"}) ||
		!slices.Equal(afterMut.Scores, []int64{85, 95, 100}) ||
		len(afterMut.Items) != 1 || afterMut.Items[0].SKU != "potion" || len(afterMut.Labels) != 0 {
		t.Fatalf("mutation verification mismatch: %+v", afterMut)
	}

	// UpdateOne upsert without _id in filter creates a string _id automatically.
	upRes, err := col.UpdateOne(ctx, datastore.Eq("title", "Upserted Item"), datastore.NewMutation().
		Set("status", "draft").
		SetOnInsert("tenantId", "t2").
		Inc("score", 11), true)
	if err != nil || upRes.Upserted != 1 {
		t.Fatalf("UpdateOne upsert = (%+v, %v)", upRes, err)
	}
	var upDoc datastore.Document
	if err := col.FindOne(ctx, datastore.Eq("title", "Upserted Item"), datastore.FindOneOptions{}, &upDoc); err != nil {
		t.Fatalf("FindOne upserted: %v", err)
	}
	assertNoBSONTypes(t, upDoc, "upserted")
	if idStr, ok := upDoc["_id"].(string); !ok || idStr == "" {
		t.Fatalf("expected string _id on upserted doc, got %T(%v)", upDoc["_id"], upDoc["_id"])
	}

	// UpdateMany, ReplaceOne, FindOneAndReplace, FindOneAndDelete, BulkWrite, DeleteOne/Many.
	um, err := col.UpdateMany(ctx, datastore.Eq("status", "archived"), datastore.NewMutation().Pull("tags", "art"))
	if err != nil || um.Matched != 2 || um.Modified != 1 {
		t.Fatalf("UpdateMany = (%+v, %v)", um, err)
	}

	repRes, err := col.ReplaceOne(ctx, datastore.Eq("_id", "acc-2"), liveRecord{
		ID: "acc-2", TenantID: "t1", Status: "replaced", Title: "Replaced Title", Score: 77, CreatedAt: now,
	}, false)
	if err != nil || repRes.Matched != 1 || repRes.Modified != 1 {
		t.Fatalf("ReplaceOne = (%+v, %v)", repRes, err)
	}

	var replacedAfter liveRecord
	if err := col.FindOneAndReplace(ctx, datastore.Eq("_id", "acc-2"), liveRecord{
		TenantID: "t1", Status: "replaced2", Title: "Replaced Again", Score: 88, CreatedAt: now,
	}, datastore.FindOneAndUpdateOptions{ReturnAfter: true}, &replacedAfter); err != nil {
		t.Fatalf("FindOneAndReplace: %v", err)
	}
	if replacedAfter.ID != "acc-2" || replacedAfter.Score != 88 {
		t.Fatalf("unexpected FindOneAndReplace result: %+v", replacedAfter)
	}

	var deletedDoc liveRecord
	if err := col.FindOneAndDelete(ctx, datastore.Eq("_id", "acc-2"), datastore.FindOneOptions{}, &deletedDoc); err != nil {
		t.Fatalf("FindOneAndDelete: %v", err)
	}
	if deletedDoc.ID != "acc-2" {
		t.Fatalf("unexpected FindOneAndDelete result: %+v", deletedDoc)
	}

	bulkRes, err := col.BulkWrite(ctx, []datastore.BulkOp{
		{Kind: datastore.BulkInsert, Doc: liveRecord{ID: "bulk-1", TenantID: "tb", Status: "ok", Score: 1, CreatedAt: now}},
		{Kind: datastore.BulkUpdateOne, Filter: datastore.Eq("_id", "bulk-1"), Mutation: datastore.NewMutation().Inc("score", 9)},
		{Kind: datastore.BulkReplaceOne, Filter: datastore.Eq("_id", "bulk-2"), Doc: liveRecord{ID: "bulk-2", TenantID: "tb", Status: "ok", Score: 2, CreatedAt: now}, Upsert: true},
		{Kind: datastore.BulkDeleteOne, Filter: datastore.Eq("_id", "bulk-1")},
	}, true)
	if err != nil || bulkRes.Inserted != 1 || bulkRes.Modified != 1 || bulkRes.Upserted != 1 || bulkRes.Deleted != 1 {
		t.Fatalf("BulkWrite = (%+v, %v)", bulkRes, err)
	}
	delN, err := col.DeleteOne(ctx, datastore.Eq("_id", "bulk-2"))
	if err != nil || delN != 1 {
		t.Fatalf("DeleteOne = (%d, %v)", delN, err)
	}
	delManyN, err := col.DeleteMany(ctx, datastore.Eq("status", "draft"))
	if err != nil || delManyN != 1 {
		t.Fatalf("DeleteMany = (%d, %v)", delManyN, err)
	}

	// Inspect & ListCollections.
	stats, err := mb.Inspect(ctx, "accounts")
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	if stats.Name != "accounts" || stats.Count != 2 || len(stats.Indexes) < 5 {
		t.Fatalf("unexpected Inspect stats: %+v", stats)
	}
	cols, err := mb.ListCollections(ctx)
	if err != nil || !slices.Contains(cols, "accounts") {
		t.Fatalf("ListCollections = (%v, %v)", cols, err)
	}

	// Legacy native bson.ObjectID document read via driver must convert ObjectID -> hex string.
	legacyOID := bson.NewObjectID()
	if _, err := mb.db.Collection("legacy_oids").InsertOne(ctx, bson.D{
		{Key: "_id", Value: legacyOID},
		{Key: "ref", Value: legacyOID},
		{Key: "label", Value: "native-oid"},
	}); err != nil {
		t.Fatalf("insert native ObjectID doc: %v", err)
	}
	var legacyDoc datastore.Document
	if err := mb.Collection("domains.legacy", "legacy_oids").FindOne(ctx, datastore.Eq("label", "native-oid"), datastore.FindOneOptions{}, &legacyDoc); err != nil {
		t.Fatalf("FindOne legacy_oids: %v", err)
	}
	assertNoBSONTypes(t, legacyDoc, "legacy_oid")
	if legacyDoc["_id"] != legacyOID.Hex() || legacyDoc["ref"] != legacyOID.Hex() {
		t.Fatalf("ObjectID not converted to hex: %+v", legacyDoc)
	}

	// Probe live & unreachable endpoints.
	okProbe := Probe(ctx, storage.Endpoint{ID: "live-ok", Driver: "mongodb", Kind: storage.KindDocument, URI: uri, Database: mb.database, Timeout: "5s"})
	if !okProbe.Reachable || okProbe.Error != "" || okProbe.Details["database"] != mb.database {
		t.Fatalf("expected reachable probe, got %+v", okProbe)
	}

	// Bind an ephemeral port and close it immediately to get a guaranteed refused port.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen: %v", err)
	}
	closedAddr := ln.Addr().String()
	if err := ln.Close(); err != nil {
		t.Fatalf("ln.Close: %v", err)
	}
	badProbe := Probe(ctx, storage.Endpoint{
		ID:      "dead-mongo",
		Driver:  "mongodb",
		Kind:    storage.KindDocument,
		URI:     "mongodb://" + closedAddr + "/?directConnection=true",
		Timeout: "300ms",
	})
	if badProbe.Reachable || badProbe.Error == "" {
		t.Fatalf("expected unreachable probe on closed port, got %+v", badProbe)
	}
}

func TestLiveFindOneAndUpdateUpsertAndConcurrentCAS(t *testing.T) {
	mb, _ := openTestBackend(t)
	if mb == nil {
		t.Log("DOKIDOKI_TEST_MONGODB_URI unset; skipping live CAS test")
		return
	}
	ctx := context.Background()
	col := mb.Collection("domains.cas", "cas_counters")

	// Atomic upsert via FindOneAndUpdate with ReturnAfter=true.
	var seeded liveRecord
	if err := col.FindOneAndUpdate(
		ctx,
		datastore.Eq("_id", "counter-1"),
		datastore.NewMutation().
			SetOnInsert("tenantId", "t1").
			SetOnInsert("status", "ready").
			Set("version", int64(0)).
			Set("score", int64(0)),
		datastore.FindOneAndUpdateOptions{Upsert: true, ReturnAfter: true},
		&seeded,
	); err != nil {
		t.Fatalf("FindOneAndUpdate upsert: %v", err)
	}
	if seeded.ID != "counter-1" || seeded.TenantID != "t1" || seeded.Version != 0 {
		t.Fatalf("unexpected seeded doc: %+v", seeded)
	}

	// 20 concurrent goroutines performing optimistic CAS increments via FindOneAndUpdate.
	const workers = 20
	var wg sync.WaitGroup
	var errCount atomic.Int64
	start := make(chan struct{})

	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for {
				var cur liveRecord
				if err := col.FindOne(ctx, datastore.Eq("_id", "counter-1"), datastore.FindOneOptions{}, &cur); err != nil {
					errCount.Add(1)
					return
				}
				var updated liveRecord
				err := col.FindOneAndUpdate(
					ctx,
					datastore.And(datastore.Eq("_id", "counter-1"), datastore.Eq("version", cur.Version)),
					datastore.NewMutation().Inc("version", int64(1)).Inc("score", int64(10)),
					datastore.FindOneAndUpdateOptions{ReturnAfter: true},
					&updated,
				)
				if errors.Is(err, datastore.ErrNotFound) {
					continue // CAS contention; retry with latest version
				}
				if err != nil {
					errCount.Add(1)
					return
				}
				if updated.Version != cur.Version+1 {
					errCount.Add(1)
				}
				return
			}
		}()
	}
	close(start)
	wg.Wait()

	if errCount.Load() != 0 {
		t.Fatalf("concurrent CAS encountered %d errors", errCount.Load())
	}

	var finalDoc liveRecord
	if err := col.FindOne(ctx, datastore.Eq("_id", "counter-1"), datastore.FindOneOptions{}, &finalDoc); err != nil {
		t.Fatalf("FindOne final: %v", err)
	}
	if finalDoc.Version != workers || finalDoc.Score != workers*10 {
		t.Fatalf("CAS lost update: version=%d score=%d, want %d/%d", finalDoc.Version, finalDoc.Score, workers, workers*10)
	}
}

func TestLiveAggregateGroupWithUnwind(t *testing.T) {
	mb, _ := openTestBackend(t)
	if mb == nil {
		t.Log("DOKIDOKI_TEST_MONGODB_URI unset; skipping live AggregateGroup test")
		return
	}
	ctx := context.Background()
	col := mb.Collection("domains.analytics", "orders")

	docs := []any{
		datastore.Document{"_id": "o1", "status": "paid", "region": "us", "tags": []any{"anime", "manga"}, "spent": int64(200)},
		datastore.Document{"_id": "o2", "status": "paid", "region": "us", "tags": []any{"anime", "art"}, "spent": int64(100)},
		datastore.Document{"_id": "o3", "status": "paid", "region": "jp", "tags": []any{"anime"}, "spent": int64(300)},
		datastore.Document{"_id": "o4", "status": "cancelled", "region": "us", "tags": []any{"anime"}, "spent": int64(999)},
	}
	if err := col.InsertMany(ctx, docs, true); err != nil {
		t.Fatalf("InsertMany: %v", err)
	}

	// Single-key GroupBy with UnwindPath + PostMatch + Having + Sort + Metrics.
	var rows []datastore.Document
	if err := col.AggregateGroup(ctx, datastore.GroupQuery{
		Match:      datastore.Eq("status", "paid"),
		UnwindPath: "tags",
		PostMatch:  datastore.Ne("tags", "art"),
		GroupBy:    []string{"tags"},
		Metrics: []datastore.GroupMetric{
			{As: "count", Func: datastore.AggCount},
			{As: "total", Func: datastore.AggSum, Field: "spent"},
			{As: "minSpent", Func: datastore.AggMin, Field: "spent"},
			{As: "maxSpent", Func: datastore.AggMax, Field: "spent"},
			{As: "avgSpent", Func: datastore.AggAvg, Field: "spent"},
		},
		Having: datastore.Gte("count", 1),
		Sort:   []datastore.SortField{datastore.Desc("count"), datastore.Asc("tags")},
	}, &rows); err != nil {
		t.Fatalf("AggregateGroup single-key: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("expected 2 rows (anime, manga), got %+v", rows)
	}
	assertNoBSONTypes(t, rows, "agg_rows")
	if rows[0]["tags"] != "anime" || rows[0]["_id"] != "anime" || rows[0]["count"] != int64(3) ||
		rows[0]["total"] != int64(600) || rows[0]["minSpent"] != int64(100) || rows[0]["maxSpent"] != int64(300) || rows[0]["avgSpent"] != float64(200) {
		t.Fatalf("unexpected anime row: %+v", rows[0])
	}
	if rows[1]["tags"] != "manga" || rows[1]["count"] != int64(1) || rows[1]["total"] != int64(200) {
		t.Fatalf("unexpected manga row: %+v", rows[1])
	}

	// Multi-key GroupBy with Skip/Limit.
	var multiRows []datastore.Document
	if err := col.AggregateGroup(ctx, datastore.GroupQuery{
		Match:      datastore.Eq("status", "paid"),
		UnwindPath: "tags",
		GroupBy:    []string{"region", "tags"},
		Metrics:    []datastore.GroupMetric{{As: "total", Func: datastore.AggSum, Field: "spent"}},
		Sort:       []datastore.SortField{datastore.Desc("total"), datastore.Asc("region"), datastore.Asc("tags")},
		Skip:       1,
		Limit:      2,
	}, &multiRows); err != nil {
		t.Fatalf("AggregateGroup multi-key: %v", err)
	}
	if len(multiRows) != 2 {
		t.Fatalf("expected 2 multi-key rows after skip/limit, got %+v", multiRows)
	}
	for _, r := range multiRows {
		if _, hasID := r["_id"]; hasID {
			t.Fatalf("multi-key group row leaked internal _id: %+v", r)
		}
	}
}

func TestLiveWithinTxCommitRollbackIsolationAndDetach(t *testing.T) {
	mb, _ := openTestBackend(t)
	if mb == nil {
		t.Log("DOKIDOKI_TEST_MONGODB_URI unset; skipping live WithinTx test")
		return
	}
	ctx := context.Background()

	if err := mb.EnsureCollection(ctx, datastore.CollectionSpec{Name: "tx_items"}); err != nil {
		t.Fatalf("EnsureCollection tx_items: %v", err)
	}
	if err := mb.EnsureCollection(ctx, datastore.CollectionSpec{Name: "other_items"}); err != nil {
		t.Fatalf("EnsureCollection other_items: %v", err)
	}

	ownerA := "domains.alpha"
	ownerB := "domains.beta"
	colA := mb.Collection(ownerA, "tx_items")
	colB := mb.Collection(ownerB, "other_items")

	// 1. Commit path (including nested same-owner WithinTx).
	if err := mb.WithinTx(ctx, ownerA, func(txCtx context.Context) error {
		if err := colA.InsertOne(txCtx, datastore.Document{"_id": "committed-1", "v": int64(1)}); err != nil {
			return err
		}
		return mb.WithinTx(txCtx, ownerA, func(nestedCtx context.Context) error {
			return colA.InsertOne(nestedCtx, datastore.Document{"_id": "committed-2", "v": int64(2)})
		})
	}); err != nil {
		t.Fatalf("WithinTx commit: %v", err)
	}
	if n, err := colA.Count(ctx, datastore.All()); err != nil || n != 2 {
		t.Fatalf("expected 2 committed docs, got (%d, %v)", n, err)
	}

	// 2. Rollback path + Cross-owner firewall + DetachOwner escape.
	sentinelErr := errors.New("intentional rollback")
	err := mb.WithinTx(ctx, ownerA, func(txCtx context.Context) error {
		if err := colA.InsertOne(txCtx, datastore.Document{"_id": "rolled-back", "v": int64(99)}); err != nil {
			return err
		}

		// Cross-owner WithinTx must fail with ErrCrossOwnerTransaction.
		if xErr := mb.WithinTx(txCtx, ownerB, func(context.Context) error { return nil }); !errors.Is(xErr, transaction.ErrCrossOwnerTransaction) {
			t.Errorf("cross-owner WithinTx err = %v, want ErrCrossOwnerTransaction", xErr)
		}
		// Cross-owner Collection write must fail with ErrCrossOwnerTransaction.
		if xErr := colB.InsertOne(txCtx, datastore.Document{"_id": "forbidden"}); !errors.Is(xErr, transaction.ErrCrossOwnerTransaction) {
			t.Errorf("cross-owner Collection.InsertOne err = %v, want ErrCrossOwnerTransaction", xErr)
		}
		// Cross-owner NextSequence must fail with ErrCrossOwnerTransaction.
		if _, xErr := mb.NextSequence(txCtx, ownerB, "seq-b", 1); !errors.Is(xErr, transaction.ErrCrossOwnerTransaction) {
			t.Errorf("cross-owner NextSequence err = %v, want ErrCrossOwnerTransaction", xErr)
		}

		// DetachOwner strips both owner and Mongo session so ownerB's write commits independently!
		detached := transaction.DetachOwner(txCtx)
		if dErr := colB.InsertOne(detached, datastore.Document{"_id": "detached-ok"}); dErr != nil {
			t.Errorf("detached write failed: %v", dErr)
		}

		return sentinelErr
	})
	if !errors.Is(err, sentinelErr) {
		t.Fatalf("WithinTx rollback err = %v, want sentinelErr", err)
	}

	// Verify ownerA's write rolled back while ownerB's detached write survived.
	var tmp datastore.Document
	if err := colA.FindOne(ctx, datastore.Eq("_id", "rolled-back"), datastore.FindOneOptions{}, &tmp); !errors.Is(err, datastore.ErrNotFound) {
		t.Fatalf("expected rolled-back doc not found, got %v", err)
	}
	if err := colB.FindOne(ctx, datastore.Eq("_id", "detached-ok"), datastore.FindOneOptions{}, &tmp); err != nil {
		t.Fatalf("expected detached-ok doc to survive outer rollback, got %v", err)
	}
}

func TestLiveSequencesScanUpsertBatchAndClose(t *testing.T) {
	mb, _ := openTestBackend(t)
	if mb == nil {
		t.Log("DOKIDOKI_TEST_MONGODB_URI unset; skipping live sequences/scan/close test")
		return
	}
	ctx := context.Background()

	// 1. Sequential NextSequence & EnsureSequenceAtLeast.
	v1, err := mb.NextSequence(ctx, "domains.seq", "user_uid", 1)
	if err != nil || v1 != 1 {
		t.Fatalf("NextSequence #1 = (%d, %v), want (1, nil)", v1, err)
	}
	v2, err := mb.NextSequence(ctx, "domains.seq", "user_uid", 4)
	if err != nil || v2 != 5 {
		t.Fatalf("NextSequence #2 = (%d, %v), want (5, nil)", v2, err)
	}
	floorHigh, err := mb.EnsureSequenceAtLeast(ctx, "domains.seq", "user_uid", 100)
	if err != nil || floorHigh != 100 {
		t.Fatalf("EnsureSequenceAtLeast(100) = (%d, %v), want (100, nil)", floorHigh, err)
	}
	floorLow, err := mb.EnsureSequenceAtLeast(ctx, "domains.seq", "user_uid", 50)
	if err != nil || floorLow != 100 {
		t.Fatalf("EnsureSequenceAtLeast(50) = (%d, %v), want (100, nil)", floorLow, err)
	}
	v3, err := mb.NextSequence(ctx, "domains.seq", "user_uid", 1)
	if err != nil || v3 != 101 {
		t.Fatalf("NextSequence #3 = (%d, %v), want (101, nil)", v3, err)
	}

	// Concurrent NextSequence on brand-new key across 20 goroutines.
	const seqWorkers = 20
	results := make([]int64, seqWorkers)
	var wg sync.WaitGroup
	var seqErrs atomic.Int64
	goCh := make(chan struct{})
	for i := range seqWorkers {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-goCh
			val, err := mb.NextSequence(ctx, "domains.seq", "concurrent_fresh", 1)
			if err != nil {
				seqErrs.Add(1)
				return
			}
			results[idx] = val
		}(i)
	}
	close(goCh)
	wg.Wait()
	if seqErrs.Load() != 0 {
		t.Fatalf("concurrent NextSequence errors = %d", seqErrs.Load())
	}
	slices.Sort(results)
	for i := range seqWorkers {
		if results[i] != int64(i+1) {
			t.Fatalf("expected contiguous 1..%d, got %v", seqWorkers, results)
		}
	}

	// Ensure internal _dokidoki_sequences is excluded from ListCollections.
	cols, err := mb.ListCollections(ctx)
	if err != nil {
		t.Fatalf("ListCollections: %v", err)
	}
	if slices.Contains(cols, sequencesCollection) {
		t.Fatalf("ListCollections unexpectedly included internal %s: %v", sequencesCollection, cols)
	}

	// 2. ScanCollection & UpsertRawBatch migration parity.
	srcCol := mb.Collection("domains.mig", "mig_src")
	exp := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	srcDocs := make([]any, 0, 25)
	for i := range 25 {
		srcDocs = append(srcDocs, datastore.Document{
			"_id":       fmt.Sprintf("doc-%02d", i),
			"seq":       int64(i),
			"big":       int64(9007199254740993) + int64(i),
			"blob":      []byte{byte(i), 0xaa},
			"expiresAt": exp,
		})
	}
	if err := srcCol.InsertMany(ctx, srcDocs, true); err != nil {
		t.Fatalf("InsertMany mig_src: %v", err)
	}

	var scanned []datastore.RawDoc
	var batchSizes []int
	if err := mb.ScanCollection(ctx, "mig_src", 7, func(batch []datastore.RawDoc) error {
		batchSizes = append(batchSizes, len(batch))
		for _, item := range batch {
			assertNoBSONTypes(t, item.Doc, "scan."+item.ID)
			scanned = append(scanned, item)
		}
		return nil
	}); err != nil {
		t.Fatalf("ScanCollection: %v", err)
	}
	if !slices.Equal(batchSizes, []int{7, 7, 7, 4}) || len(scanned) != 25 {
		t.Fatalf("unexpected scan batches=%v total=%d", batchSizes, len(scanned))
	}
	if scanned[0].ID != "doc-00" || scanned[24].ID != "doc-24" || scanned[0].ExpiresAt == nil || !scanned[0].ExpiresAt.Equal(exp) {
		t.Fatalf("unexpected scan ordering or expiresAt: first=%+v last=%+v", scanned[0], scanned[24])
	}

	if err := mb.UpsertRawBatch(ctx, "mig_dst", scanned); err != nil {
		t.Fatalf("UpsertRawBatch #1: %v", err)
	}
	// Modify one item and re-upsert to verify idempotent replace semantics.
	scanned[0].Doc["seq"] = int64(999)
	if err := mb.UpsertRawBatch(ctx, "mig_dst", scanned[:3]); err != nil {
		t.Fatalf("UpsertRawBatch #2: %v", err)
	}

	dstCol := mb.Collection("domains.mig", "mig_dst")
	if n, err := dstCol.Count(ctx, datastore.All()); err != nil || n != 25 {
		t.Fatalf("mig_dst count = (%d, %v), want (25, nil)", n, err)
	}
	var check0 datastore.Document
	if err := dstCol.FindOne(ctx, datastore.Eq("_id", "doc-00"), datastore.FindOneOptions{}, &check0); err != nil {
		t.Fatalf("FindOne mig_dst doc-00: %v", err)
	}
	if check0["seq"] != int64(999) || check0["big"] != int64(9007199254740993) {
		t.Fatalf("mig_dst doc-00 mismatch: %+v", check0)
	}

	// 3. Ping & Close idempotency + post-Close ErrUnavailable.
	if err := mb.Ping(ctx); err != nil {
		t.Fatalf("Ping while open: %v", err)
	}
	if err := mb.Close(ctx); err != nil {
		t.Fatalf("Close #1: %v", err)
	}
	if err := mb.Close(ctx); err != nil {
		t.Fatalf("Close #2 (idempotent): %v", err)
	}
	if err := mb.Ping(ctx); !errors.Is(err, datastore.ErrUnavailable) {
		t.Fatalf("Ping after Close = %v, want ErrUnavailable", err)
	}
	if _, err := dstCol.Count(ctx, datastore.All()); !errors.Is(err, datastore.ErrUnavailable) {
		t.Fatalf("Count after Close = %v, want ErrUnavailable", err)
	}
}

func TestLiveEnsureCollectionIndexConflictDetection(t *testing.T) {
	mb, _ := openTestBackend(t)
	if mb == nil {
		t.Log("DOKIDOKI_TEST_MONGODB_URI unset; skipping live index conflict test")
		return
	}
	ctx := context.Background()

	// Pre-create a non-unique index on `code` and verify EnsureCollection flags a conflicting unique requirement.
	if _, err := mb.db.Collection("conflicts").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "code", Value: 1}},
		Options: options.Index().SetName("idx_code"),
	}); err != nil {
		t.Fatalf("seed non-unique index: %v", err)
	}

	err := mb.EnsureCollection(ctx, datastore.CollectionSpec{
		Name: "conflicts",
		Indexes: []datastore.IndexSpec{
			{Name: "idx_code", Keys: []datastore.IndexKey{datastore.AscKey("code")}, Unique: true},
		},
	})
	if err == nil {
		t.Fatal("expected error when conflicting non-unique index already exists")
	}
}
