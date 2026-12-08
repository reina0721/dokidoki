package datastoremongo_test

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	datastoremongo "github.com/reina0721/dokidoki/backend/extensions/integrations/datastore_mongo"
)

type fakeDriverSink struct {
	plugins []datastore.DriverPlugin
}

func (s *fakeDriverSink) AddDriver(p datastore.DriverPlugin) error {
	s.plugins = append(s.plugins, p)
	return nil
}

type fakeProberSink struct {
	probers []storage.EndpointProber
}

func (s *fakeProberSink) AddProber(p storage.EndpointProber) error {
	s.probers = append(s.probers, p)
	return nil
}

func TestManifestFormatAndBindings(t *testing.T) {
	raw, err := os.ReadFile("extension.json")
	if err != nil {
		t.Fatalf("read extension.json: %v", err)
	}
	var m spi.Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("unmarshal extension.json: %v", err)
	}
	if m.Format != spi.NamedFormat {
		t.Fatalf("format = %d, want %d", m.Format, spi.NamedFormat)
	}
	if m.ID != "integrations.datastore-mongo" {
		t.Fatalf("id = %q, want integrations.datastore-mongo", m.ID)
	}
	if len(m.Units) != 2 {
		t.Fatalf("units len = %d, want 2", len(m.Units))
	}
	u := m.Units[0]
	if u.ID != "integrations.datastore-mongo.driver" || u.Register != "Register" {
		t.Fatalf("unexpected unit: %+v", u)
	}
	if err := u.ValidateBindings(m.Format); err != nil {
		t.Fatalf("ValidateBindings failed: %v", err)
	}
	if len(u.Contributes) != 2 {
		t.Fatalf("contributes len = %d, want 2", len(u.Contributes))
	}
	if u.Contributes[0].Slot != "datastore.drivers" || u.Contributes[0].Major != 1 || !slices.Equal(u.Contributes[0].IDs, []string{"mongodb"}) || u.Contributes[0].To != "in.Drivers" {
		t.Fatalf("unexpected driver contribution: %+v", u.Contributes[0])
	}
	if u.Contributes[1].Slot != "storage.probers" || u.Contributes[1].Major != 1 || !slices.Equal(u.Contributes[1].IDs, []string{"mongodb"}) || u.Contributes[1].To != "in.Probers" {
		t.Fatalf("unexpected prober contribution: %+v", u.Contributes[1])
	}
}

func TestRegisterContributesDriverAndProber(t *testing.T) {
	if err := datastoremongo.Register(datastoremongo.Inputs{}); err == nil {
		t.Fatal("expected error when both sinks are nil")
	}

	drivers := &fakeDriverSink{}
	probers := &fakeProberSink{}
	if err := datastoremongo.Register(datastoremongo.Inputs{
		Drivers: drivers,
		Probers: probers,
	}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if len(drivers.plugins) != 1 {
		t.Fatalf("driver plugins = %d, want 1", len(drivers.plugins))
	}
	dp := drivers.plugins[0]
	if dp.ID != "mongodb" || !slices.Equal(dp.Drivers, []string{"mongodb", "mongo"}) || dp.Open == nil || dp.Probe == nil {
		t.Fatalf("unexpected driver plugin: %+v", dp)
	}

	if len(probers.probers) != 1 {
		t.Fatalf("probers = %d, want 1", len(probers.probers))
	}
	pr := probers.probers[0]
	if pr.ID != "mongodb" || !slices.Equal(pr.Drivers, []string{"mongodb", "mongo"}) || pr.Probe == nil {
		t.Fatalf("unexpected prober: %+v", pr)
	}

	uri := os.Getenv("DOKIDOKI_TEST_MONGODB_URI")
	if uri == "" {
		t.Log("DOKIDOKI_TEST_MONGODB_URI unset; skipping live probe check")
		return
	}

	res := pr.Probe(context.Background(), storage.Endpoint{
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
