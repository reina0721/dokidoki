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
	"strings"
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
