package arch_test

import (
	"bytes"
	"encoding/json"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
	"go.mongodb.org/mongo-driver/v2/bson"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestProfileReaderSurvivesPhysicalRemoval(t *testing.T) { joinedViewReplacement(t, "profile") }

func TestVideoReaderSurvivesPhysicalRemoval(t *testing.T) { joinedViewReplacement(t, "video") }

func joinedViewReplacement(t *testing.T, model string) {
	ctx, db := mongotest.MongoDatabase(t, 6*time.Minute)
	f := platformCheckout(t, model+"-independent")
	if err := testcheckout.Copy(f.dir, filepath.Join(f.root, "tests/arch/testdata/feed-reader")); err != nil {
		t.Fatal(err)
	}
	main, err := os.ReadFile(filepath.Join(f.root, "tests/arch/testdata/favoritesremoval/plan/main.go"))
	if err != nil {
		t.Fatal(err)
	}
	writeRemovalFile(t, filepath.Join(f.dir, "cmd/readviews/main.go"), bytes.ReplaceAll(main, []byte("catalog/testshape"), []byte("catalog/readviews")))
	const tag = "dokidoki_independent_store"
	catalog := func(alt bool) {
		selected := []string{"system.config.source", "system.http.accept", "system.telemetry.logger", "platform.sessionguard.cookies", "platform.webpolicy.json", "domains.feedfixture.view-support"}
		if model == "profile" {
			selected = append(selected, "domains.profiles.view-http")
		} else {
			selected = append(selected, "domains.videos.read-http")
		}
		if alt {
			selected = append(selected, "domains.feedfixture.views")
		} else {
			selected = append(selected, "system.mongo.pool", "system.mongo.adapters")
			if model == "profile" {
				selected = append(selected, "domains.profiles.adapter.mongo.composite", "domains.accounts.adapter.mongo.profile-source", "domains.accounts.adapter.mongo.read-exports", "domains.invitations.adapter.mongo.records", "domains.invitations.adapter.mongo.read-exports")
			} else {
				selected = append(selected, "domains.videos.adapter.mongo.read", "domains.blocking.content-policy", "domains.blocking.adapter.mongo.rules")
			}
		}
		slices.Sort(selected)
		data, err := json.Marshal(spi.Profile{Format: 1, ID: "readviews", Selected: selected})
		if err != nil {
			t.Fatal(err)
		}
		writeRemovalFile(t, filepath.Join(f.dir, "extensions/catalog/readviews/profile.json"), data)
		for _, mode := range []string{"generate", "check"} {
			args := []string{mode, "-root", f.dir, "-profile", "readviews"}
			if alt && model == "video" {
				args = append(args, "-tags", tag)
			}
			f.command(mode+" readviews", f.tool, args, 0)
		}
	}
	put := func(collection string, row bson.M) {
		t.Helper()
		if _, err := db.Collection(collection).InsertOne(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	accounts := []map[string]any{{"Key": "r", "UUID": "reader", "Token": "ok", "Hint": "hint", "Email": "reader@invalid", "UID": 7, "Roles": []string{"blocked"}}, {"Key": "m", "UUID": "missing", "Token": "guest", "Hint": "m", "Email": "m@invalid", "UID": 8, "Roles": []string{}}, {"Key": "d", "UUID": "duplicate", "Token": "dupe", "Hint": "dup", "Email": "d@invalid", "UID": 9, "Roles": []string{}}}
	people := []map[string]any{{"Key": "p", "UUID": "reader", "UID": 7, "Name": "Reader"}, {"Key": "a", "UUID": "author", "UID": 2, "Name": "Author"}, {"Key": "d1", "UUID": "duplicate", "UID": 9, "Name": "D1"}, {"Key": "d2", "UUID": "duplicate", "UID": 9, "Name": "D2"}}
	videos := []map[string]any{{"Key": "clip", "ID": 1, "UID": 2, "Name": "One", "Author": "author", "Pending": false}, {"Key": "orphan", "ID": 2, "UID": 44, "Name": "NoAuthor", "Author": "absent", "Pending": false}, {"Key": "pending", "ID": 3, "UID": 2, "Name": "Pending", "Author": "author", "Pending": true}}
	for _, r := range accounts {
		put("user-auths", bson.M{"_id": r["Key"], "UUID": r["UUID"], "uid": r["UID"], "token": r["Token"], "userDataBootstrapHint": r["Hint"], "email": r["Email"], "roles": r["Roles"]})
	}
	for _, r := range people {
		put("user-infos", bson.M{"_id": r["Key"], "UUID": r["UUID"], "uid": r["UID"], "username": r["Name"]})
	}
	for _, r := range videos {
		put("videos", bson.M{"_id": r["Key"], "videoId": r["ID"], "uploaderId": r["UID"], "title": r["Name"], "uploaderUUID": r["Author"], "pendingReview": r["Pending"]})
	}
	put("user-invitation-codes", bson.M{"assigneeUUID": "reader", "invitationCode": "ticket"})
	put("user-settings", bson.M{"UUID": "reader", "currentLocale": "zh-CN"})
	put("blocklists", bson.M{"type": "block", "operatorUUID": "author", "value": "reader"})
	file := filepath.Join(f.binDir, "joined-views.json")
	snap, err := json.Marshal(map[string]any{"Accounts": accounts, "People": people, "Videos": videos, "Codes": []map[string]string{{"UUID": "reader", "Code": "ticket"}}, "Settings": []map[string]string{{"UUID": "reader", "Locale": "zh-CN"}}, "Blocks": []map[string]string{{"Kind": "block", "Author": "author", "Reader": "reader"}}})
	if err != nil {
		t.Fatal(err)
	}
	writeRemovalFile(t, file, snap)
	const cookie = "uuid=reader; token=ok; uid=7"
	cases := []readCase{
		{method: "POST", path: "/user/self", body: "{}", cookie: cookie, fragment: "ticket", cookieCount: 2},
		{method: "POST", path: "/user/self", body: `{"uuid":"reader","token":"wrong"}`, fragment: "非法用户", cookieCount: 6},
		{method: "POST", path: "/user/self", body: `{"uuid":"duplicate","token":"dupe"}`, fragment: "查询数据时出错", cookieCount: 6},
		{method: "POST", path: "/user/self", body: `{"uuid":"missing","token":"guest"}`, fragment: "m@invalid", cookieCount: 2},
		{method: "POST", path: "/user/getUserBootstrapDataByHintController", body: `{"uid":7,"userDataBootstrapHint":"hint"}`, fragment: "zh-CN"},
		{method: "POST", path: "/user/getUserBootstrapDataByHintController", body: `{"uid":7,"userDataBootstrapHint":"old"}`, fragment: "非法用户"},
		{method: "GET", path: "/user/adminGetUserInfo?uid=7", cookie: cookie, fragment: `"totalCount":1`},
		{method: "GET", path: "/user/adminGetUserInfo?uid=7&page=2&pageSize=1&sortBy=username", cookie: cookie, fragment: `"result":[],"totalCount":1`},
		{method: "GET", path: "/user/blocked/info", cookie: cookie, fragment: "reader@invalid"},
		{method: "GET", path: "/user/blocked/info", fragment: "校验未通过"},
		{method: "GET", path: "/video/home", fragment: `"videosCount":1`},
		{method: "GET", path: "/video/home", cookie: cookie + "; user-data-bootstrap-hint=hint", fragment: `"isBlockedByOther":true`},
		{method: "GET", path: "/video/exists?videoId=1", fragment: `"exist":true`},
		{method: "GET", path: "/video/exists?videoId=3", fragment: `"exist":false`},
		{method: "GET", path: "/video?videoId=1", fragment: `"isFollowing":false`},
		{method: "GET", path: "/video?videoId=2", fragment: "未获取到视频"},
		{method: "GET", path: "/video/search?keyword=One", fragment: `"uploader":"Author"`},
	}
	cases = slices.DeleteFunc(cases, func(c readCase) bool { return strings.HasPrefix(c.path, "/user/") != (model == "profile") })
	build := func(name string, tags ...string) string {
		out := filepath.Join(f.binDir, exeName(name))
		args := []string{"build", "-mod=readonly", "-o", out}
		if len(tags) > 0 {
			args = append(args, "-tags", tags[0])
		}
		f.command("build "+name, "go", append(args, "./cmd/readviews"), 0)
		return out
	}
	catalog(false)
	line := string(f.command("native view owners", "go", []string{"list", "-deps", "./cmd/readviews"}, 0))
	paths := []string{"extensions/domains/identity/profiles/internal/store/mongo", "extensions/domains/identity/profiles/adapters/mongo"}
	if model == "video" {
		paths = []string{"extensions/domains/video/videos/internal/persistence", "extensions/domains/community/blocking/internal/store/mongo"}
	}
	for _, name := range append(slices.Clone(paths), "mongo-driver/") {
		if !strings.Contains(line, name) {
			t.Fatal("missing native control", name)
		}
	}
	original := build("original-readviews")
	env := []string{"MONGODB_URI=" + os.Getenv("DOKIDOKI_TEST_MONGODB_URI"), "MONGODB_NAME=" + db.Name()}
	before := serveReadRequests(t, original, env, cases)
	for _, path := range append(slices.Clone(paths), "extensions/system/mongo") {
		f.remove(path)
	}
	catalog(true)
	var tags []string
	if model == "video" {
		negative := f.command("legacy video wrapper still requires its owner", "go", []string{"list", "-deps", "./cmd/readviews"}, 1)
		if !bytes.Contains(negative, []byte("internal/persistence")) && !bytes.Contains(negative, []byte("build constraints exclude")) && !bytes.Contains(negative, []byte("internal/store")) {
			t.Fatal("missing compile diagnosis")
		}
		tags = []string{tag}
	}
	f.startCold()
	list := []string{"list", "-deps", "-test"}
	if len(tags) > 0 {
		list = append(list, "-tags", tags[0])
	}
	deps := string(f.command("independent read views closure", "go", append(list, "./cmd/readviews"), 0))
	independent := build("independent-readviews", tags...)
	mods := string(f.command("linked view modules", "go", []string{"version", "-m", independent}, 0))
	for _, deleted := range []string{"profiles/internal/store", "videos/internal/persistence", "blocking/internal/store/mongo", "go.mongodb.org/mongo-driver/"} {
		if strings.Contains(deps, deleted) || strings.Contains(mods, deleted) {
			t.Fatal("deleted owner survived", deleted)
		}
	}
	if after := serveReadRequests(t, independent, []string{"FEED_SNAPSHOT_FILE=" + file}, cases); !slices.Equal(after, before) {
		for i := range before {
			if after[i] != before[i] {
				t.Fatalf("read case %d %s\nnative %s\nindependent %s", i, cases[i].path, before[i], after[i])
			}
		}
	}
	if rollback := serveReadRequests(t, original, env, cases); !slices.Equal(before, rollback) {
		t.Fatal("same-database rollback changed")
	}
}
