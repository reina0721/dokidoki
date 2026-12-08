// Package fixtures starts generated product catalogs against test-owned resources.
package fixtures

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/serverfull"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/serverlite"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Server struct {
	URL           string
	DataDir       string
	client        *http.Client
	dataEndpoint  storage.Endpoint
	auditEndpoint storage.Endpoint
}

func (s *Server) Client() *http.Client { return s.client }

// DataStore opens an engine-neutral datastore.Store pointing at this server's
// primary business data store (isolated SQLite data.db by default, or MongoDB
// when started against a MongoDB replica).
func (s *Server) DataStore(t testing.TB) datastore.Store {
	t.Helper()
	return s.DataStoreFor(t, "test.fixture.data")
}

// DataStoreFor inspects owner-scoped sequences on the original data endpoint.
func (s *Server) DataStoreFor(t testing.TB, owner string) datastore.Store {
	t.Helper()
	return datastoretest.OpenEndpoint(t, owner, s.dataEndpoint)
}

// AuditStore opens an engine-neutral datastore.Store pointing at this server's
// audit log store (isolated SQLite audit.db by default, or MongoDB when started
// against a MongoDB replica).
func (s *Server) AuditStore(t testing.TB) datastore.Store {
	t.Helper()
	return datastoretest.OpenEndpoint(t, "test.fixture.audit", s.auditEndpoint)
}

func certificate(t testing.TB) (string, string, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	cert := x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: now.Add(-time.Minute), NotAfter: now.Add(time.Hour), IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)}, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, &cert, &cert, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	pub := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	priv := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(pub) {
		t.Fatal("invalid fixture certificate")
	}
	return string(pub), string(priv), roots
}

// StartZeroConfig boots serverfull with zero external database dependencies on
// isolated embedded SQLite files inside t.TempDir() (unless DATA_DIR or a
// storage topology override is provided in integration).
func StartZeroConfig(t testing.TB, environment string, integration map[string]string) *Server {
	t.Helper()
	server, stop := OpenZeroConfig(t, environment, integration)
	t.Cleanup(stop)
	return server
}

// OpenZeroConfig boots serverfull on isolated embedded SQLite files and returns
// an explicit stop hook.
func OpenZeroConfig(t testing.TB, environment string, integration map[string]string) (*Server, func()) {
	t.Helper()
	return openCatalog(t, serverfull.Catalog(), environment, "", "", integration)
}

// StartLite boots the zero-Mongo serverlite catalog on isolated embedded SQLite.
func StartLite(t testing.TB, environment string, integration map[string]string) *Server {
	t.Helper()
	server, stop := OpenLite(t, environment, integration)
	t.Cleanup(stop)
	return server
}

// OpenLite boots serverlite on isolated embedded SQLite and returns an explicit stop hook.
func OpenLite(t testing.TB, environment string, integration map[string]string) (*Server, func()) {
	t.Helper()
	return openCatalog(t, serverlite.Catalog(), environment, "", "", integration)
}

// Start uses the caller's disposable MongoDB database. Cleanup drains the listener
// before the caller's database cleanup runs.
func Start(t *testing.T, environment string, db *mongo.Database) *Server {
	t.Helper()
	return StartWithConfig(t, environment, db, nil)
}

// StartWithConfig binds integration settings for caller-owned test providers.
func StartWithConfig(t testing.TB, environment string, db *mongo.Database, integration map[string]string) *Server {
	t.Helper()
	server, stop := Open(t, environment, db, integration)
	t.Cleanup(stop)
	return server
}

// Open starts a full release against MongoDB. The caller must stop it before releasing its database.
func Open(t testing.TB, environment string, db *mongo.Database, integration map[string]string) (*Server, func()) {
	t.Helper()
	return OpenWithURI(t, environment, db, os.Getenv("DOKIDOKI_TEST_MONGODB_URI"), integration)
}

// OpenWithURI binds the same generated profile to a caller-owned, privately
// authenticated replica without placing its credentials in the process environment.
func OpenWithURI(t testing.TB, environment string, db *mongo.Database, uri string, integration map[string]string) (*Server, func()) {
	t.Helper()
	if uri == "" {
		t.Fatal("missing replica fixture")
	}
	return openCatalog(t, serverfull.Catalog(), environment, uri, db.Name(), integration)
}

func openCatalog(t testing.TB, catalog assemble.Catalog, environment, dbURI, dbName string, integration map[string]string) (*Server, func()) {
	t.Helper()
	socket, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := socket.Addr().(*net.TCPAddr)
	if err := socket.Close(); err != nil {
		t.Fatal(err)
	}
	cert, key, roots := certificate(t)
	dataDir := ""
	if integration != nil {
		dataDir = integration["DATA_DIR"]
	}
	if dataDir == "" {
		dataDir = t.TempDir()
	}
	inputs := map[string]string{
		"SERVER_ENV":      environment,
		"SERVER_HOST":     address.IP.String(),
		"SERVER_PORT":     strconv.Itoa(address.Port),
		"SERVER_TLS_MODE": "direct",
		"SSL_CERT":        cert,
		"SSL_KEY":         key,
		"DATA_DIR":        dataDir,
	}
	if dbURI != "" {
		inputs["DATABASE_URI"] = dbURI
		inputs["DATABASE_NAME"] = dbName
	}
	for k, value := range integration {
		if k == "DATA_DIR" {
			inputs[k] = value
			continue
		}
		if _, local := inputs[k]; local {
			t.Fatalf("integration setting conflicts with fixture setting %s", k)
		}
		inputs[k] = value
	}
	if _, specified := inputs["LOG_LEVEL"]; !specified {
		inputs["LOG_LEVEL"] = "error"
	}
	plan, err := assemble.Build(t.Context(), catalog, func(_ context.Context, keys []string) (map[string]string, error) {
		out := make(map[string]string, len(keys))
		for _, k := range keys {
			if v, ok := inputs[k]; ok {
				out[k] = v
			}
		}
		return out, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	app, err := host.New(plan, host.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots}}}
	stop := func() {
		client.CloseIdleConnections()
		if err := app.Stop(context.Background()); err != nil {
			t.Error(err)
		}
	}

	var dataEP, auditEP storage.Endpoint
	if dbURI != "" {
		dataEP = storage.Endpoint{
			ID:       "fixture_mongo",
			Driver:   "mongodb",
			Kind:     storage.KindDocument,
			Locality: storage.LocalityNetworkShared,
			URI:      dbURI,
			Database: dbName,
		}
		auditEP = dataEP
	} else {
		dataEP = storage.Endpoint{
			ID:       "fixture_sqlite_data",
			Driver:   "sqlite",
			Kind:     storage.KindRelational,
			Locality: storage.LocalityEmbeddedLocal,
			Path:     filepath.Join(dataDir, "data.db"),
		}
		auditEP = storage.Endpoint{
			ID:       "fixture_sqlite_audit",
			Driver:   "sqlite",
			Kind:     storage.KindRelational,
			Locality: storage.LocalityEmbeddedLocal,
			Path:     filepath.Join(dataDir, "audit.db"),
		}
	}

	return &Server{
		URL:           "https://" + address.String(),
		DataDir:       dataDir,
		client:        client,
		dataEndpoint:  dataEP,
		auditEndpoint: auditEP,
	}, stop
}
