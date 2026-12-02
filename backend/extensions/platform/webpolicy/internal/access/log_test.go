package access

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/platform/webpolicy/internal/recover"
)

func TestPanicAndAccessLog(t *testing.T) {
	var output bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&output, nil))
	h := AccessLog(logger)(recover.Recover(logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { panic("private-panic-value") })))
	r := httptest.NewRequest("POST", "/route?key=private-token", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 500 || w.Body.String() != "Internal Server Error\n" || strings.Contains(output.String(), "private") || !strings.Contains(output.String(), `"status":500`) {
		t.Fatal(w.Code, w.Body, output.String())
	}
}

func TestAccessLogPreservesResponseWriterCapabilities(t *testing.T) {
	var output bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&output, nil))
	h := AccessLog(logger)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		} else {
			t.Error("wrapped writer lost flushing")
		}
	}))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/path?secret=private", nil))
	if !w.Flushed || strings.Contains(output.String(), "private") || !strings.Contains(output.String(), "status=200") {
		t.Fatal(w.Flushed, output.String())
	}
}
