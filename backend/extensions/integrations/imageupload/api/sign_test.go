package api_test

import (
	"fmt"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/imageupload"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestPlannedGrantSubmitsTheReservedNameAndExpiry(t *testing.T) {
	type fields struct{ name, expiry string }
	submitted := make(chan fields, 1)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1024); err != nil {
			t.Error(err)
			return
		}
		defer r.MultipartForm.RemoveAll()
		submitted <- fields{r.FormValue("id"), r.FormValue("expiry")}
		fmt.Fprint(w, `{"success":true,"result":{"uploadURL":"https://upload.example/direct"}}`)
	}))
	defer server.Close()
	signer, err := imageupload.Bind(imageupload.Inputs{Settings: imageupload.Settings{Endpoint: server.URL, Token: "unit"}, Client: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"object-a", "object-b"} {
		expires := time.Now().UTC().Add(time.Minute)
		if err := signer.CheckImage(t.Context()); err != nil {
			t.Fatal(err)
		}
		if len(submitted) != 0 {
			t.Fatal("configuration check issued a network request")
		}
		url, err := signer.SignImage(t.Context(), name, expires)
		if err != nil || url != "https://upload.example/direct" {
			t.Fatal("grant", url, err)
		}
		select {
		case got := <-submitted:
			if got != (fields{name, expires.UTC().Format(time.RFC3339)}) {
				t.Fatal("submitted plan differed", got)
			}
		default:
			t.Fatal("grant missing its upstream request")
		}
	}
}
