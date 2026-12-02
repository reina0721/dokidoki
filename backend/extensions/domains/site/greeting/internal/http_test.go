package internal

import (
	"net/http/httptest"
	"testing"
)

func TestGreeting(t *testing.T) {
	for _, tc := range []struct{ path, want string }{{"/", "Hello World"}, {"/02/koa/hello?something=Beautiful", "Hello Beautiful World"}, {"/?something=Beautiful&something=other", "Hello World"}} {
		w := httptest.NewRecorder()
		Hello(w, httptest.NewRequest("GET", tc.path, nil))
		if w.Code != 200 || w.Body.String() != tc.want || w.Header().Get("Content-Type") != "text/plain; charset=utf-8" {
			t.Fatal(tc.path, w.Code, w.Body.String(), w.Header())
		}
	}
}
