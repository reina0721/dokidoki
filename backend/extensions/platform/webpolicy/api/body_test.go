package api

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCookieOnlyBodyAndResponseCachePolicy(t *testing.T) {
	var in struct{ Name string }
	w := httptest.NewRecorder()
	if !Read(w, httptest.NewRequest("POST", "/", strings.NewReader("")), &in) {
		t.Fatal("empty cookie-only body rejected")
	}
	Encode(w, map[string]bool{"success": false})
	if w.Header().Get("Cache-Control") != "" || w.Header().Get("Content-Type") != "application/json; charset=utf-8" || w.Body.String() != "{\"success\":false}\n" {
		t.Fatal(w.Header(), w.Body.String())
	}
	w = httptest.NewRecorder()
	Write(w, map[string]bool{"success": false})
	if w.Header().Get("Cache-Control") != "no-store" || w.Body.String() != "{\"success\":false}\n" {
		t.Fatal(w.Header(), w.Body.String())
	}
}
