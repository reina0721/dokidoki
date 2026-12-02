package httpapi_test

import (
	"encoding/json"
	"fmt"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"
)

func TestAvatarImagesContract(t *testing.T) {
	var id string
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.Header.Get("Authorization") != "Bearer images-test" {
			t.Error("wrong provider request")
		}
		if err := r.ParseMultipartForm(2048); err != nil {
			t.Error(err)
			return
		}
		id = r.FormValue("id")
		exp, err := time.Parse(time.RFC3339, r.FormValue("expiry"))
		if err != nil || time.Until(exp) < 657*time.Second || time.Until(exp) > 661*time.Second {
			t.Error("wrong expiry")
		}
		fmt.Fprint(w, `{"success":true,"result":{"uploadURL":"https://upload.example.test/once"}}`)
	}))
	defer provider.Close()
	ctx, db := mongotest.MongoDatabase(t, 45*time.Second)
	if _, err := db.Collection("user-auths").InsertOne(ctx, bson.M{"uid": int64(7), "UUID": "viewer", "token": "signed-in", "email": "viewer@invalid.test", "emailLowerCase": "viewer@invalid.test"}); err != nil {
		t.Fatal(err)
	}
	server := fixtures.StartWithConfig(t, "dev", db, map[string]string{"CF_IMAGES_ENDPOINT_URL": provider.URL, "CF_IMAGES_TOKEN": "images-test"})
	for _, valid := range []bool{false, true} {
		req, err := http.NewRequestWithContext(t.Context(), "GET", server.URL+"/user/avatar/preUpload", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.AddCookie(&http.Cookie{Name: "uid", Value: "7"})
		if valid {
			req.AddCookie(&http.Cookie{Name: "token", Value: "signed-in"})
		}
		res, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		var body map[string]any
		if err := json.Unmarshal(data, &body); err != nil || res.StatusCode != 200 || body["success"] != valid {
			t.Fatal(res.StatusCode, string(data))
		}
		if valid {
			if matched, _ := regexp.MatchString("^avatar-7-[a-zA-Z0-9]{32}-[0-9]+$", id); !matched || body["userAvatarFilename"] != id || body["userAvatarUploadSignedUrl"] != "https://upload.example.test/once" {
				t.Fatal(body)
			}
		} else if id != "" || len(body) != 2 {
			t.Fatal(body)
		}
	}
}
