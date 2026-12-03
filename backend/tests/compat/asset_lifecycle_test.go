package compat_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/compat/testsupport"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func TestAvatarIssuanceProfileReferenceAndSelectedInventory(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 2*time.Minute)
	reservations := db.Collection("media-asset-reservations")
	refs := db.Collection("media-asset-references")
	const token = "fixture-token"
	const grant = "https://direct.invalid/upload?signature=private-fixture"
	var calls atomic.Int32
	var lose atomic.Bool
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if err := r.ParseMultipartForm(4096); err != nil {
			t.Error(err)
			return
		}
		defer r.MultipartForm.RemoveAll()
		name := r.FormValue("id")
		if r.Method != "POST" || r.Header.Get("Authorization") != "Bearer "+token || name == "" {
			t.Error("upstream request changed")
		}
		var row struct {
			Expires                time.Time `bson:"expiresAt"`
			Owner, Purpose, Status string
		}
		if err := reservations.FindOne(r.Context(), bson.M{"name": name}).Decode(&row); err != nil || row.Owner != "17" || row.Purpose != "avatar" || row.Status != "reserved" || row.Expires.UTC().Format(time.RFC3339) != r.FormValue("expiry") {
			t.Error("upstream called before durable reservation", row, err)
		}
		if lose.Load() {
			http.Error(w, "ambiguous", 503)
			return
		}
		fmt.Fprintf(w, `{"success":true,"result":{"uploadURL":%q}}`, grant)
	}))
	defer remote.Close()
	for _, uid := range []int64{17, 18} {
		id := strconv.FormatInt(uid, 10)
		_, err := db.Collection("user-auths").InsertOne(ctx, bson.M{"uid": uid, "UUID": "actor-" + id, "token": token + id, "email": id + "@example.test", "emailLowerCase": id + "@example.test", "roles": bson.A{"writer"}})
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Collection("rbac-roles").InsertOne(ctx, bson.M{"roleName": "writer", "apiPathPermissions": bson.A{"/user/update/info"}}); err != nil {
		t.Fatal(err)
	}
	site := fixtures.StartWithConfig(t, "dev", db, map[string]string{"CF_IMAGES_ENDPOINT_URL": remote.URL, "CF_IMAGES_TOKEN": token})
	call := func(method, path, payload string, uid int) ([]byte, bool) {
		t.Helper()
		cookie := ""
		if uid != 0 {
			cookie = fmt.Sprintf("uuid=actor-%d; uid=%d; token=%s", uid, uid, token+strconv.Itoa(uid))
		}
		status, _, body, err := testsupport.RequestWithHeaders(ctx, site.Client(), site.URL, method, path, payload, cookie)
		var result struct{ Success bool }
		if err != nil || status != 200 || json.Unmarshal(body, &result) != nil {
			t.Fatal("unexpected response", status, string(body), err)
		}
		return body, result.Success
	}
	body, ok := call("GET", "/user/avatar/preUpload", "", 0)
	if ok || calls.Load() != 0 {
		t.Fatal("unauthenticated signing", string(body))
	}
	body, ok = call("GET", "/user/avatar/preUpload", "", 17)
	var reply struct{ UserAvatarFilename string }
	if !ok || json.Unmarshal(body, &reply) != nil || !strings.HasPrefix(reply.UserAvatarFilename, "avatar-17-") {
		t.Fatal("signing failed", string(body))
	}
	name := reply.UserAvatarFilename
	want := fmt.Sprintf(`{"success":true,"message":"准备开始上传头像","userAvatarUploadSignedUrl":%q,"userAvatarFilename":%q}`+"\n", grant, name)
	if string(body) != want {
		t.Fatal("avatar wire", string(body), want)
	}
	change := func(uid int, value any) {
		t.Helper()
		input, err := json.Marshal(map[string]any{"username": "User" + strconv.Itoa(uid), "avatar": value})
		if err != nil {
			t.Fatal(err)
		}
		raw, ok := call("POST", "/user/update/info", string(input), uid)
		if !ok {
			t.Fatal("profile write", string(raw))
		}
	}
	count := func(col *mongo.Collection, f bson.M, want int64) {
		t.Helper()
		got, e := col.CountDocuments(ctx, f)
		if e != nil || got != want {
			t.Fatal(col.Name(), got, want, e)
		}
	}
	change(17, name)
	change(17, name)
	count(refs, bson.M{"source": "pending", "owner": "17"}, 1)
	count(db.Collection("user-infos"), bson.M{"UUID": "actor-17", "avatar": name}, 1)
	change(18, name)
	count(refs, bson.M{"source": "ownership-mismatch"}, 1)
	change(17, "https://legacy.invalid/private?key=original")
	count(refs, bson.M{"source": "external"}, 1)
	change(18, nil)
	count(refs, bson.M{"owner": "18", "source": "default", "asset": bson.M{"$exists": false}}, 1)
	lose.Store(true)
	body, ok = call("GET", "/user/avatar/preUpload", "", 17)
	if ok || calls.Load() != 2 {
		t.Fatal("uncertain signing changed retry count", calls.Load(), string(body))
	}
	// The fixed providers supply no authenticated completion event. Late and replayed HTTP messages cannot upgrade a reservation.
	for _, object := range []string{name, name, "unknown-object"} {
		payload, _ := json.Marshal(map[string]string{"name": object, "status": "ready"})
		status, _, _, err := testsupport.RequestWithHeaders(ctx, site.Client(), site.URL, "POST", "/assets/provider/callback", string(payload), "")
		if err != nil || status != http.StatusNotFound {
			t.Fatal("unsupported completion was accepted", status, err)
		}
	}
	count(reservations, bson.M{"status": bson.M{"$in": bson.A{"uploaded", "ready", "deleted"}}}, 0)
	count(reservations, bson.M{"status": "issuing-unknown"}, 1)
	count(reservations, bson.M{"status": "issued"}, 1)
	// Simulate a previous server writing business rows without the new journal.
	oldAssetWrite(t, ctx, db)
	if _, e := db.Collection("feed-groups").InsertOne(ctx, bson.M{"feedGroupUuid": "old-group", "customCover": "old-cover"}); e != nil {
		t.Fatal(e)
	}
	if _, e := db.Collection("removed-videos").InsertOne(ctx, bson.M{"videoId": 99, "videoPart": bson.A{bson.M{"link": "https://old-writer.invalid/play"}}}); e != nil {
		t.Fatal(e)
	}
	// Run the real maintenance command. Its output is safe for an operator and
	// requesting inventory twice must never alter an asset or reference.
	exe := filepath.Join(mongotest.PrivateDir(t), "asset-maintenance.exe")
	build := exec.CommandContext(ctx, "go", "build", "-o", exe, "./cmd/data-maintenance")
	build.Dir = filepath.Join("..", "..")
	build.Env = testcheckout.BuildEnv()
	if out, e := build.CombinedOutput(); e != nil {
		t.Fatalf("build maintenance: %s %v", out, e)
	}
	for range 2 {
		cmd := exec.CommandContext(ctx, exe)
		cmd.Env = append(testcheckout.RuntimeEnv(), "MONGODB_URI="+os.Getenv("DOKIDOKI_TEST_MONGODB_URI"), "MONGODB_NAME="+db.Name(), "MONGO_MAINTENANCE_MODE=retention", "MONGO_MAINTENANCE_REPORT=assets")
		out, e := cmd.CombinedOutput()
		if e != nil {
			t.Fatalf("inventory: %s %v", out, e)
		}
		var report struct {
			Retention []struct {
				Owner, View, Class string
				Count              int64
			}
		}
		if e = json.Unmarshal(out, &report); e != nil {
			t.Fatal("inventory format", string(out), e)
		}
		seen := map[string]int64{}
		for _, row := range report.Retention {
			if row.Owner != "assets" {
				t.Fatal("unexpected operator action", row.Owner)
			}
			seen[row.Class] = row.Count
			seen[row.View+"/"+row.Class] = row.Count
		}
		if seen["issued"] != 1 || seen["issuing-unknown"] != 1 || seen["external"] != 1 || seen["pending"] != 0 || seen["profiles/untracked"] != 1 || seen["groups/untracked"] != 1 || seen["videos/untracked"] != 1 {
			t.Fatal("inventory counts", seen)
		}
		for _, s := range []string{name, grant, token, "legacy.invalid", "old-writer.invalid", "actor-17"} {
			if bytes.Contains(out, []byte(s)) {
				t.Fatal("operator report contained media identity or credentials")
			}
		}
	}
	cmd := exec.CommandContext(ctx, exe)
	cmd.Env = append(testcheckout.RuntimeEnv(), "MONGODB_URI="+os.Getenv("DOKIDOKI_TEST_MONGODB_URI"), "MONGODB_NAME="+db.Name(), "MONGO_MAINTENANCE_MODE=delete", "MONGO_MAINTENANCE_REPORT=assets")
	if err := cmd.Run(); err == nil {
		t.Fatal("read-only release accepted deletion")
	}
	count(reservations, bson.M{}, 2)
	count(refs, bson.M{}, 2)
	for _, col := range []*mongo.Collection{reservations, refs} {
		cur, err := col.Find(ctx, bson.M{})
		if err != nil {
			t.Fatal(err)
		}
		for cur.Next(ctx) {
			for _, s := range []string{grant, token, "legacy.invalid"} {
				if bytes.Contains(cur.Current, []byte(s)) {
					t.Fatal("asset ledger retained private locator")
				}
			}
		}
		if err = cur.Err(); err != nil {
			t.Fatal(err)
		}
		if err = cur.Close(ctx); err != nil {
			t.Fatal(err)
		}
	}
}
