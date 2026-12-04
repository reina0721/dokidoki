// Package fixtures starts the generated full release against test-owned resources.
package fixtures

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/serverfull"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"github.com/reina0721/dokidoki/backend/tests/support/siteprocess"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Server struct {
	URL    string
	client *http.Client
}

func (s *Server) Client() *http.Client { return s.client }

// Start uses the caller's disposable database. Cleanup drains the listener before
// the caller's database cleanup runs.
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

// Open starts a full release. The caller must stop it before releasing its database.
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
	socket, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := socket.Addr().(*net.TCPAddr)
	if err := socket.Close(); err != nil {
		t.Fatal(err)
	}
	cert, key, roots := siteprocess.Certificate(t)
	inputs := map[string]string{"SERVER_ENV": environment, "SERVER_HOST": address.IP.String(), "SERVER_PORT": strconv.Itoa(address.Port), "SERVER_TLS_MODE": "direct", "SSL_CERT": cert, "SSL_KEY": key, "MONGODB_URI": uri, "MONGODB_NAME": db.Name()}
	for key, value := range integration {
		if _, local := inputs[key]; local {
			t.Fatalf("integration setting conflicts with fixture setting %s", key)
		}
		inputs[key] = value
	}
	if _, specified := inputs["LOG_LEVEL"]; !specified {
		inputs["LOG_LEVEL"] = "error"
	}
	plan, err := assemble.Build(t.Context(), serverfull.Catalog(), func(_ context.Context, keys []string) (map[string]string, error) {
		values := make(map[string]string)
		for _, key := range keys {
			if v, ok := inputs[key]; ok {
				values[key] = v
			}
		}
		return values, nil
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
	return &Server{URL: "https://" + address.String(), client: client}, stop
}
