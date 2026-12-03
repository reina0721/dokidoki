package codec

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type listWriter struct{}

func (listWriter) Write(w http.ResponseWriter, v any) { Write(w, v) }
func TestFullListBudgetBoundsQueryAndEncodeIncludingCanceledAndLateFailedRows(t *testing.T) {
	l := NewLists(listWriter{}, ListSettings{Active: 1, Waiting: 1})
	begin, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	req := httptest.NewRequest("GET", "/", nil)
	go func() {
		defer close(done)
		l.WriteList(httptest.NewRecorder(), req, func() any { close(begin); <-release; return "ok" }, "busy")
	}()
	<-begin
	ctx, cancel := context.WithCancel(t.Context())
	queued := make(chan struct{})
	w := httptest.NewRecorder()
	go func() {
		defer close(queued)
		l.WriteList(w, req.WithContext(ctx), func() any { t.Error("canceled query ran"); return nil }, "busy")
	}()
	deadline := time.Now().Add(time.Second)
	for len(l.waiting) != 1 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	full := httptest.NewRecorder()
	l.WriteList(full, req, func() any { t.Fatal("overflow materialized a list"); return nil }, "busy")
	if full.Body.String() != "\"busy\"\n" || len(l.active) != 1 || len(l.waiting) != 1 {
		t.Fatal("incorrect bounded overflow response", full.Body.String())
	}
	cancel()
	<-queued
	if w.Body.String() != full.Body.String() || len(l.waiting) != 0 {
		t.Fatal("canceled claim leaked")
	}
	close(release)
	<-done
	broken := httptest.NewRecorder()
	l.WriteList(broken, req, func() any { return []any{"first", func() {}} }, "busy")
	if broken.Body.Len() != 0 || len(l.active) != 0 || broken.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("late failure published a prefix or leaked its slot")
	}
	defer func() {
		if recover() == nil || len(l.active) != 0 {
			t.Error("panic leaked list slot")
		}
	}()
	l.WriteList(httptest.NewRecorder(), req, func() any { panic("aborted") }, "busy")
}

type listSection map[string]string

func (s listSection) Lookup(k string) (string, bool) { v, ok := s[k]; return v, ok }
func TestCompleteListLimitsValidateBeforeReads(t *testing.T) {
	for _, bad := range []listSection{{"WEBPOLICY_LIST_ACTIVE": "129"}, {"WEBPOLICY_LIST_WAITING": "-1"}, {"WEBPOLICY_LIST_ACTIVE": "text"}} {
		if _, err := LoadLists(t.Context(), bad); err == nil {
			t.Fatal("invalid list budget accepted")
		}
	}
	cfg, err := LoadLists(t.Context(), listSection{})
	if err != nil || cfg.Active != 8 || cfg.Waiting != 128 {
		t.Fatal(cfg, err)
	}
	rollback, err := LoadLists(t.Context(), listSection{"WEBPOLICY_LIST_ACTIVE": "0"})
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	NewLists(listWriter{}, rollback).WriteList(w, httptest.NewRequest("GET", "/", nil), func() any { return "rollback" }, "busy")
	if w.Body.String() != "\"rollback\"\n" {
		t.Fatal(w.Body.String())
	}
}
