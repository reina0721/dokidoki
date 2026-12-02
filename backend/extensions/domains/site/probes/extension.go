package probes

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/probes/internal"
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
func RegisterHTTP(out transport.Routes, checks *Checks) error {
	for _, r := range []struct {
		path   string
		handle http.HandlerFunc
	}{{"/healthz", internal.Live}, {"/readyz", internal.Ready(checks.check)}} {
		name := "GET " + r.path
		if err := out.AddRoute(transport.Route{ID: name, Method: "GET", Path: r.path, OperationOwner: "probes", OperationName: name, Handle: r.handle}); err != nil {
			return err
		}
	}
	return nil
}
