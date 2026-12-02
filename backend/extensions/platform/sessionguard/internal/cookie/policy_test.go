package cookie

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestReadCookies(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Add("Cookie", "uid=0; uuid=first; token=active")
	r.Header.Add("Cookie", "uuid=also-present; email=user@example.test; user-data-bootstrap-hint=hint; unrelated=other")
	want := Cookies{UID: "0", UUID: "first", Token: "active", Email: "user@example.test", BootstrapHint: "hint"}
	if got := ReadCookies(r); got != want {
		t.Fatalf("cookie fields = %+v, want %+v", got, want)
	}

}

func TestCookieLifecycle(t *testing.T) {
	values := Cookies{UID: "7", UUID: "actor", Token: "current", Email: "user@example.test", BootstrapHint: "hint"}
	for _, environment := range []string{"dev", "prod"} {
		policy := NewCookiePolicy(environment, "example.test")
		domain := "example.test"
		if environment == "dev" {
			domain = ""
		}
		tests := []struct {
			name  string
			write func(http.ResponseWriter)
			keys  string
		}{
			{"write", func(w http.ResponseWriter) { policy.Write(w, values) }, "token,email,uid,uuid,user-data-bootstrap-hint"},
			{"refresh", func(w http.ResponseWriter) { policy.Refresh(w, "7", "new-hint") }, "uid,user-data-bootstrap-hint"},
			{"no hint", func(w http.ResponseWriter) { policy.Refresh(w, "7", "") }, ""},
			{"update email", func(w http.ResponseWriter) { policy.WriteEmail(w, "new@example.test") }, "email"},
			{"clear", policy.Clear, "token,email,uid,uid,uuid,user-data-bootstrap-hint"},
		}
		for _, tt := range tests {
			t.Run(environment+"/"+tt.name, func(t *testing.T) {
				w := httptest.NewRecorder()
				tt.write(w)
				var names []string
				for i, cookie := range w.Result().Cookies() {
					names = append(names, cookie.Name)
					if !cookie.HttpOnly || !cookie.Secure || cookie.Path != "/" || cookie.Domain != domain {
						t.Fatalf("incorrect scope for %s", cookie.Name)
					}
					mode := http.SameSiteStrictMode
					if cookie.Name == hintCookie || (cookie.Name == "uid" && !(tt.name == "clear" && i == 3)) {
						mode = http.SameSiteLaxMode
					}
					if cookie.SameSite != mode {
						t.Fatalf("SameSite for %s = %v", cookie.Name, cookie.SameSite)
					}
					if tt.name == "clear" {
						if cookie.Value != "" || cookie.MaxAge >= 0 || !cookie.Expires.Equal(time.Unix(0, 0)) {
							t.Fatalf("cookie %s not expired", cookie.Name)
						}
					} else if cookie.Value == "" || cookie.MaxAge != 365*24*60*60 || time.Until(cookie.Expires) < cookieAge-time.Minute {
						t.Fatalf("wrong value/lifetime for %s", cookie.Name)
					}
				}
				if got := strings.Join(names, ","); got != tt.keys {
					t.Errorf("cookies = %s, want %s", got, tt.keys)
				}
			})
		}
	}
}

type cookieClock struct {
	now   time.Time
	calls int
}

func (c *cookieClock) Now() time.Time { c.calls++; return c.now }

func TestCookieClockExactExpiryAndClear(t *testing.T) {
	c := &cookieClock{now: time.Date(2030, 12, 31, 23, 59, 59, 0, time.FixedZone("local", 9*3600))}
	p := WithClock("prod", "example.test", c)
	for _, op := range []struct {
		write func(http.ResponseWriter)
		count int
	}{
		{func(w http.ResponseWriter) { p.Write(w, Cookies{UID: "0"}) }, 5},
		{func(w http.ResponseWriter) { p.Refresh(w, "0", "hint") }, 2},
		{func(w http.ResponseWriter) { p.WriteEmail(w, "a@example.test") }, 1},
	} {
		c.now = c.now.Add(-31 * 24 * time.Hour)
		before := c.calls
		w := httptest.NewRecorder()
		op.write(w)
		cookies := w.Result().Cookies()
		if c.calls != before+1 || len(cookies) != op.count {
			t.Fatal(c.calls, len(cookies))
		}
		for _, k := range cookies {
			if k.Expires != c.now.UTC().Add(365*24*time.Hour) {
				t.Fatal(k.Name, k.Expires)
			}
		}
	}
	w := httptest.NewRecorder()
	p.Refresh(w, "0", "")
	p.Clear(w)
	cookies := w.Result().Cookies()
	if c.calls != 3 || len(cookies) != 6 {
		t.Fatal(c.calls, len(cookies))
	}
	for _, k := range cookies {
		if !k.Expires.Equal(time.Unix(0, 0)) || k.MaxAge >= 0 {
			t.Fatal(k.Name, k.Expires, k.MaxAge)
		}
	}
}
