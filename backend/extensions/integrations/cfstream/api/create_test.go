package api_test

import (
	"github.com/reina0721/dokidoki/backend/extensions/integrations/cfstream"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/cfstream/api"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestCreatorForwardsMetadataAndRequiresSuccessfulLocation(t *testing.T) {
	for _, tc := range []struct {
		name      string
		status    int
		loc, want string
	}{
		{"created", 201, "https://uploads.test/direct", "https://uploads.test/direct"},
		{"relative location", 200, "/direct", "/direct"},
		{"missing location", 200, "", ""},
		{"rejected despite location", 403, "https://uploads.test/ignored", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.Method != "POST" || r.ContentLength != 0 || r.Header.Get("Tus-Resumable") != "1.0.0" || r.Header.Get("Upload-Length") != "42" || r.Header.Get("Upload-Metadata") != "name ZmlsZQ==" || r.Header.Get("Authorization") != "Bearer unit" {
					t.Error("upstream TUS request changed")
				}
				if tc.loc != "" {
					w.Header().Set("Location", tc.loc)
				}
				w.WriteHeader(tc.status)
			}))
			defer srv.Close()
			var creator api.Creator
			creator, err := cfstream.Bind(cfstream.Inputs{Settings: cfstream.Settings{Endpoint: srv.URL, Token: "unit"}, Client: srv.Client()})
			if err != nil {
				t.Fatal(err)
			}
			loc, err := creator.Create(t.Context(), "42", "name ZmlsZQ==")
			if loc != tc.want || (err != nil) != (tc.want == "") || calls.Load() != 1 {
				t.Fatalf("loc %q, err %v, calls %d", loc, err, calls.Load())
			}
		})
	}
}
