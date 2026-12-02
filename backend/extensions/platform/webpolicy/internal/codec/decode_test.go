package codec

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestUserBodyDecoder(t *testing.T) {
	for _, tc := range []struct {
		s      string
		ok     bool
		status int
	}{{"", true, 200}, {`{"username":"reader"}`, true, 200}, {"{} {}", false, 400}, {"{", false, 400}, {`{"username":"` + strings.Repeat("a", 1<<20) + `"}`, false, 413}} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/", strings.NewReader(tc.s))
		var dest map[string]any
		if ok := Read(w, r, &dest); ok != tc.ok || w.Code != tc.status {
			t.Fatalf("length %d: %t, %d", len(tc.s), ok, w.Code)
		}
	}
}
func TestDomainBodyDecoder(t *testing.T) {
	for _, tc := range []struct {
		body           string
		typed, proceed bool
		status         int
	}{
		{"", true, true, 200}, {`{"name":true}`, false, true, 200}, {`{"name":"ok","extra":1}`, true, true, 200},
		{`{"name":true} {}`, false, false, 400}, {`{"name":true} !`, false, false, 400}, {`{"name":`, false, false, 400},
		{`{"name":true}` + strings.Repeat(" ", 1<<20), false, false, 413},
	} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/", strings.NewReader(tc.body))
		var dest struct {
			Name string `json:"name"`
		}
		typed, proceed := Decode(w, r, &dest, true)
		if typed != tc.typed || proceed != tc.proceed || w.Code != tc.status {
			t.Fatalf("body length %d: typed=%t proceed=%t status=%d", len(tc.body), typed, proceed, w.Code)
		}
	}
}
