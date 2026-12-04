package observationwire_test

import (
	"bytes"
	"context"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/probes"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	httpobservation "github.com/reina0721/dokidoki/backend/tests/observationfixture"
)

type probeUnit struct{ unit host.Unit }

func (u *probeUnit) Add(v host.Unit) error { u.unit = v; return nil }

type probeRoutes []transport.Route

func (rs *probeRoutes) AddRoute(v transport.Route) error { *rs = append(*rs, v); return nil }

func TestProbePanicKeepsExistingHTTPRecoveryAndWorker(t *testing.T) {
	var unit probeUnit
	var routes probeRoutes
	checks := probes.NewChecks()
	first := true
	if err := checks.AddProbe(transport.Probe{ID: "fixture", Check: func(context.Context) error {
		if first {
			first = false
			panic("private dependency panic")
		}
		return nil
	}}); err != nil {
		t.Fatal(err)
	}
	if err := probes.BindHTTP(probes.HTTPInputs{Units: &unit, Routes: &routes, Checks: checks}); err != nil {
		t.Fatal(err)
	}
	app, err := host.New(host.Plan{Units: []host.Unit{unit.unit}}, host.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := app.Stop(context.Background()); err != nil {
			t.Error(err)
		}
	})
	var sink bytes.Buffer
	mux, _, err := httpobservation.Build(slog.New(slog.NewJSONHandler(&sink, nil)), routes...)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		status int
		body   string
	}{{500, "Internal Server Error\n"}, {200, "{\"status\":\"ready\"}"}} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", "/readyz", nil))
		if w.Code != tc.status || w.Body.String() != tc.body {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	if strings.Contains(sink.String(), "private") || strings.Count(sink.String(), "request panicked") != 1 {
		t.Fatal("missing or unsafe recovery", sink.String())
	}
}
