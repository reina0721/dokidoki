package imageupload_test

import (
	"fmt"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"net/http"
	"net/http/httptest"

	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/integrations/imageupload"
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
	for _, tc := range []struct{ purpose, prefix string }{{"avatar", "avatar-7"}, {"group-cover", "feed-group-cover-7"}, {"video-cover", "video-cover-7"}} {
		name := tc.prefix + "-chosen"
		expires := time.Now().UTC().Truncate(time.Second).Add(660 * time.Second)
		if len(submitted) != 0 {
			t.Fatal("planning submitted an upstream request")
		}
		url, err := signer.IssueImage(t.Context(), media.ImageTicket{AssetName: name, ExpiresAt: expires})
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
