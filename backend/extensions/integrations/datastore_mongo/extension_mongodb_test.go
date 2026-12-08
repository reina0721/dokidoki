//go:build mongodb

package datastoremongo_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	datastoremongo "github.com/reina0721/dokidoki/backend/extensions/integrations/datastore_mongo"
)

func TestLiveMongoProber(t *testing.T) {
	uri := strings.TrimSpace(os.Getenv("DOKIDOKI_TEST_MONGODB_URI"))
	if uri == "" {
		t.Fatal("DOKIDOKI_TEST_MONGODB_URI must be set when running -tags mongodb")
	}
	drivers := &fakeDriverSink{}
	probers := &fakeProberSink{}
	if err := datastoremongo.Register(datastoremongo.Inputs{
		Drivers: drivers,
		Probers: probers,
	}); err != nil {
		t.Fatalf("Register: %v", err)
	}
	res := probers.probers[0].Probe(context.Background(), storage.Endpoint{
		ID:       "ext-probe-test",
		Driver:   "mongodb",
		Kind:     storage.KindDocument,
		Locality: storage.LocalityNetworkShared,
		URI:      uri,
		Timeout:  "5s",
	})
	if !res.Reachable || res.Error != "" {
		t.Fatalf("live probe failed: %+v", res)
	}
}
