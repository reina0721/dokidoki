package arch_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type readerShape struct {
	afterNative                                     func()
	external                                        bool
	missing                                         string
	leaf, unit                                      string
	common, native, removed, extraRemovals, imports []string
	cases                                           []readCase
}

func (s readerShape) httpSources(t *testing.T, f *archiveFixture) map[string]string {
	t.Helper()
	dirs, err := filepath.Glob(filepath.Join(f.dir, "extensions/domains/*", s.unit, "internal/http"))
	if err != nil || len(dirs) != 1 {
		t.Fatalf("expected one HTTP consumer for %s: %v (%v)", s.unit, dirs, err)
	}
	hashes := archiveHashes(t, dirs[0], func(path string) bool { return strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") })
	if len(hashes) == 0 {
		t.Fatalf("no HTTP consumer sources for %s", s.unit)
	}
	return hashes
}

func (s readerShape) run(t *testing.T, dbName string, snapshot any) {
	t.Helper()
	const shape = "readshape"
	f := platformCheckout(t, s.unit+"-independent")
	sources := s.httpSources(t, f)
	data := filepath.Join(f.root, "tests/arch/testdata/independent-reader")
	if err := testcheckout.Copy(filepath.Join(f.dir, "extensions/platform/readproof"), filepath.Join(data, "readproof")); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(f.root, "tests/arch/testdata/favoritesremoval/plan/main.go"))
	if err != nil {
		t.Fatal(err)
	}
	writeRemovalFile(t, filepath.Join(f.dir, "cmd", shape, "main.go"), bytes.ReplaceAll(raw, []byte("catalog/testshape"), []byte("catalog/"+shape)))
	base := []string{"system.config.source", "system.http.accept", "system.telemetry.logger", "platform.sessionguard", "platform.webpolicy.json", "platform.readproof", "domains." + s.unit + ".http"}
	base = append(base, s.common...)
	catalog := func(extra ...string) {
		t.Helper()
		writeRemovalProfile(f, shape, append(slices.Clone(base), extra...))
		for _, mode := range []string{"generate", "check"} {
			f.catalog(mode, shape, 0)
		}
	}
	build := func(name string) string {
		t.Helper()
		path := filepath.Join(f.binDir, exeName(name))
		f.command("compile "+name, "go", []string{"build", "-mod=readonly", "-p=3", "-o", path, "./cmd/" + shape}, 0)
		return path
	}
	deps := func() string {
		return string(f.command("reader dependency closure", "go", []string{"list", "-mod=readonly", "-deps", "-test", "./cmd/" + shape}, 0))
	}
	if s.missing != "" {
		requireMissingStoreBeforeIO(t, f, shape, base, "domains."+s.unit+".http", s.missing)
	}
	nativeUnits := []string{"system.storage.router", "system.storage.readiness", "system.datastore.coordinator", "integrations.datastore-mongo.driver"}
	catalog(append(nativeUnits, s.native...)...)
	nativeDeps := deps()
	watched := append(slices.Clone(s.imports), "extensions/system/datastore", "go.mongodb.org/mongo-driver/")
	for _, name := range watched {
		if !strings.Contains(nativeDeps, name) {
			t.Fatalf("native reader lacks %s", name)
		}
	}
	native := build("native")
	env := []string{"DATABASE_URI=" + os.Getenv("DOKIDOKI_TEST_MONGODB_URI"), "DATABASE_NAME=" + dbName, "DATA_DIR=" + t.TempDir()}
	requestID := regexp.MustCompile(`"requestId":"[a-f0-9]{32}"`)
	serve := func(exe string, env []string) []string {
		t.Helper()
		results := serveReadRequests(t, exe, env, s.cases)
		for i, c := range s.cases {
			if c.status >= 400 {
				if !requestID.MatchString(results[i]) {
					t.Fatalf("missing request ID for %s", c.path)
				}
				results[i] = requestID.ReplaceAllString(results[i], `"requestId":"<request>"`)
			}
		}
		return results
	}
	before := serve(native, env)
	if s.afterNative != nil {
		s.afterNative()
	}

	f.remove("extensions/domains/" + s.leaf + "/internal/store")
	broken := f.command("deleted native owner", "go", []string{"list", "-deps", "./cmd/" + shape}, 1)
	if !bytes.Contains(broken, []byte(s.leaf+"/internal/store")) {
		t.Fatalf("unexpected deleted owner diagnostic: %s", broken)
	}
	if s.external {
		f.remove("extensions/domains/" + s.leaf)
	} else {
		for _, rel := range s.removed {
			f.remove("extensions/domains/" + s.leaf + "/" + rel)
		}
	}
	for _, rel := range s.extraRemovals {
		f.remove("extensions/domains/" + rel)
	}
	f.remove("extensions/system/datastore")

	file := filepath.Join(f.binDir, "snapshot.json")
	contents, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	writeRemovalFile(t, file, contents)
	catalog(s.installSnapshot(t, f, data))
	if !maps.Equal(sources, s.httpSources(t, f)) {
		t.Fatalf("%s HTTP consumer changed during provider replacement", s.unit)
	}
	f.startCold()
	afterDeps := deps()
	fresh := build("independent")
	mods := string(f.command("independent linked modules", "go", []string{"version", "-m", fresh}, 0))
	for _, name := range watched {
		if strings.Contains(afterDeps, name) || strings.Contains(mods, name) {
			t.Fatal("deleted dependency survived", name)
		}
	}
	for _, run := range []struct {
		name, path string
		env        []string
	}{{"independent", fresh, []string{"READER_SNAPSHOT_FILE=" + file}}, {"rollback", native, env}} {
		after := serve(run.path, run.env)
		for i, body := range before {
			if body != after[i] {
				t.Fatalf("%s changed %s:\n%s\n%s", run.name, s.cases[i].path, body, after[i])
			}
		}
	}
}

func (s readerShape) installSnapshot(t *testing.T, f *archiveFixture, data string) string {
	t.Helper()
	if s.external {
		if err := testcheckout.Copy(filepath.Join(f.dir, "extensions/domains/community/readmodel"), filepath.Join(data, s.unit)); err != nil {
			t.Fatal(err)
		}
		return "domains.readmodel"
	}
	// The concrete Store methods use leaf-owned DTOs. Install the file adapter
	// beside the unchanged HTTP registration in this private checkout only.
	leaf := filepath.Join(f.dir, "extensions/domains", s.leaf)
	src, err := os.ReadFile(filepath.Join(data, s.unit, "snapshot.go"))
	if err != nil {
		t.Fatal(err)
	}
	writeRemovalFile(t, filepath.Join(leaf, "snapshot.go"), src)
	manifest := filepath.Join(leaf, "extension.json")
	var m struct {
		Format  int               `json:"format"`
		ID      string            `json:"id"`
		Version string            `json:"version"`
		SPI     json.RawMessage   `json:"spi"`
		Units   []json.RawMessage `json:"units"`
	}
	raw, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	decl, err := os.ReadFile(filepath.Join(data, s.unit, "unit.json"))
	if err != nil {
		t.Fatal(err)
	}
	m.Units = append(m.Units, decl)
	raw, err = json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	writeRemovalFile(t, manifest, raw)
	return "domains." + s.unit + ".snapshot"
}

func readerCase(path, token string, status int, fragment string) readCase {
	c := readCase{method: "GET", path: "/api/v1/" + path, status: status, fragment: fragment}
	if token != "" {
		c.cookie = "dokidoki_session=" + token
	}
	return c
}

func TestBlockPageSharesNativeEmbeddingAndBuildsIndependent(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 8*time.Minute)
	type row struct {
		ID, Owner, Kind, Value string
		Created                int64
	}
	rows := []row{{"7", "reader", "block", "missing", 20000}, {"8", "reader", "block", "present", 50000}, {"9", "reader", "tag", "71", 10000}, {"10", "other", "block", "present", 11000}}
	for _, item := range rows {
		if _, err := db.Collection("blocklists").InsertOne(ctx, bson.M{"ruleId": item.ID, "operatorUUID": item.Owner, "type": item.Kind, "value": item.Value, "createDateTime": item.Created}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Collection("user-infos").InsertOne(ctx, bson.M{"UUID": "present", "username": "Shown", "signature": "private"}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("video-tags").InsertOne(ctx, bson.M{"tagId": 71, "defaultLocale": "en", "names": bson.A{bson.M{"locale": "en", "primaryName": "Travel"}}}); err != nil {
		t.Fatal(err)
	}
	visible := `{"ruleId":"8","kind":"user","targetUsername":"Shown","createdAt":"1970-01-01T00:00:50Z"}`
	missing := `{"ruleId":"7","kind":"user","createdAt":"1970-01-01T00:00:20Z"}`
	tag := `{"ruleId":"9","kind":"tag","tagId":71,"tagName":"Travel","createdAt":"1970-01-01T00:00:10Z"}`
	page := func(query string, p, size, total int, items ...string) readCase {
		c := readerCase("me/blocks?"+query, "ok", 0, "")
		count := ""
		if total > 0 {
			count = fmt.Sprintf(`,"total":%d`, total)
		}
		c.want = fmt.Sprintf(`{"data":[%s],"meta":{"page":{"page":%d,"pageSize":%d%s,"hasMore":%t}}}`, strings.Join(items, ","), p, size, count, p*size < total)
		return c
	}
	s := readerShape{leaf: "community/blocking", unit: "blocking",
		common:  []string{"platform.patterncheck.classify"},
		native:  []string{"domains.blocking.store", "domains.accounts.store", "domains.profiles.public", "domains.tags.repository"},
		removed: []string{"persistence.go", "setup.go", "index_maintenance.go", "internal/maintenance"},
		imports: []string{"community/blocking/internal/store", "identity/profiles/internal/store", "video/tags/internal/store"},
		cases: []readCase{
			readerCase("me/blocks?kind=user", "expired", 401, "auth.unauthenticated"),
			readerCase("me/blocks?kind=unknown", "ok", 422, "blocking.invalid_kind"),
			page("kind=user&page=1&pageSize=2", 1, 2, 2, visible, missing),
			page("kind=user&page=1&pageSize=1", 1, 1, 2, visible),
			page("kind=user&page=2&pageSize=1", 2, 1, 2, missing),
			page("kind=user&page=7&pageSize=1", 7, 1, 2),
			page("kind=tag", 1, 20, 1, tag),
			page("kind=regex", 1, 20, 0),
		},
	}
	s.run(t, db.Name(), map[string]any{"Blocks": rows, "Users": map[string]string{"present": "Shown"}, "Tags": map[string]string{"71": "Travel"}})
}
