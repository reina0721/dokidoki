package api_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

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
