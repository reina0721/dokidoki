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

func TestEffectiveRoleReadReplacesMongoWithoutCachingRevocations(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 4*time.Minute)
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
		chosen := []string{"system.config.source", "system.telemetry.logger", "system.http.accept", "platform.webpolicy.json", "platform.sessionguard", "domains.rbac.path", "domains.rbac.path-proof", "domains.stagingsecrets.http", "domains.rbacfixture.access"}
		if !alt {
			requireMissingStoreBeforeIO(t, f, shape, chosen, "domains.rbac.path", "rbac.effective-paths")
		}
		if alt {
			chosen = append(chosen, "domains.rbacfixture.file")
		} else {
			chosen = append(chosen, "system.storage.router", "system.storage.readiness", "system.datastore.coordinator", "integrations.datastore-sqlite.driver", "domains.rbac.effective-paths")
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
	const route = "/secret/getStgEnvBackEndSecret"
	add := func(coll string, row bson.M) {
		if _, err := db.Collection(coll).InsertOne(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	add("user-auths", bson.M{"UUID": "reader", "uid": 0, "roles": bson.A{"operator", "missing"}})
	add("user-auths", bson.M{"UUID": "partial", "uid": 17, "roles": bson.A{"missing"}})
	add("rbac-roles", bson.M{"roleName": "operator", "apiPathPermissions": bson.A{route}})
	if err := db.RunCommand(ctx, bson.D{{Key: "profile", Value: 2}}).Err(); err != nil {
		t.Fatal(err)
	}
	const success = `{"success":true,"message":"获取预生产环境后端环境变量机密成功","result":{"envs":{"fixture":true}}}`
	const expired = `{"success":false,"message":"获取预生产环境后端环境变量机密失败，用户 Token 校验未通过","result":{}}`
	denied := func(user string) string {
		return "用户 UUID: " + user + " 在访问 " + route + " 的权限不足，或者用户不存在"
	}
	cases := func(revoke func()) []readCase {
		return []readCase{
			{method: "GET", path: route, cookie: "uuid=reader; token=ok", want: success},
			{method: "GET", path: route, cookie: "uuid=reader; token=stale", want: expired},
			{method: "GET", path: route, cookie: "uuid=partial; token=ok", status: 403, want: denied("partial")},
			{method: "GET", path: route, cookie: "uuid=absent; token=ok", status: 403, want: denied("absent")},
			{method: "GET", path: route, cookie: "token=ok", status: 500, want: "用户执行 RBAC 鉴权时失败，未提供 UUID 或 UID"},
			{method: "GET", path: route, cookie: "uuid=reader; token=ok", status: 403, want: denied("reader"), before: revoke},
		}
	}
	grantNative := func(allow bool) {
		permissions := bson.A{}
		if allow {
			permissions = append(permissions, route)
		}
		if _, err := db.Collection("rbac-roles").UpdateOne(ctx, bson.M{"roleName": "operator"}, bson.M{"$set": bson.M{"apiPathPermissions": permissions}}); err != nil {
			t.Fatal(err)
		}
	}
	native := build("native", false)
	env := []string{"MONGODB_URI=" + os.Getenv("DOKIDOKI_TEST_MONGODB_URI"), "MONGODB_NAME=" + db.Name()}
	original := serveReadRequests(t, native, env, cases(func() { grantNative(false) }))
	records, err := db.Collection("system.profile").Find(ctx, bson.M{"command.aggregate": "user-auths"})
	if err != nil {
		t.Fatal(err)
	}
	var observed []bson.Raw
	if err := records.All(ctx, &observed); err != nil || len(observed) != 5 {
		t.Fatalf("authorization reads %d, want five: %v", len(observed), err)
	}
	for _, row := range observed {
		cmd := row.Lookup("command").Document()
		for want, keys := range map[string][]string{
			"simple":     {"collation", "locale"},
			"rbac-roles": {"pipeline", "2", "$lookup", "from"},
			route:        {"pipeline", "3", "$match", "rolesData.apiPathPermissions"},
		} {
			if got, _ := cmd.Lookup(keys...).StringValueOK(); got != want {
				t.Fatalf("authorization query %v = %q, want %q", keys, got, want)
			}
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
	setRules(`"` + route + `"`)
	alternative := serveReadRequests(t, file, []string{"EFFECTIVE_PERMISSIONS_FILE=" + rules}, cases(func() { setRules("") }))
	grantNative(true)
	back := serveReadRequests(t, native, env, cases(func() { grantNative(false) }))
	if !slices.Equal(original, alternative) || !slices.Equal(original, back) {
		t.Fatal("role boundary changed")
	}
	t.Log("native/file/native: six exact requests through the production session guard and staging route; committed path revocation denies the very next request in each live process")
}
