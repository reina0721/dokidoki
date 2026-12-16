package cors

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func TestCORSMethodNegotiation(t *testing.T) {
	h := CORS(Settings{AllowedOrigins: []string{"https://site.example"}})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))
	for _, tc := range []struct {
		name, method, requested, origin string
		status                          int
		vary                            []string
	}{
		{"ordinary", "GET", "", "https://site.example", 418, []string{"Origin"}},
		{"extension", "PURGE", "", "https://site.example", 418, []string{"Origin"}},
		{"preflight", "OPTIONS", "POST", "https://site.example", 204, []string{"Origin", "Access-Control-Request-Method", "Access-Control-Request-Headers"}},
		{"preflight extension", "OPTIONS", "PURGE", "https://site.example", 204, []string{"Origin", "Access-Control-Request-Method", "Access-Control-Request-Headers"}},
		{"denied", "OPTIONS", "POST", "https://unknown.example", 403, []string{"Origin", "Accept-Language"}},
		{"missing origin", "OPTIONS", "POST", "", 418, []string{"Origin"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, "/", nil)
			if tc.origin != "" {
				r.Header.Add("Origin", tc.origin)
				r.Header.Add("Origin", "https://unused.example")
			}
			r.Header.Set("Access-Control-Request-Method", tc.requested)
			r.Header.Set("Access-Control-Request-Headers", "x-foo, x-bar")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.status || !slices.Equal(w.Header().Values("Vary"), tc.vary) {
				t.Fatal(w.Code, w.Header())
			}
			origins := w.Header().Values("Access-Control-Allow-Origin")
			if tc.origin == "https://site.example" {
				if !slices.Equal(origins, []string{tc.origin}) || w.Header().Get("Access-Control-Allow-Credentials") != "true" {
					t.Fatal(w.Header())
				}
			} else if len(origins) > 0 {
				t.Fatal(w.Header())
			}
			if tc.status == 204 && (w.Header().Get("Access-Control-Allow-Methods") != "GET, HEAD, POST, PUT, PATCH, DELETE, OPTIONS" || w.Header().Get("Access-Control-Allow-Headers") != "x-foo, x-bar") {
				t.Fatal(w.Header())
			}
		})
	}
}

func TestCredentialedPreflight(t *testing.T) {
	handler := CORS(Settings{Environment: "prod", RootDomain: "dokidoki.example"})(http.NotFoundHandler())
	for _, tc := range []struct {
		origin string
		status int
	}{
		{"https://console.dokidoki.example", 204}, {"https://unrelated.example", 403}, {"https://fakedokidoki.example", 403}, {"null", 403},
	} {
		r := httptest.NewRequest("OPTIONS", "/rbac/getRbacRole", nil)
		r.Header.Set("Origin", tc.origin)
		r.Header.Set("Access-Control-Request-Method", "GET")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != tc.status || (w.Header().Get("Access-Control-Allow-Origin") == tc.origin) != (tc.status == 204) {
			t.Errorf("%s: %d", tc.origin, w.Code)
		}
	}
}

type corsSection map[string]string

func (s corsSection) Lookup(k string) (string, bool) { v, ok := s[k]; return v, ok }

func TestHybridWebViewSchemeOriginsAndClientPlatformHeader(t *testing.T) {
	// 1. Explicit CORS_ALLOWED_ORIGINS in prod accepts hybrid custom-scheme origins and rejects dangerous pseudo-schemes.
	cfg, err := Load(t.Context(), corsSection{
		"SERVER_ENV":           "prod",
		"CORS_ALLOWED_ORIGINS": "https://app.dokidoki.example, tauri://localhost, http://tauri.localhost, https://tauri.localhost, capacitor://localhost, dokidoki://localhost, my-app+v1.2://app.local:8443",
	})
	if err != nil {
		t.Fatalf("Load explicit hybrid origins: %v", err)
	}
	prodHandler := CORS(cfg)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	for _, allowed := range []string{
		"https://app.dokidoki.example",
		"tauri://localhost",
		"http://tauri.localhost",
		"https://tauri.localhost",
		"capacitor://localhost",
		"dokidoki://localhost",
		"my-app+v1.2://app.local:8443",
	} {
		pre := httptest.NewRequest(http.MethodOptions, "/api/v1/auth/login", nil)
		pre.Header.Set("Origin", allowed)
		pre.Header.Set("Access-Control-Request-Method", "POST")
		w := httptest.NewRecorder()
		prodHandler.ServeHTTP(w, pre)
		if w.Code != http.StatusNoContent || w.Header().Get("Access-Control-Allow-Origin") != allowed {
			t.Fatalf("expected %s preflight 204, got %d (%v)", allowed, w.Code, w.Header())
		}
		if !slices.ContainsFunc(splitCSV(w.Header().Get("Access-Control-Allow-Headers")), func(v string) bool {
			return equalFoldTrim(v, "X-Client-Platform")
		}) {
			t.Fatalf("expected X-Client-Platform in default Access-Control-Allow-Headers, got %q", w.Header().Get("Access-Control-Allow-Headers"))
		}

		preExplicit := httptest.NewRequest(http.MethodOptions, "/api/v1/auth/login", nil)
		preExplicit.Header.Set("Origin", allowed)
		preExplicit.Header.Set("Access-Control-Request-Method", "POST")
		preExplicit.Header.Set("Access-Control-Request-Headers", "Content-Type, X-Client-Platform")
		wExp := httptest.NewRecorder()
		prodHandler.ServeHTTP(wExp, preExplicit)
		if wExp.Code != http.StatusNoContent || wExp.Header().Get("Access-Control-Allow-Headers") != "Content-Type, X-Client-Platform" {
			t.Fatalf("expected echoed X-Client-Platform preflight header, got %d %q", wExp.Code, wExp.Header().Get("Access-Control-Allow-Headers"))
		}
	}

	// Dangerous browser pseudo-schemes and malformed origins must be rejected at config load time.
	for _, bad := range []string{
		"javascript:alert(1)",
		"javascript://localhost",
		"data:text/html,hi",
		"data://localhost",
		"blob:https://dokidoki.example/123",
		"blob://localhost",
		"file:///etc/passwd",
		"file://localhost",
		"vbscript://localhost",
		"about:blank",
		"about://localhost",
		"1bad://localhost",
		"bad_scheme://localhost",
		"tauri://*.localhost",
		"tauri://user:pass@localhost",
		"tauri://localhost/path",
		"tauri://localhost?q=1",
		"tauri://localhost#frag",
		"tauri://",
	} {
		if _, err := Load(t.Context(), corsSection{"CORS_ALLOWED_ORIGINS": bad}); err == nil {
			t.Fatalf("expected dangerous or malformed origin %q to be rejected", bad)
		}
	}

	// 2. Dynamic runtimecfg origins also accept valid hybrid origins and strip dangerous pseudo-schemes.
	dynHandler := CORSWithRuntime(Settings{Environment: "prod"}, func(_ context.Context) []string {
		return []string{"tauri://localhost", "capacitor://localhost", "javascript://localhost", "file://localhost"}
	})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	for _, tc := range []struct {
		origin string
		allow  bool
	}{
		{"tauri://localhost", true},
		{"capacitor://localhost", true},
		{"javascript://localhost", false},
		{"file://localhost", false},
		{"dokidoki://localhost", false},
	} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/session", nil)
		req.Header.Set("Origin", tc.origin)
		w := httptest.NewRecorder()
		dynHandler.ServeHTTP(w, req)
		got := w.Header().Get("Access-Control-Allow-Origin") == tc.origin
		if got != tc.allow {
			t.Fatalf("dynamic origin %s: got allow=%v, want %v", tc.origin, got, tc.allow)
		}
	}

	// 3. In dev and test modes, hybrid local WebView origins are allowed alongside localhost loopbacks,
	// while arbitrary unconfigured schemes and pseudo-schemes remain blocked.
	for _, env := range []string{"dev", "test"} {
		devHandler := CORS(Settings{Environment: env})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))
		for _, tc := range []struct {
			origin string
			allow  bool
		}{
			{"http://localhost:3000", true},
			{"http://127.0.0.1:5173", true},
			{"tauri://localhost", true},
			{"http://tauri.localhost", true},
			{"https://tauri.localhost", true},
			{"capacitor://localhost", true},
			{"evil://localhost", false},
			{"javascript://localhost", false},
			{"file://localhost", false},
		} {
			req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
			req.Header.Set("Origin", tc.origin)
			w := httptest.NewRecorder()
			devHandler.ServeHTTP(w, req)
			got := w.Header().Get("Access-Control-Allow-Origin") == tc.origin
			if got != tc.allow {
				t.Fatalf("env=%s origin=%s: got allow=%v, want %v", env, tc.origin, got, tc.allow)
			}
		}
	}
}

func splitCSV(s string) []string {
	var out []string
	var cur []byte
	for i := 0; i < len(s); i++ {
		if s[i] == ',' {
			out = append(out, string(cur))
			cur = cur[:0]
			continue
		}
		cur = append(cur, s[i])
	}
	if len(cur) > 0 {
		out = append(out, string(cur))
	}
	return out
}

func equalFoldTrim(a, b string) bool {
	for len(a) > 0 && a[0] == ' ' {
		a = a[1:]
	}
	for len(a) > 0 && a[len(a)-1] == ' ' {
		a = a[:len(a)-1]
	}
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		ca, cb := a[i], b[i]
		if ca >= 'A' && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if cb >= 'A' && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}
