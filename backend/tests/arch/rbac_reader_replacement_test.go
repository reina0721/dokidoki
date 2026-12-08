package arch_test

import (
	"bytes"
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

func TestEffectiveRoleReadReplacesMongoWithoutCachingRevocations(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 15*time.Minute)
	f := platformCheckout(t, "rbac-reader")
	if err := testcheckout.Copy(f.dir, filepath.Join(f.root, "tests/arch/testdata/rbac-reader")); err != nil {
		t.Fatal(err)
	}
	const shape = "rbacreader"
	raw, err := os.ReadFile(filepath.Join(f.root, "tests/arch/testdata/favoritesremoval/plan/main.go"))
	if err != nil {
		t.Fatal(err)
	}
	writeRemovalFile(t, filepath.Join(f.dir, "cmd", shape, "main.go"), bytes.ReplaceAll(raw, []byte("/catalog/testshape"), []byte("/catalog/"+shape)))
	build := func(name string, alt bool) string {
		chosen := []string{"system.config.source", "system.telemetry.logger", "system.http.accept", "platform.webpolicy.json", "platform.sessionguard", "domains.rbac.path", "domains.rbac.path-proof", "domains.secrets.http", "domains.rbacfixture.access"}
		if !alt {
			requireMissingStoreBeforeIO(t, f, shape, chosen, "domains.rbac.path", "rbac.effective-paths")
		}
		if alt {
			chosen = append(chosen, "domains.rbacfixture.file")
		} else {
			chosen = append(chosen, "system.storage.router", "system.storage.readiness", "system.datastore.coordinator", "integrations.datastore-mongo.driver", "domains.accounts.store", "domains.rbac.effective-paths")
		}
		writeRemovalProfile(f, shape, chosen)
		for _, mode := range []string{"generate", "check"} {
			f.command(mode+" "+shape, f.tool, []string{mode, "-root", f.dir, "-profile", shape}, 0)
		}
		if alt {
			broken := string(f.command("removed native role read", "go", []string{"list", "-deps", "./cmd/" + shape}, 1))
			if !strings.Contains(broken, "rbac/internal/store") && !strings.Contains(broken, "build constraints exclude") {
				t.Fatal(broken)
			}
			for _, name := range []string{"persistence.go", "setup.go", "index_maintenance.go", "path.go"} {
				f.remove("extensions/domains/identity/rbac/" + name)
			}
			f.startCold()
		}
		exe := filepath.Join(f.binDir, exeName(name))
		args := []string{"build", "-mod=readonly", "-p=3", "-o", exe}
		f.command(name, "go", append(args, "./cmd/"+shape), 0)
		return exe
	}
	const route = "/api/v1/admin/secrets/console.staging-backend"
	const permission = "admin.secrets.read"
	add := func(coll string, row bson.M) {
		if _, err := db.Collection(coll).InsertOne(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	add("user-auths", bson.M{"UUID": "reader", "uid": 0, "roles": bson.A{"operator", "missing"}})
	add("user-auths", bson.M{"UUID": "partial", "uid": 17, "roles": bson.A{"missing"}})
	add("rbac-roles", bson.M{"roleName": "operator", "apiPathPermissions": bson.A{permission}})
	if err := db.RunCommand(ctx, bson.D{{Key: "profile", Value: 2}}).Err(); err != nil {
		t.Fatal(err)
	}

	cases := func(revoke func()) []readCase {
		return []readCase{
			{method: "GET", path: route, bearer: "reader", fragment: `"values":{"fixture":"granted"}`},
			{method: "GET", path: route, bearer: "stale", status: 401, fragment: "auth.unauthenticated"},
			{method: "GET", path: route, bearer: "partial", status: 403, fragment: "auth.forbidden"},
			{method: "GET", path: route, bearer: "absent", status: 403, fragment: "auth.forbidden"},
			{method: "GET", path: route, status: 401, fragment: "auth.unauthenticated"},
			{method: "GET", path: route, bearer: "reader", status: 403, fragment: "auth.forbidden", before: revoke},
		}
	}
	serve := func(exe string, env []string, rows []readCase) []string {
		t.Helper()
		all := serveReadRequests(t, exe, env, rows)
		id := regexp.MustCompile(`"requestId":"[a-f0-9]{32}"`)
		for i, row := range all {
			if rows[i].status >= 400 && !id.MatchString(row) {
				t.Fatal("missing request ID", row)
			}
			all[i] = id.ReplaceAllString(row, `"requestId":"<request>"`)
		}
		return all
	}
	grantNative := func(allow bool) {
		permissions := bson.A{}
		if allow {
			permissions = append(permissions, permission)
		}
		if _, err := db.Collection("rbac-roles").UpdateOne(ctx, bson.M{"roleName": "operator"}, bson.M{"$set": bson.M{"apiPathPermissions": permissions}}); err != nil {
			t.Fatal(err)
		}
	}
	native := build("native", false)
	env := []string{"DATA_DIR=" + t.TempDir(), "DATABASE_URI=" + os.Getenv("DOKIDOKI_TEST_MONGODB_URI"), "DATABASE_NAME=" + db.Name()}
	original := serve(native, env, cases(func() { grantNative(false) }))

	for _, q := range []struct {
		filter bson.M
		want   int64
	}{
		{bson.M{"command.find": "user-auths", "command.filter.UUID.$eq": "reader"}, 2},
		{bson.M{"command.find": "user-auths", "command.filter.UUID.$eq": "partial"}, 1},
		{bson.M{"command.find": "user-auths", "command.filter.UUID.$eq": "absent"}, 1},
		{bson.M{"command.aggregate": "rbac-roles", "command.pipeline.0.$match.$and.1.apiPathPermissions.$eq": permission}, 3},
	} {
		n, err := db.Collection("system.profile").CountDocuments(ctx, q.filter)
		if err != nil || n != q.want {
			t.Fatalf("profile %v: got %d want %d: %v", q.filter, n, q.want, err)
		}
	}
	f.remove("extensions/domains/identity/rbac/internal/store")
	f.remove("extensions/domains/identity/rbac/internal/maintenance")
	f.remove("extensions/system/datastore")
	file := build("file", true)
	deps := string(f.command("file deps", "go", []string{"list", "-deps", "-test", "./cmd/" + shape}, 0))
	binary := string(f.command("file modules", "go", []string{"version", "-m", file}, 0))
	for _, term := range []string{"rbac/internal/store", "rbac/internal/maintenance", "go.mongodb.org/mongo-driver/", "extensions/system/datastore"} {
		if strings.Contains(deps, term) || strings.Contains(binary, term) {
			t.Fatal("retained native code", term)
		}
	}
	rules := filepath.Join(f.binDir, "roles.json")
	setRules := func(permission string) {
		writeRemovalFile(t, rules, []byte(`{"Accounts":[{"UUID":"reader","UID":0,"Roles":["operator","missing"]},{"UUID":"partial","UID":17,"Roles":["missing"]}],"Roles":[{"Name":"operator","Paths":[`+permission+`]}]}`))
	}
	setRules(`"` + permission + `"`)
	alternative := serve(file, []string{"EFFECTIVE_PERMISSIONS_FILE=" + rules}, cases(func() { setRules("") }))
	grantNative(true)
	back := serve(native, env, cases(func() { grantNative(false) }))
	if !slices.Equal(original, alternative) || !slices.Equal(original, back) {
		t.Fatal("role boundary changed")
	}
	t.Log("native/file/native: six exact requests through the production session guard and staging route; committed path revocation denies the very next request in each live process")
}
