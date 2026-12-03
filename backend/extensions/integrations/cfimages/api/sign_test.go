package api_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/integrations/cfimages"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/cfimages/api"
)

func TestThreePublicViewsReserveTheirOwnFileName(t *testing.T) {
	submissions := make(chan string, 3)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1024); err != nil {
			t.Error(err)
			return
		}
		defer r.MultipartForm.RemoveAll()
		submissions <- r.FormValue("id")
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprint(w, `{"success":true,"result":{"uploadURL":"https://upload.example/direct"}}`)
	}))
	defer server.Close()
	var avatar api.Avatar
	var video api.VideoCover
	var group api.GroupCover
	avatar, video, group, err := cfimages.Register(cfimages.Settings{Endpoint: server.URL, Token: "unit"}, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		prefix string
		send   func(context.Context) (string, string, error)
	}{
		{"avatar-7", func(ctx context.Context) (string, string, error) { return avatar.AvatarUpload(ctx, 7) }},
		{"video-cover-8", func(ctx context.Context) (string, string, error) { return video.VideoCover(ctx, 8) }},
		{"feed-group-cover-group", func(ctx context.Context) (string, string, error) { return group.GroupCover(ctx, "group") }},
	} {
		url, name, err := tc.send(t.Context())
		if err != nil || url != "https://upload.example/direct" || !regexp.MustCompile("^"+tc.prefix+"-[a-f0-9]{32}-[0-9]{13}$").MatchString(name) {
			t.Fatalf("prefix %s, name %q, err %v", tc.prefix, name, err)
		}
		select {
		case submitted := <-submissions:
			if name != submitted {
				t.Error("upstream file name differs from returned name")
			}
		default:
			t.Fatal("missing upstream request")
		}
	}
	if len(submissions) != 0 {
		t.Fatal("extra reservation")
	}
}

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
	signer, err := cfimages.BindPlanned(cfimages.Inputs{Settings: cfimages.Settings{Endpoint: server.URL, Token: "unit"}, Client: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ purpose, prefix string }{{"avatar", "avatar-7"}, {"group-cover", "feed-group-cover-7"}, {"video-cover", "video-cover-7"}} {
		name, created, expires, err := signer.PlanImage(t.Context(), tc.purpose, "7")
		if err != nil || !regexp.MustCompile("^"+tc.prefix+"-[a-f0-9]{32}-[0-9]{13}$").MatchString(name) || expires.Sub(created) != 660*time.Second {
			t.Fatalf("%s returned %q with lifetime %v: %v", tc.purpose, name, expires.Sub(created), err)
		}
		if len(submitted) != 0 {
			t.Fatal("planning submitted an upstream request")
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
