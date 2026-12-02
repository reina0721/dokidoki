package codec

import (
	"context"
	"net/http"
	"reflect"
	"sync"
	"sync/atomic"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

// Requests connects the v1 writer-only JSON API to the observation context
// of its own policy instance. The access layer enrolls its fresh wrapper and
// removes it as ServeHTTP exits, including panic and cancellation paths.
type Requests struct {
	mu     sync.RWMutex
	active map[http.ResponseWriter]context.Context
	used   atomic.Bool
}

func (r *Requests) Track(w http.ResponseWriter, ctx context.Context) func() {
	if reflect.ValueOf(w).Kind() != reflect.Pointer {
		return func() {}
	}
	r.mu.Lock()
	if r.active == nil {
		r.active = make(map[http.ResponseWriter]context.Context)
		r.used.Store(true)
	}
	r.active[w] = ctx
	r.mu.Unlock()
	return func() {
		r.mu.Lock()
		delete(r.active, w)
		r.mu.Unlock()
	}
}

func (r *Requests) report(w http.ResponseWriter, result transport.Result) {
	// Middleware may wrap the registered writer. Only pointers can be keys in
	// this registry; a user-defined value writer may contain a map or slice.
	for depth := 0; w != nil && depth < 64; depth++ {
		if reflect.ValueOf(w).Kind() == reflect.Pointer {
			r.mu.RLock()
			ctx := r.active[w]
			r.mu.RUnlock()
			if ctx != nil {
				transport.ReportResult(ctx, result)
				return
			}
		}
		layer, ok := w.(interface{ Unwrap() http.ResponseWriter })
		if !ok {
			return
		}
		w = unwrap(layer)
	}
}

func unwrap(w interface{ Unwrap() http.ResponseWriter }) (next http.ResponseWriter) {
	// Diagnostic traversal of a third-party wrapper must not change the wire
	// response when its optional method panics.
	defer func() { _ = recover() }()
	return w.Unwrap()
}
