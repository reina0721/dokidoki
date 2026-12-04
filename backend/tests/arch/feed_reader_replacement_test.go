package arch_test

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
	"go.mongodb.org/mongo-driver/v2/bson"
	_ "modernc.org/sqlite"
)

type feedScenario struct{ query, token, want string }

func feedExamples() []feedScenario {
	card := func(v, date int) string {
		return fmt.Sprintf(`{"_id":%[1]d,"title":"v%[1]d","uploadDate":%[2]d,"uploader":"Shown","videoId":%[1]d}`, v, date)
	}
	page := func(total int, cards ...string) string {
		return fmt.Sprintf(`{"success":true,"message":"获取动态内容成功","isLonely":false,"result":{"count":%d,"content":[%s]}}`, total, strings.Join(cards, ","))
	}
	return []feedScenario{
		{"page=1&pageSize=2", "expired", `{"success":false,"message":"获取动态内容失败，非法用户","isLonely":false}`},
		{"page=-3&pageSize=2", "ok", `{"success":false,"message":"获取动态内容失败，参数不合法","isLonely":false}`},
		{"page=1&pageSize=2&feedGroupUuid=absent", "ok", `{"success":true,"message":"你选择动态分组中没有用户","isLonely":{"noUserInFeedGroup":true},"result":{"count":0,"content":[]}}`},
		{"page=1&pageSize=2", "ok", page(3, card(11, 10))},
		{"page=1&pageSize=3", "ok", page(3, card(12, 40), card(11, 10))},
		{"page=2&pageSize=2", "ok", page(3, card(12, 40))},
		{"page=4&pageSize=2", "ok", page(3)},
		{"page=1&pageSize=4&feedGroupUuid=visible", "ok", page(2, card(12, 40), card(11, 10))},
	}
}
func serveFeedShape(t *testing.T, exe string, env []string) []string {
	return serveReadShape(t, exe, env, "/feed/getFeedContent", feedExamples())
}

func serveReadShape(t *testing.T, exe string, env []string, path string, scenarios []feedScenario) []string {
	return serveReadShapeCookies(t, exe, env, path, scenarios, func(s feedScenario) string { return "uuid=reader; token=" + s.token })
}

func serveReadShapeCookies(t *testing.T, exe string, env []string, path string, scenarios []feedScenario, cookie func(feedScenario) string) []string {
	t.Helper()
	cases := make([]readCase, len(scenarios))
	for i, s := range scenarios {
		cases[i] = readCase{method: "GET", path: path + "?" + s.query, cookie: cookie(s), want: s.want}
	}
	return serveReadRequests(t, exe, env, cases)
}

type readCase struct {
	method, path, body, cookie, want, fragment string
	cookieCount, status                        int
	before                                     func()
}

func serveReadRequests(t *testing.T, exe string, env []string, scenarios []readCase) []string {
	t.Helper()
	socket, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := socket.Addr().String()
	_, port, err := net.SplitHostPort(address)
	if err != nil {
		t.Fatal(err)
	}
	if err := socket.Close(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "serve")
	cmd.Env = append(env, "SystemRoot="+os.Getenv("SystemRoot"), "SERVER_ENV=dev", "SERVER_HOST=127.0.0.1", "SERVER_PORT="+port, "SERVER_TLS_MODE=proxy", "LOG_LEVEL=error")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = io.WriteString(stdin, "stop\n")
		_ = stdin.Close()
		if err := cmd.Wait(); err != nil {
			t.Error(err, stderr.String())
		}
	}()
	scan := bufio.NewScanner(stdout)
	ready := false
	for scan.Scan() {
		if scan.Text() == "matrix site ready" {
			ready = true
			break
		}
	}
	if !ready {
		t.Fatal("feed server did not become ready", scan.Err(), stderr.String())
	}
	client := http.Client{Timeout: 3 * time.Second}
	defer client.CloseIdleConnections()
	var observed []string
	for _, scenario := range scenarios {
		if scenario.before != nil {
			scenario.before()
		}
		req, err := http.NewRequestWithContext(ctx, scenario.method, "http://"+address+scenario.path, strings.NewReader(scenario.body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Cookie", scenario.cookie)
		if scenario.body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		expected, status := scenario.want, scenario.status
		if status == 0 {
			status = 200
			expected += "\n"
		}
		if err != nil || resp.StatusCode != status || (scenario.want != "" && string(data) != expected) || (scenario.fragment != "" && !strings.Contains(string(data), scenario.fragment)) || len(resp.Cookies()) != scenario.cookieCount {
			t.Fatalf("%s status=%d bytes=%q want=%q err=%v", scenario.path, resp.StatusCode, data, scenario.want, err)
		}
		observed = append(observed, fmt.Sprintf("%d|%s|%q|%s", resp.StatusCode, resp.Header.Get("Content-Type"), resp.Header.Values("Set-Cookie"), data))
	}
	return observed
}
func TestFeedReplacesMongoReadModelAndDropsDriver(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 4*time.Minute)
	f := platformCheckout(t, "feed-read-model")
	if err := testcheckout.Copy(f.dir, filepath.Join(f.root, "tests/arch/testdata/feed-reader")); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(f.root, "tests/arch/testdata/favoritesremoval/plan/main.go"))
	if err != nil {
		t.Fatal(err)
	}
	writeRemovalFile(t, filepath.Join(f.dir, "cmd/feedreader/main.go"), bytes.ReplaceAll(raw, []byte("catalog/testshape"), []byte("catalog/feedreader")))
	profile := filepath.Join(f.dir, "extensions/catalog/feedreader/profile.json")
	selectReader := func(units ...string) {
		selected := append([]string{"system.config.source", "system.http.accept", "system.telemetry.logger", "platform.webpolicy.json", "platform.sessionguard.cookies", "domains.feed.http", "domains.feedfixture.sessions"}, units...)
		slices.Sort(selected)
		raw, err := json.Marshal(spi.Profile{Format: 1, ID: "feedreader", Selected: selected})
		if err != nil {
			t.Fatal(err)
		}
		writeRemovalFile(t, profile, raw)
		f.catalog("generate", "feedreader", 0)
		f.catalog("check", "feedreader", 0)
	}
	type video struct {
		ID, VideoID, Date int64
		Owner, Title      string
		Pending           bool
	}
	rows := []video{{10, 10, 100, "orphan", "missing", false}, {11, 11, 10, "visible", "v11", false}, {12, 12, 40, "visible", "v12", false}, {13, 13, 70, "visible", "pending", true}}
	for _, v := range rows {
		if _, err := db.Collection("videos").InsertOne(ctx, bson.M{"_id": v.ID, "videoId": v.VideoID, "uploadDate": v.Date, "uploaderUUID": v.Owner, "title": v.Title, "pendingReview": v.Pending}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Collection("user-infos").InsertOne(ctx, bson.M{"UUID": "visible", "username": "Shown", "signature": "private"}); err != nil {
		t.Fatal(err)
	}
	if err := db.RunCommand(ctx, bson.D{{Key: "profile", Value: 2}}).Err(); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(f.binDir, "feed-snapshot.json")
	source, err := json.Marshal(struct {
		Videos  []video
		Authors []map[string]string
	}{rows, []map[string]string{{"Owner": "visible", "Name": "Shown"}}})
	if err != nil {
		t.Fatal(err)
	}
	writeRemovalFile(t, file, source)
	consumers := filepath.Join(f.dir, "extensions/domains/community/feed")
	hash := func() map[string]string {
		return archiveHashes(t, consumers, func(path string) bool {
			return !strings.HasPrefix(path, "adapters/") && !strings.HasPrefix(path, "internal/store/")
		})
	}
	before := hash()
	build := func(name string) string {
		path := filepath.Join(f.binDir, exeName(name))
		f.command("build "+name, "go", []string{"build", "-mod=readonly", "-p=3", "-o", path, "./cmd/feedreader"}, 0)
		return path
	}
	selectReader("domains.feed.adapter.mongo.read", "domains.videos.adapter.mongo.feed-source", "domains.videos.adapter.mongo.feed-setup", "domains.profiles.adapter.mongo.community-source", "domains.profiles.adapter.mongo.community-setup", "system.mongo.adapters", "system.mongo.pool")
	nativeDeps := string(f.command("native Go closure", "go", []string{"list", "-mod=readonly", "-deps", "./cmd/feedreader"}, 0))
	if !strings.Contains(nativeDeps, "domains/community/feed/adapters/mongo") || !strings.Contains(nativeDeps, "go.mongodb.org/mongo-driver/") {
		t.Fatal("baseline has no native store")
	}
	native := build("native")
	nativeEnv := []string{"MONGODB_URI=" + os.Getenv("DOKIDOKI_TEST_MONGODB_URI"), "MONGODB_NAME=" + db.Name()}
	want := serveFeedShape(t, native, nativeEnv)
	n, err := db.Collection("system.profile").CountDocuments(ctx, bson.M{"command.aggregate": "video_feed_public_v1", "command.pipeline.1.$facet.rows.0.$lookup.from": "profile_community_v1"})
	if err != nil || n != 5 {
		t.Fatal("one joined page aggregation per admitted data lookup", n, err)
	}
	for _, p := range []string{
		"extensions/domains/community/feed/adapters/mongo", "extensions/domains/community/feed/internal/store/mongo",
		"extensions/domains/video/videos/adapters/mongo", "extensions/domains/video/videos/internal/store/mongo/feed",
		"extensions/domains/identity/profiles/adapters/mongo", "extensions/domains/identity/profiles/internal/store/mongo",
	} {
		f.remove(p)
	}
	f.remove("extensions/system/mongo")
	selectReader("domains.feedfixture.pages")
	poison := filepath.Join(f.dir, "cmd/feedreader/old_reader.go")
	writeRemovalFile(t, poison, []byte("package main\nimport _ \""+product+"/extensions/domains/community/feedmongo\"\n"))
	bad := f.command("intentional legacy import after removal", "go", []string{"list", "-mod=readonly", "-deps", "./cmd/feedreader"}, 1)
	if !bytes.Contains(bad, []byte("community/feedmongo")) {
		t.Fatal("failure did not identify deleted reader")
	}
	if err := os.Remove(poison); err != nil {
		t.Fatal(err)
	}
	f.startCold()
	selectReader("system.sqlite.pool", "domains.feed.adapter.sqlite.read", "domains.videos.adapter.sqlite.feed-source", "domains.videos.adapter.sqlite.feed-setup", "domains.profiles.adapter.sqlite.setup", "domains.profiles.adapter.sqlite.community-source", "domains.profiles.adapter.sqlite.community-setup")
	relational := build("sqlite")
	sqlPath := filepath.Join(f.binDir, "feed.sqlite")
	sqlEnv := []string{"SQLITE_PATH=" + sqlPath}
	// The selected writer installs its own schemas before independent seeding.
	serveReadRequests(t, relational, sqlEnv, nil)
	conn, err := sql.Open("sqlite", sqlPath)
	if err != nil {
		t.Fatal(err)
	}
	for i, v := range rows {
		data, err := json.Marshal(map[string]any{"_id": v.ID, "videoId": v.VideoID, "uploadDate": v.Date, "title": v.Title})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := conn.ExecContext(ctx, "INSERT INTO videos(kvid,uploader_uuid,pending_review,compat_ordinal,doc_json) VALUES(?,?,?,?,?)", v.VideoID, v.Owner, v.Pending, i+1, string(data)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := conn.ExecContext(ctx, `INSERT INTO profiles(uuid,uid,username,doc_json) VALUES('visible',1,'Shown','{"UUID":"visible","uid":1,"username":"Shown","signature":"private"}')`); err != nil {
		t.Fatal(err)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	if got := serveFeedShape(t, relational, append(sqlEnv, "SQLITE_MODE=reader")); !slices.Equal(got, want) || !maps.Equal(before, hash()) {
		t.Fatal("relational reader changed the admitted feed response")
	}
	sqlDeps := string(f.command("relational test closure", "go", []string{"list", "-mod=readonly", "-deps", "-test", "./cmd/feedreader"}, 0))
	if !strings.Contains(sqlDeps, "domains/community/feed/adapters/sqlite") || !strings.Contains(sqlDeps, "modernc.org/sqlite") || strings.Contains(sqlDeps, "go.mongodb.org/mongo-driver/") {
		t.Fatal("unexpected relational dependency closure")
	}
	selectReader("domains.feedfixture.pages")
	deps := string(f.command("file reader test closure", "go", []string{"list", "-mod=readonly", "-deps", "-test", "./cmd/feedreader"}, 0))
	if !strings.Contains(deps, "community/feedfixture") {
		t.Fatal("missing selected file reader")
	}
	alternate := build("file")
	info := string(f.command("read linked modules", "go", []string{"version", "-m", alternate}, 0))
	for _, removed := range []string{"community/feed/adapters/mongo", "community/feed/internal/store/mongo", "community/feedmongo", "extensions/system/mongo", "go.mongodb.org/mongo-driver/"} {
		if strings.Contains(deps, removed) || strings.Contains(info, removed) {
			t.Fatal("alternate retains", removed)
		}
	}
	got := serveFeedShape(t, alternate, []string{"FEED_SNAPSHOT_FILE=" + file})
	if !slices.Equal(got, want) || !maps.Equal(before, hash()) {
		t.Fatal("changing stores altered the route or the consumer")
	}
	if restored := serveFeedShape(t, native, nativeEnv); !slices.Equal(restored, want) {
		t.Fatal("native rollback returned different records")
	}
}
