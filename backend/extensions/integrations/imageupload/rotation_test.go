package imageupload_test

import (
	"fmt"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/integrations/imageupload"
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
		bound, err := imageupload.Bind(imageupload.Inputs{Settings: imageupload.Settings{Endpoint: srv.URL + "/images", Token: token}, Client: srv.Client()})

		if err != nil {
			t.Fatal("fixture registration failed")
		}
		return func() error {
			_, err := bound.IssueImage(t.Context(), media.ImageTicket{AssetName: "video-cover-11"})
			return err
		}
	}
	window.Exercise(t, bind(window.Old), bind(window.New))
	if total.Load() != 6 || accepted.Load() != 4 {
		t.Fatalf("calls=%d issued=%d", total.Load(), accepted.Load())
	}
}
