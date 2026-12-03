package factorhttp

import (
	"context"
	"encoding/json"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/action"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

type languageRoutes map[string]http.Handler

func (r languageRoutes) AddRoute(v transport.Route) error { r[v.Path] = v.Handle; return nil }

type languageCodec struct{}

func (languageCodec) Read(_ http.ResponseWriter, r *http.Request, dst any) bool {
	return json.NewDecoder(r.Body).Decode(dst) == nil
}
func (languageCodec) Write(http.ResponseWriter, any) {}

type languageCookies struct{}

func (languageCookies) Read(*http.Request) CookieValues { return CookieValues{} }

type languageCapture struct {
	calls int
	input action.Input
	bound bool
}

func (c *languageCapture) SendCode(_ context.Context, in action.Input, bound bool) action.Delivery {
	c.calls++
	c.input = in
	c.bound = bound
	return action.Delivery{}
}

func TestSendRoutesSelectLanguageOnDecodedBody(t *testing.T) {
	for _, tc := range []struct{ body, want string }{
		{`{}`, "zh-Hans-CN"}, {`{"clientLanguage":""}`, "zh-Hans-CN"}, {`{"clientLanguage":"EN-us"}`, "zh-Hans-CN"},
		{`{"clientLanguage":"ii"}`, "en"}, {`{"clientLanguage":"zh_Hant_HK"}`, "zh-Hant-TW"}, {`{"Language":"ja"}`, "zh-Hans-CN"},
		{`{"clientLanguage":{}`, ""},
	} {
		t.Run(tc.body, func(t *testing.T) {
			t.Parallel()
			capture := new(languageCapture)
			routes := languageRoutes{}
			if err := addSend(routes, languageCodec{}, languageCookies{}, capture); err != nil {
				t.Fatal(err)
			}
			for path, handler := range routes {
				req := httptest.NewRequest("POST", path, strings.NewReader(tc.body))
				req.Header.Set("Accept-Language", "fr")
				before := capture.calls
				handler.ServeHTTP(httptest.NewRecorder(), req)
				if tc.want == "" {
					if capture.calls != before {
						t.Fatal("invalid JSON reached the sender")
					}
					continue
				}
				// A zero choice would consult this unrelated raw value again.
				if capture.calls != before+1 || capture.input.Language.Or("vi").Tag() != tc.want ||
					capture.bound != strings.Contains(path, "2FA") {
					t.Fatalf("send route %s did not supply its selected language %s", path, tc.want)
				}
			}
		})
	}
}
