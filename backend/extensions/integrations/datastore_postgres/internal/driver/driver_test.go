package driver

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
)

func generateTestTLSBundle(t *testing.T) (caPEM, certPEM, keyPEM string) {
	t.Helper()

	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate CA key: %v", err)
	}
	caTmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "dokidoki-test-ca"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTmpl, caTmpl, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatalf("create CA cert: %v", err)
	}
	caPEMBytes := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER})

	clientKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate client key: %v", err)
	}
	clientTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject:      pkix.Name{CommonName: "dokidoki-test-client"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
	clientDER, err := x509.CreateCertificate(rand.Reader, clientTmpl, caTmpl, &clientKey.PublicKey, caKey)
	if err != nil {
		t.Fatalf("create client cert: %v", err)
	}
	certPEMBytes := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: clientDER})
	keyDER, err := x509.MarshalECPrivateKey(clientKey)
	if err != nil {
		t.Fatalf("marshal client key: %v", err)
	}
	keyPEMBytes := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})

	return string(caPEMBytes), string(certPEMBytes), string(keyPEMBytes)
}

func TestBuildPoolConfigDSNOverridesAndTLS(t *testing.T) {
	caPEM, certPEM, keyPEM := generateTestTLSBundle(t)

	t.Run("URL DSN with overrides and base64 mTLS", func(t *testing.T) {
		ep := storage.Endpoint{
			ID:          "pg-primary",
			Driver:      "pg",
			Kind:        storage.KindRelational,
			Locality:    storage.LocalityNetworkShared,
			URI:         "postgres://olduser:oldpass@db.example.internal:5433/olddb?sslmode=prefer",
			Username:    "appuser",
			Password:    "s3cr3t!",
			Database:    "dokidoki_prod",
			MaxPoolSize: 32,
			Timeout:     "5s",
			TLSCA:       base64.StdEncoding.EncodeToString([]byte(caPEM)),
			TLSCert:     base64.StdEncoding.EncodeToString([]byte(certPEM)),
			TLSKey:      base64.StdEncoding.EncodeToString([]byte(keyPEM)),
			Options: map[string]string{
				"application_name":        "DokiDoki-Worker",
				"statement_timeout":       "15000",
				"pool_min_conns":          "4",
				"pool_max_conn_lifetime":  "30m",
				"pool_max_conn_idle_time": "5m",
				"tls_server_name":         "pg-sni.example.internal",
			},
		}
		cfg, timeout, err := BuildPoolConfig(ep)
		if err != nil {
			t.Fatalf("BuildPoolConfig: %v", err)
		}
		if timeout != 5*time.Second || cfg.ConnConfig.ConnectTimeout != 5*time.Second {
			t.Fatalf("timeout = %v, want 5s", timeout)
		}
		if cfg.ConnConfig.User != "appuser" || cfg.ConnConfig.Password != "s3cr3t!" || cfg.ConnConfig.Database != "dokidoki_prod" {
			t.Fatalf("overrides not applied: user=%q db=%q", cfg.ConnConfig.User, cfg.ConnConfig.Database)
		}
		if cfg.MaxConns != 32 || cfg.MinConns != 4 {
			t.Fatalf("pool limits mismatch: max=%d min=%d", cfg.MaxConns, cfg.MinConns)
		}
		if cfg.ConnConfig.RuntimeParams["application_name"] != "DokiDoki-Worker" || cfg.ConnConfig.RuntimeParams["statement_timeout"] != "15000" {
			t.Fatalf("runtime params mismatch: %+v", cfg.ConnConfig.RuntimeParams)
		}
		if cfg.ConnConfig.TLSConfig == nil {
			t.Fatal("expected non-nil TLSConfig")
		}
		if cfg.ConnConfig.TLSConfig.MinVersion != tls.VersionTLS12 || cfg.ConnConfig.TLSConfig.ServerName != "pg-sni.example.internal" {
			t.Fatalf("unexpected TLSConfig: min=%v sni=%q", cfg.ConnConfig.TLSConfig.MinVersion, cfg.ConnConfig.TLSConfig.ServerName)
		}
		if cfg.ConnConfig.TLSConfig.RootCAs == nil || len(cfg.ConnConfig.TLSConfig.Certificates) != 1 {
			t.Fatalf("expected RootCAs and 1 client certificate")
		}
		if len(cfg.ConnConfig.Fallbacks) != 0 {
			t.Fatalf("expected pgx cleartext fallbacks disabled when explicit TLS configured")
		}
	})

	t.Run("keyword DSN with raw PEM CA only", func(t *testing.T) {
		ep := storage.Endpoint{
			ID:     "pg-kv",
			Driver: "postgresql",
			URI:    "host=10.0.0.5 port=5432 user=svc dbname=app",
			TLSCA:  caPEM,
		}
		cfg, timeout, err := BuildPoolConfig(ep)
		if err != nil {
			t.Fatalf("BuildPoolConfig keyword DSN: %v", err)
		}
		if timeout != defaultConnectTimeout {
			t.Fatalf("expected default timeout %v, got %v", defaultConnectTimeout, timeout)
		}
		if cfg.ConnConfig.RuntimeParams["application_name"] != defaultAppName {
			t.Fatalf("expected default application_name %q, got %q", defaultAppName, cfg.ConnConfig.RuntimeParams["application_name"])
		}
		if cfg.ConnConfig.TLSConfig == nil || cfg.ConnConfig.TLSConfig.RootCAs == nil || len(cfg.ConnConfig.TLSConfig.Certificates) != 0 {
			t.Fatalf("expected CA-only TLSConfig, got %+v", cfg.ConnConfig.TLSConfig)
		}
		if cfg.ConnConfig.TLSConfig.ServerName != "10.0.0.5" {
			t.Fatalf("expected ServerName defaulted to host, got %q", cfg.ConnConfig.TLSConfig.ServerName)
		}
	})

	t.Run("validation errors", func(t *testing.T) {
		badCases := []struct {
			name string
			ep   storage.Endpoint
		}{
			{"empty uri", storage.Endpoint{Driver: "postgresql"}},
			{"unsupported driver", storage.Endpoint{Driver: "mysql", URI: "postgres://localhost/db"}},
			{"invalid uri", storage.Endpoint{Driver: "postgres", URI: "://bad-uri"}},
			{"invalid timeout", storage.Endpoint{Driver: "postgres", URI: "postgres://localhost/db", Timeout: "nope"}},
			{"non-positive timeout", storage.Endpoint{Driver: "postgres", URI: "postgres://localhost/db", Timeout: "-1s"}},
			{"maxPoolSize overflow", storage.Endpoint{Driver: "postgres", URI: "postgres://localhost/db", MaxPoolSize: 1 << 40}},
			{"cert without key", storage.Endpoint{Driver: "postgres", URI: "postgres://localhost/db", TLSCert: certPEM}},
			{"key without cert", storage.Endpoint{Driver: "postgres", URI: "postgres://localhost/db", TLSKey: keyPEM}},
			{"corrupt CA", storage.Endpoint{Driver: "postgres", URI: "postgres://localhost/db", TLSCA: "not-pem-or-base64!!!"}},
			{"mismatched keypair", storage.Endpoint{Driver: "postgres", URI: "postgres://localhost/db", TLSCert: caPEM, TLSKey: keyPEM}},
			{"invalid pool_min_conns", storage.Endpoint{Driver: "postgres", URI: "postgres://localhost/db", Options: map[string]string{"pool_min_conns": "-2"}}},
			{"invalid pool_max_conn_lifetime", storage.Endpoint{Driver: "postgres", URI: "postgres://localhost/db", Options: map[string]string{"pool_max_conn_lifetime": "0s"}}},
		}
		for _, tc := range badCases {
			t.Run(tc.name, func(t *testing.T) {
				if _, _, err := BuildPoolConfig(tc.ep); err == nil {
					t.Fatalf("expected BuildPoolConfig error for %s", tc.name)
				}
			})
		}
	})
}

func TestProbeErrorsAndSecretRedaction(t *testing.T) {
	// Invalid endpoint config fails fast.
	res := Probe(context.Background(), storage.Endpoint{
		ID:       "pg-invalid",
		Driver:   "postgres",
		Password: "ultra-secret-password",
	})
	if res.Reachable || res.Error == "" || res.Driver != "postgresql" || res.Kind != storage.KindRelational {
		t.Fatalf("unexpected probe failure result: %+v", res)
	}

	// Reserve and immediately close a loopback port to test unreachable dial cleanly.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen ephemeral port: %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	secret := "TopSecretPass9876"
	resUnreach := Probe(context.Background(), storage.Endpoint{
		ID:       "pg-down",
		Driver:   "postgresql",
		Kind:     storage.KindRelational,
		URI:      fmt.Sprintf("postgres://user:%s@%s/dokidoki?sslmode=disable", secret, addr),
		Password: secret,
		Timeout:  "500ms",
	})
	if resUnreach.Reachable {
		t.Fatalf("expected unreachable probe on closed port %s", addr)
	}
	if resUnreach.Error == "" {
		t.Fatal("expected descriptive error on unreachable probe")
	}
	if strings.Contains(resUnreach.Error, secret) {
		t.Fatalf("probe error leaked password secret: %q", resUnreach.Error)
	}
}

func TestOfflineBackendAndCollectionGuards(t *testing.T) {
	b := &Backend{endpointID: "offline-pg", metas: map[string]*collectionMeta{}}
	if b.DriverName() != "postgresql" || b.EndpointID() != "offline-pg" {
		t.Fatalf("unexpected driver/endpoint identity: %s / %s", b.DriverName(), b.EndpointID())
	}
	// Close on nil pool is idempotent.
	if err := b.Close(context.Background()); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := b.Ping(context.Background()); !errors.Is(err, datastore.ErrUnavailable) {
		t.Fatalf("Ping on closed backend expected ErrUnavailable, got %v", err)
	}
	if err := b.WithinTx(context.Background(), "owner.a", nil); !errors.Is(err, datastore.ErrInvalidQuery) {
		t.Fatalf("WithinTx(nil) expected ErrInvalidQuery, got %v", err)
	}
	if err := b.WithinTx(context.Background(), "owner.a", func(context.Context) error { return nil }); !errors.Is(err, datastore.ErrUnavailable) {
		t.Fatalf("WithinTx on closed backend expected ErrUnavailable, got %v", err)
	}
	if _, err := b.NextSequence(context.Background(), "owner.a", "", 1); !errors.Is(err, datastore.ErrInvalidQuery) {
		t.Fatalf("NextSequence empty key expected ErrInvalidQuery, got %v", err)
	}
	if _, err := b.NextSequence(context.Background(), "owner.a", "seq", -1); !errors.Is(err, datastore.ErrInvalidQuery) {
		t.Fatalf("NextSequence negative step expected ErrInvalidQuery, got %v", err)
	}
	if _, err := b.EnsureSequenceAtLeast(context.Background(), "owner.a", "", 10); !errors.Is(err, datastore.ErrInvalidQuery) {
		t.Fatalf("EnsureSequenceAtLeast empty key expected ErrInvalidQuery, got %v", err)
	}
	if err := b.ScanCollection(context.Background(), "items", 10, nil); !errors.Is(err, datastore.ErrInvalidQuery) {
		t.Fatalf("ScanCollection nil fn expected ErrInvalidQuery, got %v", err)
	}

	// Cross-owner transaction firewall rejects foreign owner contexts deterministically.
	foreignCtx := transaction.WithOwner(context.Background(), "domains.foreign")
	if _, _, err := b.resolveTx(foreignCtx, "domains.local"); !errors.Is(err, transaction.ErrCrossOwnerTransaction) {
		t.Fatalf("expected ErrCrossOwnerTransaction, got %v", err)
	}

	col := b.Collection("domains.local", "items")
	if col.Name() != "items" {
		t.Fatalf("col.Name() = %q, want items", col.Name())
	}
	var out []datastore.Document
	if err := col.Find(context.Background(), datastore.All(), datastore.FindOptions{Skip: -1}, &out); !errors.Is(err, datastore.ErrInvalidQuery) {
		t.Fatalf("Find negative skip expected ErrInvalidQuery, got %v", err)
	}
	if _, err := col.BulkWrite(context.Background(), []datastore.BulkOp{{Kind: "invalid_op"}}, true); !errors.Is(err, datastore.ErrInvalidQuery) {
		t.Fatalf("BulkWrite invalid op expected ErrInvalidQuery, got %v", err)
	}
	if err := col.AggregateGroup(context.Background(), datastore.GroupQuery{
		Metrics: []datastore.GroupMetric{{As: "total", Func: datastore.AggSum, Field: "bad;field"}},
	}, &out); !errors.Is(err, datastore.ErrInvalidQuery) {
		t.Fatalf("AggregateGroup invalid metric field expected ErrInvalidQuery, got %v", err)
	}
}

type liveRecord struct {
	ID        string            `store:"_id,omitempty"`
	Tenant    string            `store:"tenant"`
	Email     string            `store:"email,omitempty"`
	Title     string            `store:"title"`
	Tags      []string          `store:"tags,omitempty"`
	Score     int64             `store:"score"`
	Budget    int64             `store:"budget"`
	Spent     int64             `store:"spent"`
	Deleted   bool              `store:"deleted"`
	Labels    map[string]string `store:"labels,omitempty"`
	CreatedAt time.Time         `store:"createdAt"`
	ExpiresAt *time.Time        `store:"expiresAt,omitempty"`
	RawBlob   []byte            `store:"rawBlob,omitempty"`
}

// TestLivePostgresConformance exercises the full Backend & Collection contract against a real
// PostgreSQL server when DOKIDOKI_TEST_POSTGRES_URI is configured.
func TestLivePostgresConformance(t *testing.T) {
	uri := strings.TrimSpace(os.Getenv("DOKIDOKI_TEST_POSTGRES_URI"))
	if uri == "" {
		return
	}

	ctx := context.Background()
	ep := storage.Endpoint{
		ID:          "pg-conformance",
		Driver:      "postgresql",
		Kind:        storage.KindRelational,
		Locality:    storage.LocalityNetworkShared,
		URI:         uri,
		MaxPoolSize: 16,
		Timeout:     "5s",
	}

	probe := Probe(ctx, ep)
	if !probe.Reachable {
		t.Fatalf("Probe failed on live PostgreSQL: %+v", probe)
	}

	rawBackend, err := Open(ctx, ep)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	b := rawBackend.(*Backend)
	t.Cleanup(func() {
		_ = b.Close(context.Background())
	})

	if err := b.Ping(ctx); err != nil {
		t.Fatalf("Ping: %v", err)
	}

	suffix := datastore.NewID()[:12]
	colName := "conf_items_" + suffix
	ttlColName := "conf_ttl_" + suffix
	ownerA := "domains.conformance_a_" + suffix
	ownerB := "domains.conformance_b_" + suffix

	t.Cleanup(func() {
		cleanCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		for _, n := range []string{colName, ttlColName} {
			if tbl, err := TableName(n); err == nil {
				_, _ = b.pool.Exec(cleanCtx, `DROP TABLE IF EXISTS `+QuoteIdent(tbl))
			}
			_, _ = b.pool.Exec(cleanCtx, `DELETE FROM "`+metaCollectionsTable+`" WHERE "name" = $1`, n)
		}
		_, _ = b.pool.Exec(cleanCtx, `DELETE FROM "`+metaSequencesTable+`" WHERE "owner" IN ($1, $2)`, ownerA, ownerB)
	})

	// 1. EnsureCollection with scalar, compound, partial unique, and GIN multikey indexes.
	err = b.EnsureCollection(ctx, datastore.CollectionSpec{
		Name: colName,
		Indexes: []datastore.IndexSpec{
			{
				Name:   "uniq_tenant_email",
				Keys:   []datastore.IndexKey{datastore.AscKey("tenant"), datastore.AscKey("email")},
				Unique: true,
				PartialFilter: datastore.And(
					datastore.Exists("email", true),
					datastore.Ne("email", ""),
					datastore.Eq("deleted", false),
				),
			},
			{
				Name: "score_desc",
				Keys: []datastore.IndexKey{datastore.DescKey("score"), datastore.AscKey("createdAt")},
			},
			{
				Name: "tags_gin",
				Keys: []datastore.IndexKey{datastore.MultikeyKey("tags")},
			},
		},
	})
	if err != nil {
		t.Fatalf("EnsureCollection: %v", err)
	}

	cols, err := b.ListCollections(ctx)
	if err != nil {
		t.Fatalf("ListCollections: %v", err)
	}
	foundCol := false
	for _, n := range cols {
		if n == colName {
			foundCol = true
			break
		}
	}
	if !foundCol {
		t.Fatalf("ListCollections missing %q: %v", colName, cols)
	}

	col := b.Collection(ownerA, colName)
	now := time.Now().UTC().Truncate(time.Microsecond)

	// 2. InsertOne, int64 precision, duplicate key, and partial unique behavior.
	r1 := liveRecord{
		ID:        "r1",
		Tenant:    "t1",
		Email:     "alice@example.com",
		Title:     "Alpha DokiDoki",
		Tags:      []string{"go", "postgres"},
		Score:     9007199254740993,
		Budget:    1000,
		Spent:     200,
		Labels:    map[string]string{"env": "prod"},
		CreatedAt: now,
		RawBlob:   []byte{0xca, 0xfe, 0xba, 0xbe},
	}
	if err := col.InsertOne(ctx, r1); err != nil {
		t.Fatalf("InsertOne r1: %v", err)
	}
	if err := col.InsertOne(ctx, liveRecord{ID: "r1", Tenant: "t1", Title: "Dup PK"}); !errors.Is(err, datastore.ErrDuplicateKey) {
		t.Fatalf("expected ErrDuplicateKey on duplicate _id, got %v", err)
	}
	if err := col.InsertOne(ctx, liveRecord{ID: "r2", Tenant: "t1", Email: "alice@example.com", Title: "Dup Email"}); !errors.Is(err, datastore.ErrDuplicateKey) {
		t.Fatalf("expected ErrDuplicateKey on partial unique index, got %v", err)
	}
	// Soft-deleted row with same email does not violate partial unique index (deleted=false).
	if err := col.InsertOne(ctx, liveRecord{ID: "r2", Tenant: "t1", Email: "alice@example.com", Deleted: true, Title: "Soft Deleted", CreatedAt: now.Add(time.Second)}); err != nil {
		t.Fatalf("InsertOne deleted row should bypass partial unique index: %v", err)
	}

	// 3. InsertMany unordered continues past duplicate.
	err = col.InsertMany(ctx, []any{
		liveRecord{ID: "r3", Tenant: "t1", Email: "bob@example.com", Title: "Beta", Tags: []string{"go", "sql"}, Score: 50, Budget: 300, Spent: 250, CreatedAt: now.Add(2 * time.Second)},
		liveRecord{ID: "r1", Tenant: "t1", Title: "Dup"},
		liveRecord{ID: "r4", Tenant: "t2", Email: "carol@example.com", Title: "Gamma", Tags: []string{"rust"}, Score: 80, Budget: 100, Spent: 150, CreatedAt: now.Add(3 * time.Second)},
	}, false)
	if !errors.Is(err, datastore.ErrDuplicateKey) {
		t.Fatalf("InsertMany unordered expected ErrDuplicateKey, got %v", err)
	}

	// 4. FindOne, Find, Count, FieldCmp, In(array), Projection, Sort, Skip, Limit.
	var fetched liveRecord
	if err := col.FindOne(ctx, datastore.Eq("_id", "r1"), datastore.FindOneOptions{}, &fetched); err != nil {
		t.Fatalf("FindOne r1: %v", err)
	}
	if fetched.Score != r1.Score || string(fetched.RawBlob) != string(r1.RawBlob) || !fetched.CreatedAt.Equal(now) {
		t.Fatalf("roundtrip fidelity mismatch: %+v", fetched)
	}

	var matched []liveRecord
	err = col.Find(ctx, datastore.And(
		datastore.In("tags", []string{"go"}),
		datastore.FieldCmp("spent", datastore.OpLt, "budget"),
	), datastore.FindOptions{
		Sort: []datastore.SortField{datastore.Asc("title")},
	}, &matched)
	if err != nil {
		t.Fatalf("Find complex: %v", err)
	}
	if len(matched) != 2 || matched[0].ID != "r1" || matched[1].ID != "r3" {
		t.Fatalf("unexpected Find matches: %+v", matched)
	}

	cnt, err := col.Count(ctx, datastore.Eq("tenant", "t1"))
	if err != nil || cnt != 3 {
		t.Fatalf("Count(tenant=t1) = (%d, %v), want (3, nil)", cnt, err)
	}

	// 5. Atomic UpdateOne / UpdateMany / ReplaceOne / FindOneAndUpdate / FindOneAndReplace / FindOneAndDelete.
	ur, err := col.UpdateOne(ctx, datastore.Eq("_id", "r3"), datastore.NewMutation().Inc("spent", 25).AddToSet("tags", "go", "ha"), false)
	if err != nil || ur.Matched != 1 || ur.Modified != 1 {
		t.Fatalf("UpdateOne: %+v, err=%v", ur, err)
	}
	urUpsert, err := col.UpdateOne(ctx, datastore.Eq("_id", "r5"), datastore.NewMutation().Set("tenant", "t2").Set("title", "Upserted").SetOnInsert("score", int64(10)), true)
	if err != nil || urUpsert.Upserted != 1 {
		t.Fatalf("UpdateOne upsert: %+v, err=%v", urUpsert, err)
	}
	var updated liveRecord
	if err := col.FindOneAndUpdate(ctx, datastore.Eq("_id", "r5"), datastore.NewMutation().Inc("score", 5), datastore.FindOneAndUpdateOptions{ReturnAfter: true}, &updated); err != nil {
		t.Fatalf("FindOneAndUpdate: %v", err)
	}
	if updated.Score != 15 {
		t.Fatalf("expected score=15, got %d", updated.Score)
	}

	um, err := col.UpdateMany(ctx, datastore.Eq("tenant", "t2"), datastore.NewMutation().Set("labels.tier", "gold"))
	if err != nil || um.Matched < 2 || um.Modified < 2 {
		t.Fatalf("UpdateMany: %+v, err=%v", um, err)
	}

	repRes, err := col.ReplaceOne(ctx, datastore.Eq("_id", "r5"), liveRecord{
		Tenant: "t2", Title: "Replaced", Score: 99, CreatedAt: now,
	}, false)
	if err != nil || repRes.Matched != 1 || repRes.Modified != 1 {
		t.Fatalf("ReplaceOne: %+v, err=%v", repRes, err)
	}

	var prevReplaced liveRecord
	if err := col.FindOneAndReplace(ctx, datastore.Eq("_id", "r5"), liveRecord{
		Tenant: "t2", Title: "ReplacedAgain", Score: 120, CreatedAt: now,
	}, datastore.FindOneAndUpdateOptions{ReturnAfter: false}, &prevReplaced); err != nil {
		t.Fatalf("FindOneAndReplace: %v", err)
	}
	if prevReplaced.Title != "Replaced" || prevReplaced.Score != 99 {
		t.Fatalf("FindOneAndReplace before doc mismatch: %+v", prevReplaced)
	}

	var deletedRec liveRecord
	if err := col.FindOneAndDelete(ctx, datastore.Eq("_id", "r5"), datastore.FindOneOptions{}, &deletedRec); err != nil {
		t.Fatalf("FindOneAndDelete: %v", err)
	}
	if deletedRec.Title != "ReplacedAgain" {
		t.Fatalf("FindOneAndDelete doc mismatch: %+v", deletedRec)
	}

	bulkRes, err := col.BulkWrite(ctx, []datastore.BulkOp{
		{Kind: datastore.BulkInsert, Doc: liveRecord{ID: "b1", Tenant: "bulk", Title: "B1", Score: 1, CreatedAt: now}},
		{Kind: datastore.BulkInsert, Doc: liveRecord{ID: "b2", Tenant: "bulk", Title: "B2", Score: 2, CreatedAt: now}},
		{Kind: datastore.BulkUpdateOne, Filter: datastore.Eq("_id", "b1"), Mutation: datastore.NewMutation().Inc("score", 9)},
		{Kind: datastore.BulkDeleteOne, Filter: datastore.Eq("_id", "b2")},
	}, true)
	if err != nil || bulkRes.Inserted != 2 || bulkRes.Modified != 1 || bulkRes.Deleted != 1 {
		t.Fatalf("BulkWrite: %+v, err=%v", bulkRes, err)
	}
	delN, err := col.DeleteMany(ctx, datastore.Eq("tenant", "bulk"))
	if err != nil || delN != 1 {
		t.Fatalf("DeleteMany(tenant=bulk) = (%d, %v), want (1, nil)", delN, err)
	}

	if err := b.UpsertRawBatch(ctx, colName, []datastore.RawDoc{
		{ID: "raw1", Doc: datastore.Document{"_id": "raw1", "tenant": "raw", "title": "RawUpserted", "score": int64(7)}},
	}); err != nil {
		t.Fatalf("UpsertRawBatch: %v", err)
	}
	delOne, err := col.DeleteOne(ctx, datastore.Eq("_id", "raw1"))
	if err != nil || delOne != 1 {
		t.Fatalf("DeleteOne(raw1) = (%d, %v), want (1, nil)", delOne, err)
	}

	// Concurrent atomic quota decrement proving FOR UPDATE linearizability.
	if err := col.InsertOne(ctx, liveRecord{ID: "quota", Tenant: "t1", Title: "Quota", Score: 10}); err != nil {
		t.Fatalf("InsertOne quota: %v", err)
	}
	var wg sync.WaitGroup
	var wins atomic.Int64
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var after liveRecord
			err := col.FindOneAndUpdate(
				ctx,
				datastore.And(datastore.Eq("_id", "quota"), datastore.Gt("score", 0)),
				datastore.NewMutation().Inc("score", -1),
				datastore.FindOneAndUpdateOptions{ReturnAfter: true},
				&after,
			)
			if err == nil {
				wins.Add(1)
			}
		}()
	}
	wg.Wait()
	if wins.Load() != 10 {
		t.Fatalf("expected exactly 10 linearizable quota decrements, got %d", wins.Load())
	}

	// 6. WithinTx commit, rollback, nested savepoint, and cross-owner rejection.
	if err := b.WithinTx(ctx, ownerA, func(txCtx context.Context) error {
		// Foreign owner must be rejected immediately.
		if err := b.WithinTx(txCtx, ownerB, func(context.Context) error { return nil }); !errors.Is(err, transaction.ErrCrossOwnerTransaction) {
			return fmt.Errorf("expected ErrCrossOwnerTransaction in nested WithinTx, got %v", err)
		}
		if err := b.Collection(ownerB, colName).InsertOne(txCtx, liveRecord{ID: "foreign"}); !errors.Is(err, transaction.ErrCrossOwnerTransaction) {
			return fmt.Errorf("expected ErrCrossOwnerTransaction on foreign collection, got %v", err)
		}
		// Same owner write + inner savepoint rollback.
		if err := col.InsertOne(txCtx, liveRecord{ID: "tx_ok", Tenant: "tx", Title: "Committed"}); err != nil {
			return err
		}
		_ = b.WithinTx(txCtx, ownerA, func(spCtx context.Context) error {
			if err := col.InsertOne(spCtx, liveRecord{ID: "tx_sp_abort", Tenant: "tx", Title: "Aborted"}); err != nil {
				return err
			}
			return errors.New("rollback savepoint")
		})
		return nil
	}); err != nil {
		t.Fatalf("WithinTx: %v", err)
	}
	if err := col.FindOne(ctx, datastore.Eq("_id", "tx_ok"), datastore.FindOneOptions{}, &fetched); err != nil {
		t.Fatalf("expected tx_ok committed, got %v", err)
	}
	if err := col.FindOne(ctx, datastore.Eq("_id", "tx_sp_abort"), datastore.FindOneOptions{}, &fetched); !errors.Is(err, datastore.ErrNotFound) {
		t.Fatalf("expected tx_sp_abort rolled back, got %v", err)
	}

	// 7. Sequences: NextSequence & EnsureSequenceAtLeast.
	v1, err := b.NextSequence(ctx, ownerA, "invoice", 1)
	if err != nil || v1 != 1 {
		t.Fatalf("NextSequence #1 = (%d, %v), want (1, nil)", v1, err)
	}
	v2, err := b.EnsureSequenceAtLeast(ctx, ownerA, "invoice", 100)
	if err != nil || v2 != 100 {
		t.Fatalf("EnsureSequenceAtLeast(100) = (%d, %v), want (100, nil)", v2, err)
	}
	v3, err := b.EnsureSequenceAtLeast(ctx, ownerA, "invoice", 50)
	if err != nil || v3 != 100 {
		t.Fatalf("EnsureSequenceAtLeast(50) = (%d, %v), want (100, nil)", v3, err)
	}
	v4, err := b.NextSequence(ctx, ownerA, "invoice", 5)
	if err != nil || v4 != 105 {
		t.Fatalf("NextSequence(+5) = (%d, %v), want (105, nil)", v4, err)
	}

	// 8. AggregateGroup with UnwindPath.
	var aggRows []struct {
		Tag   string `store:"tags"`
		Count int64  `store:"count"`
	}
	if err := col.AggregateGroup(ctx, datastore.GroupQuery{
		Match:      datastore.Eq("tenant", "t1"),
		UnwindPath: "tags",
		GroupBy:    []string{"tags"},
		Metrics:    []datastore.GroupMetric{{As: "count", Func: datastore.AggCount}},
		Sort:       []datastore.SortField{datastore.Desc("count"), datastore.Asc("tags")},
	}, &aggRows); err != nil {
		t.Fatalf("AggregateGroup: %v", err)
	}
	if len(aggRows) == 0 || aggRows[0].Tag != "go" || aggRows[0].Count != 2 {
		t.Fatalf("unexpected AggregateGroup result: %+v", aggRows)
	}

	// 9. Inspect, ScanCollection, UpsertRawBatch, BulkWrite.
	stats, err := b.Inspect(ctx, colName)
	if err != nil || stats.Count == 0 || len(stats.Indexes) < 4 {
		t.Fatalf("unexpected Inspect stats: %+v, err=%v", stats, err)
	}
	var scanned int
	if err := b.ScanCollection(ctx, colName, 2, func(batch []datastore.RawDoc) error {
		scanned += len(batch)
		return nil
	}); err != nil || int64(scanned) != stats.Count {
		t.Fatalf("ScanCollection scanned=%d stats.Count=%d err=%v", scanned, stats.Count, err)
	}

	// 10. TTL filtering and opportunistic cleanup.
	if err := b.EnsureCollection(ctx, datastore.CollectionSpec{
		Name:        ttlColName,
		RetentionAt: "expiresAt",
	}); err != nil {
		t.Fatalf("EnsureCollection TTL: %v", err)
	}
	ttlCol := b.Collection(ownerA, ttlColName)
	past := time.Now().UTC().Add(-time.Minute)
	future := time.Now().UTC().Add(time.Hour)
	if err := ttlCol.InsertOne(ctx, liveRecord{ID: "expired1", Title: "Gone", ExpiresAt: &past}); err != nil {
		t.Fatalf("InsertOne expired1: %v", err)
	}
	if err := ttlCol.InsertOne(ctx, liveRecord{ID: "alive1", Title: "Here", ExpiresAt: &future}); err != nil {
		t.Fatalf("InsertOne alive1: %v", err)
	}
	if liveCnt, err := ttlCol.Count(ctx, datastore.All()); err != nil || liveCnt != 1 {
		t.Fatalf("TTL Count = (%d, %v), want (1, nil)", liveCnt, err)
	}
	// Re-inserting expired1 triggers opportunistic purge and succeeds.
	if err := ttlCol.InsertOne(ctx, liveRecord{ID: "expired1", Title: "Reborn", ExpiresAt: &future}); err != nil {
		t.Fatalf("re-insert expired _id should succeed after opportunistic purge: %v", err)
	}
}
