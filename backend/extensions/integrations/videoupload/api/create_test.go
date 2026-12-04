package api_test

import (
	"github.com/reina0721/dokidoki/backend/extensions/integrations/videoupload"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/videoupload/api"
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
			var creator api.Reservations
			creator, err := videoupload.Bind(videoupload.Inputs{Settings: videoupload.Settings{Endpoint: srv.URL, Token: "unit"}, Client: srv.Client()})
			if err != nil {
				t.Fatal(err)
			}
			grant, err := creator.Reserve(t.Context(), api.UploadRequest{ByteCount: new(int64(42)), Metadata: "name ZmlsZQ=="})
			loc := grant.Destination
			if loc != tc.want || (err != nil) != (tc.want == "") || calls.Load() != 1 {
				t.Fatalf("loc %q, err %v, calls %d", loc, err, calls.Load())
			}
		})
	}
}
