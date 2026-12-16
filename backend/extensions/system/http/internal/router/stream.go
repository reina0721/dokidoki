package router

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/kernel/operation"
)

const streamRouteOwner = "system.http.stream"

// OwnedStreamRoute pairs a streaming route declaration with its contributing owner.
type OwnedStreamRoute struct {
	Owner string
	Route transport.StreamRoute
}

// StreamRoutes collects long-lived streaming routes ("transport.stream.routes@1").
type StreamRoutes struct {
	items  []transport.StreamRoute
	owners map[string]string
}

func (*StreamRoutes) StreamRouteID(r transport.StreamRoute) string { return r.ID }

// Items returns registered streaming routes paired with their owners in registration order.
func (r *StreamRoutes) Items() []OwnedStreamRoute {
	if r == nil || len(r.items) == 0 {
		return nil
	}
	out := make([]OwnedStreamRoute, 0, len(r.items))
	for _, item := range r.items {
		out = append(out, OwnedStreamRoute{
			Owner: r.owners[item.ID],
			Route: item,
		})
	}
	return out
}

func (r *StreamRoutes) AddStreamRoute(v transport.StreamRoute) error {
	return r.AddOwnedStreamRoute(v.OperationOwner, v)
}

func (r *StreamRoutes) AddOwnedStreamRoute(owner string, v transport.StreamRoute) error {
	v.Method = strings.ToUpper(strings.TrimSpace(v.Method))
	if owner == "" || v.Handle == nil || !strings.HasPrefix(v.Path, "/") || v.Method == "" || strings.TrimSpace(v.OperationOwner) == "" || strings.TrimSpace(v.OperationName) == "" || strings.TrimSpace(v.ID) == "" {
		return fmt.Errorf("invalid stream route %q %q owned by %q", v.Method, v.Path, owner)
	}
	for _, other := range r.items {
		if other.ID == v.ID || other.Method == v.Method && other.Path == v.Path {
			return fmt.Errorf("stream route %s %s is owned by both %q and %q", v.Method, v.Path, r.owners[other.ID], owner)
		}
	}
	r.items = append(r.items, v)
	if r.owners == nil {
		r.owners = make(map[string]string)
	}
	r.owners[v.ID] = owner
	return nil
}

// Operations returns startup declarations for streaming request log metadata.
func (r *StreamRoutes) Operations() []operation.Info {
	count := 3
	if r != nil {
		count += len(r.items)
	}
	ops := make([]operation.Info, 0, count)
	if r != nil {
		for _, item := range r.items {
			ops = append(ops, operation.Info{Owner: item.OperationOwner, Name: item.OperationName})
		}
	}
	ops = append(ops,
		operation.Info{Owner: streamRouteOwner, Name: "GET /healthz"},
		operation.Info{Owner: streamRouteOwner, Name: "unmatched"},
		operation.Info{Owner: streamRouteOwner, Name: "listener"},
	)
	return ops
}

// Build compiles streaming routes into a chi router without RPC timeout wrappers,
// preserving http.Hijacker and http.Flusher on the underlying ResponseWriter.
func (r *StreamRoutes) Build() (*chi.Mux, error) {
	mux := chi.NewRouter()
	mux.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			info, _ := operation.From(req.Context())
			info.Owner, info.Name = streamRouteOwner, "unmatched"
			info.CorrelationID = operation.NewCorrelationID()
			next.ServeHTTP(w, req.WithContext(transport.BeginRequest(req.Context(), info)))
		})
	})
	owners := make(map[string]string)
	if r != nil {
		for _, item := range r.items {
			key := item.Method + " " + item.Path
			bound := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				item.Handle.ServeHTTP(w, req.WithContext(transport.Dispatch(req.Context(), item.OperationOwner, item.OperationName)))
			})
			if err := mountRoute(mux, item.Method, item.Path, bound); err != nil {
				return nil, fmt.Errorf("stream route %s owned by %q: %w", key, r.owners[item.ID], err)
			}
			owners[key] = r.owners[item.ID]
		}
	}
	if _, hasHealthz := owners["GET /healthz"]; !hasHealthz {
		liveness := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			ctx := transport.Dispatch(req.Context(), streamRouteOwner, "GET /healthz")
			transport.MarkProbe(ctx)
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(http.StatusOK)
			// Loopback container healthcheck liveness payload write requires no retry on client close.
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		})
		if err := mountRoute(mux, http.MethodGet, "/healthz", liveness); err != nil {
			return nil, fmt.Errorf("stream route GET /healthz: %w", err)
		}
		owners["GET /healthz"] = streamRouteOwner
	}
	if err := checkMountedRoutes(mux, owners); err != nil {
		return nil, err
	}
	return mux, nil
}
