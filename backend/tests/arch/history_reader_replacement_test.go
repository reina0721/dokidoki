package arch_test

import (
	"bytes"
	"encoding/json"
	"net/url"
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

func TestHistoryFilterReplacesBothJoinedOwners(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 4*time.Minute)
	f := platformCheckout(t, "history-reader")
	if err := testcheckout.Copy(f.dir, filepath.Join(f.root, "tests/arch/testdata/history-reader")); err != nil {
		t.Fatal(err)
	}
	const shape = "historyreader"
	raw, err := os.ReadFile(filepath.Join(f.root, "tests/arch/testdata/favoritesremoval/plan/main.go"))
	if err != nil {
		t.Fatal(err)
	}
	writeRemovalFile(t, filepath.Join(f.dir, "cmd", shape, "main.go"), bytes.ReplaceAll(raw, []byte("/catalog/testshape"), []byte("/catalog/"+shape)))
	build := func(name string, alt bool) string {
		chosen := []string{"system.config.source", "system.telemetry.logger", "system.http.accept", "platform.webpolicy.json", "platform.sessionguard.cookies", "domains.history.filter-http", "domains.historyfixture.subject"}
		if !alt {
			requireMissingStoreBeforeIO(t, f, shape, chosen, "domains.history.filter-http", "history.search")
		}
		if alt {
			chosen = append(chosen, "domains.historyfixture.search")
		} else {
			chosen = append(chosen, "system.storage.router", "system.storage.readiness", "system.datastore.coordinator", "integrations.datastore-sqlite.driver", "domains.history.filter")
		}
		writeRemovalProfile(f, shape, chosen)
		for _, mode := range []string{"generate", "check"} {
			f.command(mode+" "+shape, f.tool, []string{mode, "-root", f.dir, "-profile", shape}, 0)
		}
		if alt {
			poison := filepath.Join(f.dir, "extensions/domains/library/history/old_store.go")
			writeRemovalFile(t, poison, []byte("package history\nimport _ \""+product+"/extensions/domains/library/history/internal/store\"\n"))
			broken := string(f.command("removed native source", "go", []string{"list", "-deps", "./cmd/" + shape}, 1))
			if !strings.Contains(broken, "history/internal/store") {
				t.Fatal(broken)
			}
			if err := os.Remove(poison); err != nil {
				t.Fatal(err)
			}
			f.startCold()
		}
		exe := filepath.Join(f.binDir, exeName(name))
		args := []string{"build", "-mod=readonly", "-p=3", "-o", exe}
		f.command(name, "go", append(args, "./cmd/"+shape), 0)
		return exe
	}
	const source = `{"Events":[{"Owner":3,"Object":11,"Key":"007","Category":"video","Updated":18,"Anchor":null},{"Owner":3,"Object":12,"Key":"8","Category":"video","Updated":37},{"Owner":3,"Object":13,"Key":"9","Category":"video","Updated":52},{"Owner":3,"Object":14,"Key":"999","Category":"video","Updated":68},{"Owner":3,"Object":15,"Key":"bad","Category":"photo","Updated":91},{"Owner":4,"Object":16,"Key":"bad","Category":"video","Updated":99}],"Movies":[{"ID":7,"Author":20,"Title":"Early","Image":null},{"ID":8,"Author":21,"Title":"Late"},{"ID":9,"Author":22,"Title":"Missing"}],"People":[{"UID":20,"Name":"First"},{"UID":20,"Name":"First"},{"UID":21,"Name":"Last"}]}`
	var data struct {
		Events []struct {
			Owner, Object, Updated int64
			Key, Category          string
			Anchor                 json.RawMessage
		}
		Movies []struct {
			ID, Author int64
			Title      string
			Image      json.RawMessage
		}
		People []struct {
			UID  int64
			Name string
		}
	}
	if err := json.Unmarshal([]byte(source), &data); err != nil {
		t.Fatal(err)
	}
	insert := func(coll string, row bson.M) {
		if _, err := db.Collection(coll).InsertOne(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	for _, e := range data.Events {
		row := bson.M{"_id": e.Object, "uid": e.Owner, "category": e.Category, "id": e.Key, "lastUpdateDateTime": e.Updated}
		if e.Anchor != nil {
			row["anchor"] = nil
		}
		insert("browsing-histories", row)
	}
	for _, v := range data.Movies {
		row := bson.M{"videoId": v.ID, "uploaderId": v.Author, "title": v.Title}
		if v.Image != nil {
			row["image"] = nil
		}
		insert("videos", row)
	}
	for _, p := range data.People {
		insert("user-infos", bson.M{"uid": p.UID, "username": p.Name, "restricted": "unshared"})
	}
	const early = `{"_id":11,"anchor":null,"category":"video","id":7,"image":null,"lastUpdateDateTime":18,"title":"Early","uid":3,"uploader":"First","uploaderId":20,"videoId":7}`
	const late = `{"_id":12,"category":"video","id":8,"lastUpdateDateTime":37,"title":"Late","uid":3,"uploader":"Last","uploaderId":21,"videoId":8}`
	rows := func(entries ...string) string {
		return `{"success":true,"message":"获取用户浏览历史成功","result":[` + strings.Join(entries, ",") + `]}`
	}
	const readFailure = `{"success":false,"message":"获取用户浏览历史时出错，获取用户浏览历史数据失败"}`
	const badSession = `{"success":false,"message":"获取用户浏览历史时出错，用户校验失败"}`
	get := func(title, cookie, want string) readCase {
		return readCase{method: "GET", path: "/history/filter?videoTitle=" + url.QueryEscape(title), cookie: cookie, want: want}
	}
	const actor = "uid=3; token=ok"
	cases := []readCase{get("", actor, rows(late, early, early)), get("EARL", actor, rows(early, early)), get("missing", actor, `{"success":true,"message":"用户的浏览历史为空","result":[]}`), get("[", actor, readFailure), get("nomatch", "uid=4; token=ok", readFailure), get("", "uid=3; token=expired", badSession), get("", "token=ok", badSession), get(strings.Repeat("🌸", 101), "uid=3; token=expired", `{"success":false,"message":"获取用户浏览历史时出错，请求参数不合法"}`)}
	if err := db.RunCommand(ctx, bson.D{{Key: "profile", Value: 2}}).Err(); err != nil {
		t.Fatal(err)
	}
	native := build("native", false)
	env := []string{"MONGODB_URI=" + os.Getenv("DOKIDOKI_TEST_MONGODB_URI"), "MONGODB_NAME=" + db.Name()}
	original := serveReadRequests(t, native, env, cases)
	n, err := db.Collection("system.profile").CountDocuments(ctx, bson.M{"command.aggregate": "browsing-histories", "command.pipeline.2.$lookup.from": "videos", "command.pipeline.5.$lookup.from": "user-infos"})
	if err != nil || n != 5 {
		t.Fatalf("joined search count %d, want 5: %v", n, err)
	}
	for _, rel := range []string{"persistence.go", "setup.go", "index_maintenance.go", "internal/store"} {
		f.remove("extensions/domains/library/history/" + rel)
	}
	f.remove("extensions/system/datastore")
	alternate := build("file", true)
	deps := string(f.command("independent deps", "go", []string{"list", "-deps", "-test", "./cmd/" + shape}, 0))
	binary := string(f.command("independent modules", "go", []string{"version", "-m", alternate}, 0))
	for _, term := range []string{"history/internal/store", "go.mongodb.org/mongo-driver/", "extensions/system/datastore"} {
		if strings.Contains(deps, term) || strings.Contains(binary, term) {
			t.Fatal("retained native code", term)
		}
	}
	snapshot := filepath.Join(f.binDir, "facts.json")
	writeRemovalFile(t, snapshot, []byte(source))
	if !slices.Equal(original, serveReadRequests(t, alternate, []string{"HISTORY_SEARCH_FILE=" + snapshot}, cases)) || !slices.Equal(original, serveReadRequests(t, native, env, cases)) {
		t.Fatal("candidate or rollback drift")
	}
	t.Log("eight raw responses native/file/native, five admitted two-join operations; invalid historical integer fails even with a nonmatching title")
}
