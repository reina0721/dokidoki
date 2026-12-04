package webpolicy

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

type recorder []transport.Layer

func (r *recorder) AddLayer(v transport.Layer) error { *r = append(*r, v); return nil }
func TestFiveLayersDeadlineAndImplicitHEAD(t *testing.T) {
	var layers recorder
	if err := BindAdmission(LayerInputs{Settings: Settings{Environment: "dev"}, Layers: &layers, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}); err != nil {
		t.Fatal(err)
	}
	var ids []string
	mux := chi.NewRouter()
	for i, l := range layers {
		ids = append(ids, l.ID)
		if l.Order != (i+1)*10 {
			t.Fatal(l.ID, l.Order)
		}
		mux.Use(l.Wrap)
	}
	if !slices.Equal(ids, []string{"access-log", "recovery", "cors", "head", "request-timeout"}) {
		t.Fatal(ids)
	}
	mux.Get("/item", func(w http.ResponseWriter, r *http.Request) {
		deadline, ok := r.Context().Deadline()
		if !ok || time.Until(deadline) > 20*time.Second || time.Until(deadline) < 19*time.Second {
			t.Error("request budget", time.Until(deadline))
		}
		w.Header().Set("X-Visit", "one")
		w.WriteHeader(202)
	})
	w := httptest.NewRecorder()
	req := httptest.NewRequest("HEAD", "/item", nil)
	req.Header.Set("Origin", "http://localhost:8080")
	mux.ServeHTTP(w, req)
	if w.Code != 202 || w.Header().Get("X-Visit") != "one" || w.Header().Get("Access-Control-Allow-Credentials") != "true" {
		t.Fatal(w.Code, w.Header())
	}
}
