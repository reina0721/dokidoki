package arch_test

import (
	"bytes"
	"encoding/json"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/manifestfile"
	"go.mongodb.org/mongo-driver/v2/bson"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestProfileReaderSurvivesPhysicalRemoval(t *testing.T) { joinedViewReplacement(t, "profile") }

func TestVideoReaderSurvivesPhysicalRemoval(t *testing.T) { joinedViewReplacement(t, "video") }

func joinedViewUnits(model string, alt bool) []string {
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
			selected = append(selected, "domains.videos.adapter.mongo.read", "domains.blocking.content-policy", "domains.blocking.adapter.mongo.rules",
				"domains.blocking.adapter.mongo.incoming-source", "domains.blocking.adapter.mongo.incoming-setup",
				"domains.profiles.adapter.mongo.video-source", "domains.profiles.adapter.mongo.video-setup",
				"domains.profiles.adapter.mongo.video-tag-payload", "domains.profiles.adapter.mongo.video-tag-setup")
		}
	}
	slices.Sort(selected)
	return selected
}

// Exercise the real declarations without requiring a source-removal checkout.
func TestJoinedReaderSourceBindings(t *testing.T) {
	root := projectRoot(t)
	var manifests []spi.Manifest
	patterns := append(slices.Clone(registrationManifests), "tests/arch/testdata/feed-reader/extensions/domains/community/feedfixture/extension.json")
	for _, pattern := range patterns {
		files, err := filepath.Glob(filepath.Join(root, pattern))
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			var ext manifestfile.ExtensionFile
			if err := manifestfile.Read(file, &ext); err != nil {
				t.Fatal(err)
			}
			manifests = append(manifests, ext.Manifest)
		}
	}
	for _, model := range []string{"profile", "video"} {
		for _, alt := range []bool{false, true} {
			profile := spi.Profile{Format: 1, ID: "readviews", Selected: joinedViewUnits(model, alt)}
			if _, err := assemble.Resolve(profile, manifests); err != nil {
				t.Fatalf("%s independent=%t: %v", model, alt, err)
			}
		}
	}
}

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
	catalog := func(alt bool) {
		selected := joinedViewUnits(model, alt)
		data, err := json.Marshal(spi.Profile{Format: 1, ID: "readviews", Selected: selected})
		if err != nil {
			t.Fatal(err)
		}
		writeRemovalFile(t, filepath.Join(f.dir, "extensions/catalog/readviews/profile.json"), data)
		for _, mode := range []string{"generate", "check"} {
			args := []string{mode, "-root", f.dir, "-profile", "readviews"}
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
	build := func(name string) string {
		out := filepath.Join(f.binDir, exeName(name))
		args := []string{"build", "-mod=readonly", "-o", out}
		f.command("build "+name, "go", append(args, "./cmd/readviews"), 0)
		return out
	}
	catalog(false)
	line := string(f.command("native view owners", "go", []string{"list", "-deps", "./cmd/readviews"}, 0))
	owners := []string{"identity/profiles"}
	if model == "video" {
		owners = append(owners, "video/videos", "community/blocking")
	} else {
		owners = append(owners, "identity/accounts", "identity/invitations")
	}
	var paths []string
	for _, owner := range owners {
		for _, dir := range []string{"adapters/mongo", "internal/store/mongo"} {
			paths = append(paths, "extensions/domains/"+owner+"/"+dir)
		}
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
	// Import a removed registration explicitly to prove that this checkout
	// cannot accidentally satisfy it from the warmed module or build cache.
	missing := product + "/" + paths[0]
	poison := "cmd/readviews/removed_import.go"
	writeRemovalFile(t, filepath.Join(f.dir, poison), []byte("package main\nimport _ "+strconv.Quote(missing)+"\n"))
	negative := f.command("removed reader registration is unavailable", "go", []string{"list", "-mod=readonly", "-deps", "./cmd/readviews"}, 1)
	if !bytes.Contains(negative, []byte(missing)) {
		t.Fatalf("missing removed reader diagnostic for %s: %s", missing, negative)
	}
	f.remove(poison)
	f.startCold()
	deps := string(f.command("independent read views closure", "go", []string{"list", "-deps", "-test", "./cmd/readviews"}, 0))
	independent := build("independent-readviews")
	mods := string(f.command("linked view modules", "go", []string{"version", "-m", independent}, 0))
	for _, deleted := range append(slices.Clone(paths), "extensions/system/mongo", "go.mongodb.org/mongo-driver/") {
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
