package router

import (
	"cmp"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/system/http/internal/negotiation"
	"github.com/reina0721/dokidoki/backend/kernel/operation"
)

type Routes struct {
	items  []transport.Route
	owners map[string]string
}
type Layers struct {
	items  []transport.Layer
	owners map[string]string
}

func (*Routes) RouteID(r transport.Route) string { return r.ID }
func (*Layers) LayerID(l transport.Layer) string { return l.ID }

func (r *Routes) AddRoute(v transport.Route) error {
	return r.AddOwnedRoute(v.OperationOwner, v)
}

func (r *Routes) AddOwnedRoute(owner string, v transport.Route) error {
	v.Method = strings.ToUpper(v.Method)
	if owner == "" || v.Handle == nil || !strings.HasPrefix(v.Path, "/") || v.Method == "" || strings.TrimSpace(v.OperationOwner) == "" || strings.TrimSpace(v.OperationName) == "" || v.ID == "" {
		return fmt.Errorf("invalid route %q %q owned by %q", v.Method, v.Path, owner)
	}
	for _, other := range r.items {
		if other.ID == v.ID || other.Method == v.Method && other.Path == v.Path {
			return fmt.Errorf("route %s %s is owned by both %q and %q", v.Method, v.Path, r.owners[other.ID], owner)
		}
	}
	r.items = append(r.items, v)
	if r.owners == nil {
		r.owners = make(map[string]string)
	}
	r.owners[v.ID] = owner
	return nil
}

func (l *Layers) AddLayer(v transport.Layer) error {
	return l.AddOwnedLayer(v.ID, v)
}

func (l *Layers) AddOwnedLayer(owner string, v transport.Layer) error {
	if owner == "" || v.ID == "" || v.Wrap == nil {
		return errors.New("incomplete middleware contribution")
	}
	for _, other := range l.items {
		if other.ID == v.ID || other.Order == v.Order {
			return fmt.Errorf("middleware %q of %q at %d conflicts with %q of %q at %d", other.ID, l.owners[other.ID], other.Order, v.ID, owner, v.Order)
		}
	}
	l.items = append(l.items, v)
	if l.owners == nil {
		l.owners = make(map[string]string)
	}
	l.owners[v.ID] = owner
	return nil
}

// Build checks both the submitted declarations and chi's compiled patterns.
func (routes *Routes) Build(layers *Layers) (*chi.Mux, error) {
	mux := chi.NewRouter()
	ordered := slices.Clone(layers.items)
	slices.SortFunc(ordered, func(a, b transport.Layer) int { return cmp.Compare(a.Order, b.Order) })
	for _, l := range ordered {
		mux.Use(l.Wrap)
	}
	owners := make(map[string]string, len(routes.items))
	for _, r := range routes.items {
		key := r.Method + " " + r.Path
		info := operation.Info{Owner: r.OperationOwner, Name: r.OperationName}
		bound := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			r.Handle.ServeHTTP(w, req.WithContext(operation.With(req.Context(), info)))
		})
		if err := mountRoute(mux, r.Method, r.Path, bound); err != nil {
			return nil, fmt.Errorf("route %s owned by %q: %w", key, routes.owners[r.ID], err)
		}
		owners[key] = routes.owners[r.ID]
	}
	if err := checkMountedRoutes(mux, owners); err != nil {
		return nil, err
	}
	negotiation.Install(mux, routes.items)
	return mux, nil
}
