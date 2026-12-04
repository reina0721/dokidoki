package videoupload_test

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/integrations/videoupload"
	"github.com/reina0721/dokidoki/backend/tests/support/credentialtest"
)

func TestCredentialRotationUsesOnlyAuthorizedAccountEndpoint(t *testing.T) {
	window := credentialtest.New()
	var total, accepted atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		total.Add(1)
		token, bearer := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !bearer || r.Method != "POST" || r.URL.Path != "/stream" || !window.Accept(token) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		accepted.Add(1)
		w.Header().Set("Location", "https://upload.example.test/stream")
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()
	bind := func(token string) func() error {
		v, err := videoupload.Bind(videoupload.Inputs{Settings: videoupload.Settings{Endpoint: srv.URL + "/stream", Token: token}, Client: srv.Client()})
		if err != nil {
			t.Fatal("fixture registration failed")
		}
		return func() error {
			_, err := v.ForTUS(media.TUSCreation{Length: "12"})(t.Context(), media.UploadIntent{ReservationID: "ticket", Owner: "12", Purpose: "video-stream"})
			return err
		}
	}
	window.Exercise(t, bind(window.Old), bind(window.New))
	if total.Load() != 6 || accepted.Load() != 4 {
		t.Fatalf("calls=%d issued=%d", total.Load(), accepted.Load())
	}
}
