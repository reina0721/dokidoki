package arch_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestBlockPageSharesNativeEmbeddingAndBuildsIndependent(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 4*time.Minute)
	f := platformCheckout(t, "blocking-independent")
	if err := testcheckout.Copy(f.dir, filepath.Join(f.root, "tests/arch/testdata/feed-reader")); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(f.root, "tests/arch/testdata/favoritesremoval/plan/main.go"))
	if err != nil {
		t.Fatal(err)
	}
	writeRemovalFile(t, filepath.Join(f.dir, "cmd/blockreader/main.go"), bytes.ReplaceAll(raw, []byte("catalog/testshape"), []byte("catalog/blockreader")))
	catalog := func(alt bool) {
		selected := []string{"system.config.source", "system.http.accept", "system.telemetry.logger", "platform.sessionguard.cookies", "platform.webpolicy.json", "domains.feedfixture.sessions", "domains.blocking.list-http"}
		if alt {
			selected = append(selected, "domains.feedfixture.block-pages")
		} else {
			selected = append(selected, "domains.blocking.list", "system.storage.router", "system.storage.readiness", "system.datastore.coordinator", "integrations.datastore-sqlite.driver")
		}
		slices.Sort(selected)
		b, err := json.Marshal(spi.Profile{Format: 1, ID: "blockreader", Selected: selected})
		if err != nil {
			t.Fatal(err)
		}
		writeRemovalFile(t, filepath.Join(f.dir, "extensions/catalog/blockreader/profile.json"), b)
		for _, mode := range []string{"generate", "check"} {
			args := []string{mode, "-root", f.dir, "-profile", "blockreader"}
			f.command(mode+" blockreader", f.tool, args, 0)
		}
	}
	type row struct {
		ID                 int64
		Owner, Kind, Value string
		Created            int64
	}
	records := []row{{7, "reader", "block", "missing", 20}, {8, "reader", "block", "present", 50}, {9, "reader", "tag", "71", 10}, {10, "other", "block", "present", 11}}
	for _, item := range records {
		_, err := db.Collection("blocklists").InsertOne(ctx, bson.M{"_id": item.ID, "type": item.Kind, "value": item.Value, "operatorUUID": item.Owner, "createDateTime": item.Created})
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Collection("user-infos").InsertOne(ctx, bson.M{"UUID": "present", "username": "Shown", "signature": "private"}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("video-tags").InsertOne(ctx, bson.M{"_id": int64(71), "tagId": int64(71), "tagNameList": bson.A{}}); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(f.binDir, "blocks.json")
	contents, err := json.Marshal(struct {
		Blocks []row
		Users  map[string]string
		Tags   map[string]any
	}{records, map[string]string{"present": "Shown"}, map[string]any{"71": map[string]any{"_id": 71, "tagId": 71, "tagNameList": []string{}}}})
	if err != nil {
		t.Fatal(err)
	}
	writeRemovalFile(t, file, contents)
	visible := `{"_id":8,"createDateTime":50,"type":"block","username":"Shown","value":"present"}`
	absent := `{"_id":7,"createDateTime":20,"type":"block","value":"missing"}`
	ok := func(count string, items ...string) string {
		return `{"success":true,"message":"获取黑名单成功","blocklistCount":` + count + `,"result":[` + strings.Join(items, ",") + `]}`
	}
	cases := []feedScenario{
		{"type=block", "expired", `{"success":false,"message":"获取黑名单失败，用户 Token 不合法","blocklistCount":-1}`},
		{"type=unknown", "ok", `{"success":false,"message":"获取黑名单失败，黑名单类型不合法"}`},
		{"type=block&page=1&pageSize=2", "ok", ok("2", visible, absent)},
		{"type=block&page=2&pageSize=1", "ok", ok("2", absent)},
		{"type=block&page=7&pageSize=1", "ok", ok("2")},
		{"type=tag", "ok", ok("1", `{"_id":9,"createDateTime":10,"tag":{"_id":71,"tagId":71,"tagNameList":[]},"type":"tag","value":"71"}`)},
		{"type=regex", "ok", `{"success":true,"message":"获取黑名单成功，长度为零","result":[]}`},
	}
	build := func(name string) string {
		path := filepath.Join(f.binDir, exeName(name))
		args := []string{"build", "-mod=readonly", "-p=3", "-o", path}
		f.command("compile "+name, "go", append(args, "./cmd/blockreader"), 0)
		return path
	}
	catalog(false)
	native := build("block-native")
	env := []string{"MONGODB_URI=" + os.Getenv("DOKIDOKI_TEST_MONGODB_URI"), "MONGODB_NAME=" + db.Name()}
	baseline := serveReadShape(t, native, env, "/block/list", cases)
	for _, rel := range []string{"persistence.go", "index_maintenance.go", "setup.go", "internal/store", "internal/maintenance"} {
		f.remove("extensions/domains/community/blocking/" + rel)
	}
	f.remove("extensions/system/datastore")
	catalog(true)
	poison := filepath.Join(f.dir, "extensions/domains/community/blocking/old_store.go")
	writeRemovalFile(t, poison, []byte("package blocking\nimport _ \""+product+"/extensions/domains/community/blocking/internal/store\"\n"))
	invalid := f.command("unqualified native embedding still needs its removed source", "go", []string{"list", "-mod=readonly", "-deps", "./cmd/blockreader"}, 1)
	if !bytes.Contains(invalid, []byte("blocking/internal/store")) {
		t.Fatal("missing diagnosed native registration", string(invalid))
	}
	if err := os.Remove(poison); err != nil {
		t.Fatal(err)
	}
	f.startCold()
	deps := string(f.command("independent block closure", "go", []string{"list", "-mod=readonly", "-deps", "-test", "./cmd/blockreader"}, 0))
	fresh := build("block-neutral")
	mods := string(f.command("block linked modules", "go", []string{"version", "-m", fresh}, 0))
	for _, removed := range []string{"blocking/internal/store", "blocking/internal/store/visibility", "go.mongodb.org/mongo-driver/"} {
		if strings.Contains(deps, removed) || strings.Contains(mods, removed) {
			t.Fatal("deleted dependency survived", removed)
		}
	}
	if got := serveReadShape(t, fresh, []string{"FEED_SNAPSHOT_FILE=" + file}, "/block/list", cases); !slices.Equal(got, baseline) {
		t.Fatal("independent block page changed")
	}
	if got := serveReadShape(t, native, env, "/block/list", cases); !slices.Equal(got, baseline) {
		t.Fatal("native rollback changed")
	}
}
