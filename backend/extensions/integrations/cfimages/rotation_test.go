package cfimages_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/integrations/cfimages"
	"github.com/reina0721/dokidoki/backend/tests/support/credentialtest"
)

func TestCredentialRotationUsesOnlyAuthorizedAccountEndpoint(t *testing.T) {
	window := credentialtest.New()
	var total, accepted atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		total.Add(1)
		token, bearer := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !bearer || r.Method != "POST" || r.URL.Path != "/images" || !window.Accept(token) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		accepted.Add(1)
		fmt.Fprint(w, `{"success":true,"result":{"uploadURL":"https://upload.example.test/image"}}`)
	}))
	defer srv.Close()
	bind := func(token string) func() error {
		bound, err := cfimages.BindSources(cfimages.Inputs{Settings: cfimages.Settings{Endpoint: srv.URL + "/images", Token: token}, Client: srv.Client()})
		v := bound.VideoCover
		if err != nil {
			t.Fatal("fixture registration failed")
		}
		return func() error { _, _, err := v.VideoCover(t.Context(), 11); return err }
	}
	window.Exercise(t, bind(window.Old), bind(window.New))
	if total.Load() != 6 || accepted.Load() != 4 {
		t.Fatalf("calls=%d issued=%d", total.Load(), accepted.Load())
	}
}
