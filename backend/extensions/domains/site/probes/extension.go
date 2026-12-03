package probes

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/probes/internal"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type check struct {
	transport.Probe
	owner string
}
type Checks struct{ items []check }

func NewChecks() *Checks                         { return &Checks{} }
func (*Checks) ProbeID(p transport.Probe) string { return p.ID }
func (c *Checks) AddProbe(p transport.Probe) error {
	return c.AddOwnedProbe(p.ID, p)
}
func (c *Checks) AddOwnedProbe(owner string, p transport.Probe) error {
	if owner == "" || strings.TrimSpace(p.ID) == "" || p.Check == nil {
		return errors.New("incomplete readiness probe")
	}
	n, found := slices.BinarySearchFunc(c.items, p.ID, func(v check, id string) int { return strings.Compare(v.ID, id) })
	if found {
		return fmt.Errorf("readiness probe %q owned by both %q and %q", p.ID, c.items[n].owner, owner)
	}
	c.items = slices.Insert(c.items, n, check{p, owner})
	return nil
}
func (c *Checks) check(ctx context.Context) error {
	for _, p := range c.items {
		if err := p.Check(ctx); err != nil {
			return err
		}
	}
	return nil
}

type Settings struct{ RequireHostReady bool }

func Load(ctx context.Context, section config.Section) (Settings, error) {
	if err := ctx.Err(); err != nil {
		return Settings{}, err
	}
	raw, ok := section.Lookup("PROBES_REQUIRE_HOST_READY")
	if !ok {
		return Settings{}, nil
	}
	strict, err := strconv.ParseBool(raw)
	if err != nil {
		return Settings{}, &config.FieldError{Field: "PROBES_REQUIRE_HOST_READY"}
	}
	return Settings{RequireHostReady: strict}, nil
}

// RequirePrimary is selected by releases whose availability depends on a writable primary.
type PrimaryInputs struct {
	Probes  transport.Probes
	Primary transport.Probe
}

func RequirePrimary(in PrimaryInputs) error {
	if in.Primary.ID != "mongo.primary" || in.Primary.Check == nil {
		return errors.New("invalid MongoDB primary readiness capability")
	}
	return in.Probes.AddProbe(in.Primary)
}

type HTTPInputs struct {
	Units    spi.UnitSink
	Settings Settings
	Routes   transport.Routes
	Checks   *Checks
	Observer telemetry.Observer
}

func BindHTTP(in HTTPInputs) error {
	state := internal.NewReadiness(in.Checks.check, in.Settings.RequireHostReady, in.Observer)
	if err := in.Units.Add(host.Unit{ID: "domains.probes.http", Init: func(_ context.Context, scope host.ResourceScope, _ host.TaskScope) error {
		ready := host.Readiness(scope)
		if ready == nil {
			return errors.New("host readiness unavailable during initialization")
		}
		state.Attach(ready)
		return nil
	}, Start: func(_ context.Context, _ host.ResourceScope, tasks host.TaskScope) error {
		return tasks.Go("readiness checks", false, state.Run)
	}}); err != nil {
		return err
	}
	return registerRoutes(in.Routes, state.Check)
}

func Bind(units spi.UnitSink, cfg Settings, out transport.Routes, checks *Checks, observer telemetry.Observer) error {
	return BindHTTP(HTTPInputs{
		Units:    units,
		Settings: cfg,
		Routes:   out,
		Checks:   checks,
		Observer: observer,
	})
}

// RegisterHTTP preserves dependency-only semantics for callers that supply their own lifecycle.
func RegisterHTTP(out transport.Routes, checks *Checks) error {
	return registerRoutes(out, checks.check)
}

func registerRoutes(out transport.Routes, check func(context.Context) error) error {
	for _, r := range []struct {
		path   string
		handle http.HandlerFunc
	}{{"/healthz", internal.Live}, {"/readyz", internal.Ready(check)}} {
		name := "GET " + r.path
		handler := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			transport.MarkProbe(req.Context())
			r.handle(w, req)
		})
		if err := out.AddRoute(transport.Route{ID: name, Method: "GET", Path: r.path, OperationOwner: "probes", OperationName: name, Handle: handler}); err != nil {
			return err
		}
	}
	return nil
}
