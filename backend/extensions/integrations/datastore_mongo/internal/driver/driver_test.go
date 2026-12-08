package driver

import (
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
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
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

func TestClassifySequenceInitErrInsideSessionReturnsSequenceRace(t *testing.T) {
	dupErr := mongo.WriteException{
		WriteErrors: mongo.WriteErrors{{Code: 11000, Message: "E11000 duplicate key error"}},
	}

	retry, mapped := classifySequenceInitErr(dupErr, true)
	if retry {
		t.Fatalf("expected retry=false inside active session, got true")
	}
	if !errors.Is(mapped, datastore.ErrSequenceRace) {
		t.Fatalf("expected ErrSequenceRace inside active session, got %v", mapped)
	}
	if errors.Is(mapped, datastore.ErrDuplicateKey) {
		t.Fatalf("duplicate key inside session sequence init must not surface terminal ErrDuplicateKey: %v", mapped)
	}

	retryOutside, mappedOutside := classifySequenceInitErr(dupErr, false)
	if !retryOutside || mappedOutside != nil {
		t.Fatalf("expected (true, nil) outside session, got (%v, %v)", retryOutside, mappedOutside)
	}
}
