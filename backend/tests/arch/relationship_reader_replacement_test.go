package arch_test

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestRelationshipPageReplacesJoinedProfiles(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 3*time.Minute)
	f := platformCheckout(t, "relationship-reader")
	if err := testcheckout.Copy(f.dir, filepath.Join(f.root, "tests/arch/testdata/relationship-reader")); err != nil {
		t.Fatal(err)
	}
	const shape = "relationreader"
	raw, err := os.ReadFile(filepath.Join(f.root, "tests/arch/testdata/favoritesremoval/plan/main.go"))
	if err != nil {
		t.Fatal(err)
	}
	writeRemovalFile(t, filepath.Join(f.dir, "cmd", shape, "main.go"), bytes.ReplaceAll(raw, []byte("/catalog/testshape"), []byte("/catalog/"+shape)))
	profile := func(alt bool) {
		chosen := []string{"system.config.source", "system.telemetry.logger", "system.http.accept", "domains.relationships.list-http", "platform.webpolicy.json", "platform.sessionguard.cookies"}
		if !alt {
			requireMissingStoreBeforeIO(t, f, shape, chosen, "domains.relationships.list-http", "relationships.pages")
		}
		if alt {
			chosen = append(chosen, "domains.relationshipfixture.pages")
		} else {
			chosen = append(chosen, "domains.relationshipfixture.subjects", "system.storage.router", "system.storage.readiness", "system.datastore.coordinator", "integrations.datastore-sqlite.driver", "domains.relationships.pages")
		}
		writeRemovalProfile(f, shape, chosen)
		for _, mode := range []string{"generate", "check"} {
			f.command(mode+" "+shape, f.tool, []string{mode, "-root", f.dir, "-profile", shape}, 0)
		}
	}
	build := func(name string) string {
		exe := filepath.Join(f.binDir, exeName(name))
		args := []string{"build", "-mod=readonly", "-p=3", "-o", exe}
		f.command(name, "go", append(args, "./cmd/"+shape), 0)
		return exe
	}
	for _, entry := range []bson.M{
		{"_id": 9, "followerUuid": "public", "followingUuid": "visible", "followingCreateTime": 30},
		{"_id": 8, "followerUuid": "public", "followingUuid": "orphan", "followingCreateTime": 20},
		{"_id": 7, "followerUuid": "public", "followingUuid": "duplicates", "followingCreateTime": 10},
		{"_id": 6, "followerUuid": "visible", "followingUuid": "public", "followingCreateTime": 12},
	} {
		if _, err := db.Collection("followings").InsertOne(ctx, entry); err != nil {
			t.Fatal(err)
		}
	}
	for _, row := range []bson.M{
		{"UUID": "visible", "avatar": nil, "uid": 21, "username": "Shown", "signature": "private"},
		{"UUID": "duplicates", "userNickname": "Twice"}, {"UUID": "duplicates", "userNickname": "Twice"},
	} {
		if _, err := db.Collection("user-infos").InsertOne(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.RunCommand(ctx, bson.D{{Key: "profile", Value: 2}}).Err(); err != nil {
		t.Fatal(err)
	}
	const visible = `{"_id":9,"avatar":null,"followingCreateTime":30,"uid":21,"username":"Shown"}`
	const orphan = `{"_id":8,"followingCreateTime":20}`
	const duplicate = `{"_id":7,"followingCreateTime":10,"userNickname":"Twice"}`
	page := func(rows ...string) string {
		return `{"success":true,"message":"获取关注列表成功","totalCount":3,"result":[` + strings.Join(rows, ",") + `]}`
	}
	cases := []feedScenario{
		{"targetUid=1&page=1&pageSize=2", "ok", page(visible, orphan)},
		{"targetUid=1&page=2&pageSize=2", "ok", page(duplicate, duplicate)},
		{"targetUid=1&page=3&pageSize=2", "ok", page()},
		{"targetUid=2&page=1", "expired", `{"success":false,"message":"获取关注列表失败：没有权限查看该用户的关注列表"}`},
		{"targetUid=3&page=1", "ok", `{"success":false,"message":"获取关注列表失败：目标用户不存在"}`},
		{"targetUid=1&page=0", "ok", `{"success":false,"message":"获取关注列表失败：参数不合法"}`},
	}
	snapshot := filepath.Join(f.binDir, "relationships.json")
	const facts = `{
		"Accounts":[{"UID":1,"UUID":"public"},{"UID":2,"UUID":"private","HideFollowing":true}],
		"Edges":[
			{"ID":7,"Follower":"public","Following":"duplicates","Created":10},
			{"ID":6,"Follower":"visible","Following":"public","Created":12},
			{"ID":9,"Follower":"public","Following":"visible","Created":30},
			{"ID":8,"Follower":"public","Following":"orphan","Created":20}
		],
		"Profiles":[
			{"UUID":"visible","UID":21,"Username":"Shown","Avatar":null,"Signature":"private"},
			{"UUID":"duplicates","Nickname":"Twice"},{"UUID":"duplicates","Nickname":"Twice"}
		]
	}`
	writeRemovalFile(t, snapshot, []byte(facts))
	profile(false)
	native := build("native")
	env := []string{"MONGODB_URI=" + os.Getenv("DOKIDOKI_TEST_MONGODB_URI"), "MONGODB_NAME=" + db.Name()}
	read := func(exe string, environ []string) []string {
		var requests []readCase
		for _, scenario := range cases {
			requests = append(requests, readCase{method: "GET", path: "/feed/following/list?" + scenario.query, cookie: "uuid=reader; token=" + scenario.token, want: scenario.want})
		}
		requests = append(requests,
			readCase{method: "GET", path: "/feed/follower/list?targetUid=1&page=1", want: `{"success":true,"message":"获取粉丝列表成功","totalCount":1,"result":[{"_id":6,"avatar":null,"followingCreateTime":12,"uid":21,"username":"Shown"}]}`},
			readCase{method: "GET", path: "/feed/stats?targetUid=1", want: `{"success":true,"message":"获取关注统计成功","followingCount":3,"followerCount":1}`},
		)
		return serveReadRequests(t, exe, environ, requests)
	}
	original := read(native, env)
	filter := bson.M{"command.aggregate": "followings", "command.pipeline.1.$facet.rows.0.$lookup.from": "user-infos"}
	if n, err := db.Collection("system.profile").CountDocuments(ctx, filter); err != nil || n != 4 {
		t.Fatalf("expected one joined query per admitted page, got %d: %v", n, err)
	}
	f.remove("extensions/domains/community/relationships/persistence.go")
	f.remove("extensions/domains/community/relationships/internal/store")
	f.remove("extensions/system/datastore")
	profile(true)
	poison := filepath.Join(f.dir, "extensions/domains/community/relationships/old_store.go")
	writeRemovalFile(t, poison, []byte("package relationships\nimport _ \""+product+"/extensions/domains/community/relationships/internal/store\"\n"))
	broken := string(f.command("default still needs its native source", "go", []string{"list", "-deps", "./cmd/" + shape}, 1))
	if !strings.Contains(broken, "relationships/internal/store") {
		t.Fatal(broken)
	}
	if err := os.Remove(poison); err != nil {
		t.Fatal(err)
	}
	f.startCold()
	alternate := build("file")
	deps := string(f.command("alternate deps", "go", []string{"list", "-deps", "-test", "./cmd/" + shape}, 0))
	info := string(f.command("alternate modules", "go", []string{"version", "-m", alternate}, 0))
	for _, term := range []string{"relationships/internal/store", "go.mongodb.org/mongo-driver/", "extensions/system/datastore"} {
		if strings.Contains(deps, term) || strings.Contains(info, term) {
			t.Fatal("deleted dependency retained", term)
		}
	}
	if !slices.Equal(original, read(alternate, []string{"RELATIONSHIP_PAGES_FILE=" + snapshot})) || !slices.Equal(original, read(native, env)) {
		t.Fatal("release outputs diverged")
	}
	t.Log("native/file/native: eight exact responses; four joined pages, both directions and totals; 3 following edges expand to four rows including orphan, duplicate and explicit null")
}
