package datastorepostgres_test

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	datastorepostgres "github.com/reina0721/dokidoki/backend/extensions/integrations/datastore_postgres"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/manifestfile"
)

type fakeDriverSink struct {
	plugins []datastore.DriverPlugin
	err     error
}

func (s *fakeDriverSink) AddDriver(p datastore.DriverPlugin) error {
	if s.err != nil {
		return s.err
	}
	s.plugins = append(s.plugins, p)
	return nil
}

type fakeProberSink struct {
	probers []storage.EndpointProber
	err     error
}

func (s *fakeProberSink) AddProber(p storage.EndpointProber) error {
	if s.err != nil {
		return s.err
	}
	s.probers = append(s.probers, p)
	return nil
}

func TestManifestMatchesContract(t *testing.T) {
	var m spi.Manifest
	if err := manifestfile.Read(filepath.Join(".", "extension.json"), &m); err != nil {
		t.Fatalf("read extension.json: %v", err)
	}
	if m.Format != 2 || m.ID != "integrations.datastore-postgres" || m.Version != (spi.Version{Major: 1, Minor: 0, Patch: 0}) {
		t.Fatalf("unexpected manifest header: %+v", m)
	}
	if m.SPI != (spi.Span{Major: 1, MinMinor: 0, MaxMinor: 0}) {
		t.Fatalf("unexpected spi span: %+v", m.SPI)
	}
	if len(m.Units) != 1 {
		t.Fatalf("expected 1 unit, got %d", len(m.Units))
	}
	u := m.Units[0]
	if u.ID != "integrations.datastore-postgres.driver" || u.Register != "Register" {
		t.Fatalf("unexpected unit declaration: %+v", u)
	}
	if len(u.Contributes) != 2 {
		t.Fatalf("expected 2 contributions, got %d", len(u.Contributes))
	}
	wantSlots := map[string]string{
		"datastore.drivers": "in.Drivers",
		"storage.probers":   "in.Probers",
	}
	for _, c := range u.Contributes {
		wantTo, ok := wantSlots[c.Slot]
		if !ok {
			t.Fatalf("unexpected contribution slot %q", c.Slot)
		}
		if c.Major != 1 || c.To != wantTo || !slices.Equal(c.IDs, []string{"postgresql"}) {
			t.Fatalf("unexpected contribution %+v", c)
		}
		delete(wantSlots, c.Slot)
	}
	if len(wantSlots) != 0 {
		t.Fatalf("missing expected slots: %v", wantSlots)
	}
}

func TestRegisterContributesDriverAndProber(t *testing.T) {
	drivers := &fakeDriverSink{}
	probers := &fakeProberSink{}
	if err := datastorepostgres.Register(datastorepostgres.Inputs{
		Drivers: drivers,
		Probers: probers,
	}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if len(drivers.plugins) != 1 {
		t.Fatalf("expected 1 driver plugin, got %d", len(drivers.plugins))
	}
	dp := drivers.plugins[0]
	if dp.ID != "postgresql" || !slices.Equal(dp.Drivers, []string{"postgresql", "postgres", "pg"}) {
		t.Fatalf("unexpected driver plugin metadata: %+v", dp)
	}
	if dp.Open == nil || dp.Probe == nil {
		t.Fatal("driver plugin must wire non-nil Open and Probe callbacks")
	}

	if len(probers.probers) != 1 {
		t.Fatalf("expected 1 prober, got %d", len(probers.probers))
	}
	pr := probers.probers[0]
	if pr.ID != "postgresql" || !slices.Equal(pr.Drivers, []string{"postgresql", "postgres", "pg"}) {
		t.Fatalf("unexpected prober metadata: %+v", pr)
	}
	if pr.Probe == nil {
		t.Fatal("endpoint prober must wire non-nil Probe callback")
	}

	// Verify Probe executes cleanly on invalid endpoint without panicking.
	res := pr.Probe(context.Background(), storage.Endpoint{ID: "pg-empty", Driver: "postgresql"})
	if res.Reachable || res.Error == "" || res.Driver != "postgresql" {
		t.Fatalf("unexpected probe result for empty URI: %+v", res)
	}
}

func TestRegisterValidationAndErrorPropagation(t *testing.T) {
	if err := datastorepostgres.Register(datastorepostgres.Inputs{}); err == nil {
		t.Fatal("expected error when both sinks are nil")
	}

	driverErr := errors.New("driver sink boom")
	if err := datastorepostgres.Register(datastorepostgres.Inputs{
		Drivers: &fakeDriverSink{err: driverErr},
		Probers: &fakeProberSink{},
	}); !errors.Is(err, driverErr) {
		t.Fatalf("expected driver sink error, got %v", err)
	}

	proberErr := errors.New("prober sink boom")
	if err := datastorepostgres.Register(datastorepostgres.Inputs{
		Drivers: &fakeDriverSink{},
		Probers: &fakeProberSink{err: proberErr},
	}); !errors.Is(err, proberErr) {
		t.Fatalf("expected prober sink error, got %v", err)
	}
}
