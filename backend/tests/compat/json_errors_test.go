package compat_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/loginfixture"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/wiretest"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
)

func TestLoginRejectsMalformedBytesBeforeAccountAccess(t *testing.T) {
	login := loginfixture.NilAccounts(t, wiretest.JSON(t))
	srv := httptest.NewServer(login)
	defer srv.Close()
	_, db := mongotest.MongoDatabase(t, 0)
	full := fixtures.Start(t, "dev", db)
	for _, tc := range []struct {
		name, body string
		code       int
		reply      string
	}{
		{"syntax", "{", 400, "Bad Request\n"},
		{"type", `{"email":42}`, 400, "Bad Request\n"},
		{"trailing", "{} {}", 400, "Bad Request\n"},
		{"size", `{"email":"` + strings.Repeat("x", 1<<20) + `"}`, 413, "Payload Too Large\n"},
	} {
		for _, site := range []struct {
			name, url string
			client    *http.Client
		}{{"nil-accounts", srv.URL, srv.Client()}, {"serverfull", full.URL, full.Client()}} {
			t.Run(site.name+"/"+tc.name, func(t *testing.T) {
				resp, err := site.client.Post(site.url+"/user/login", "application/json", strings.NewReader(tc.body))
				if err != nil {
					t.Fatal(err)
				}
				defer resp.Body.Close()
				b, err := io.ReadAll(resp.Body)
				if err != nil || resp.StatusCode != tc.code || string(b) != tc.reply || resp.Header.Get("Cache-Control") != "" || resp.Header.Get("Content-Type") != "text/plain; charset=utf-8" {
					t.Errorf("unexpected wire response %d %q %v %v", resp.StatusCode, b, resp.Header, err)
				}
			})
		}
	}
}
