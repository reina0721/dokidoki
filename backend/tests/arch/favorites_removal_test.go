package arch_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/optionalhttp"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

const favoritesLeaf = "extensions/domains/library/favorites"
const extraLeaf = "extensions/domains/site/matrixextra"

func writeRemovalFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func writeRemovalProfile(f *archiveFixture, id string, selected []string) {
	f.t.Helper()
	sorted := slices.Clone(selected)
	slices.Sort(sorted)
	b, err := json.MarshalIndent(spi.Profile{Format: 1, ID: id, Selected: sorted}, "", "  ")
	if err != nil {
		f.t.Fatal(err)
	}
	writeRemovalFile(f.t, filepath.Join(f.dir, "extensions/catalog", id, "profile.json"), append(b, '\n'))
}

func regenerateRemovalProfile(f *archiveFixture, id string) {
	f.t.Helper()
	old, err := filepath.Glob(filepath.Join(f.dir, "extensions/catalog", id, "*_gen.go"))
	if err != nil {
		f.t.Fatal(err)
	}
	for _, path := range old {
		f.remove("extensions/catalog/" + id + "/" + filepath.Base(path))
	}
	f.catalog("generate", id, 0)
}

func checkRemovalProfile(f *archiveFixture, id string, selected []string, favorites, extra bool, db *mongo.Database) {
	f.t.Helper()
	f.catalog("check", id, 0)
	exe := f.binary(id)
	var plan struct{ Units, Invoked []string }
	if err := json.Unmarshal(f.command("assemble "+id, exe, nil, 0), &plan); err != nil {
		f.t.Fatal(err)
	}
	want := slices.Clone(selected)
	slices.Sort(want)
	if !slices.Equal(want, plan.Units) {
		f.t.Fatalf("%s: materialized units %v, want %v", id, plan.Units, want)
	}
	for unit, expected := range map[string]bool{
		"domains.favorites.http": favorites, "domains.favorites.setup": favorites, "domains.matrixextra.http": extra,
		"domains.probes.http": true, "domains.profiles.http": true, "domains.accounts.http": true,
		"domains.history.http": true, "domains.history.setup": true, "domains.history.filter": true, "domains.history.watch": true,
		"domains.favorites.repository": favorites, "domains.tags.projections": false,
		"domains.videos.http": false, "domains.videos.store": false,
		"domains.videos.setup": false, "domains.tags.setup": false, "domains.comments.setup": false, "domains.votes.setup": false,
	} {
		if slices.Contains(plan.Invoked, unit) != expected {
			f.t.Fatalf("%s: factory %s invocation must be %t", id, unit, expected)
		}
	}
	deps := strings.Fields(string(f.command("dependencies including tests "+id, "go", []string{"list", "-mod=readonly", "-deps", "-test", "-f", "{{.ImportPath}}", "./cmd/" + id}, 0)))
	for leaf, expected := range map[string]bool{favoritesLeaf: favorites, extraLeaf: extra} {
		linked := slices.ContainsFunc(deps, func(pkg string) bool { return under(pkg, product+"/"+leaf) })
		if linked != expected {
			f.t.Fatalf("%s: dependency on %s = %t, want %t", id, leaf, linked, expected)
		}
	}
	state := func() string {
		data, err := json.Marshal(optionalhttp.Snapshot(f.t, db))
		if err != nil {
			f.t.Fatal(err)
		}
		return fmt.Sprintf("%x", sha256.Sum256(data))
	}
	before := state()
	serveRemovalProfile(f.t, exe, db, favorites, extra)
	after := state()
	name := "matrix3-" + strings.ReplaceAll(f.t.Name(), "/", "-") + "-" + id
	if extra {
		name += "-new-leaf"
	}
	writeMatrixEvidence(f.t, name, struct {
		Profile, FavoriteStateBefore, FavoriteStateAfter string
		Selected, Invoked, Dependencies                  []string
		Catalogs                                         map[string]string
		Favorites, AddedLeaf, ColdCache                  bool
		Commands                                         []archiveCommand
	}{id, before, after, plan.Units, plan.Invoked, deps, f.catalogs(), favorites, extra, f.data.ColdCacheInitiallyEmpty, f.data.Commands})
}

func serveRemovalProfile(t *testing.T, exe string, db *mongo.Database, favorites, extra bool) {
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
	before := optionalhttp.Snapshot(t, db)
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "serve")
	cmd.Env = []string{"SystemRoot=" + os.Getenv("SystemRoot"), "SERVER_ENV=dev", "SERVER_TLS_MODE=proxy", "SERVER_HOST=127.0.0.1", "SERVER_PORT=" + port, "LOG_LEVEL=error", "DATA_DIR=" + t.TempDir(), "DATABASE_URI=" + os.Getenv("DOKIDOKI_TEST_MONGODB_URI"), "DATABASE_NAME=" + db.Name()}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = io.WriteString(stdin, "stop\n")
		_ = stdin.Close()
		if err := cmd.Wait(); err != nil {
			t.Errorf("site exit: %v %s", err, stderr.String())
		}
	}()
	scan := bufio.NewScanner(out)
	ready := false
	for scan.Scan() {
		if scan.Text() == "matrix site ready" {
			ready = true
			break
		}
	}
	if !ready {
		t.Fatalf("site did not become ready: %v", scan.Err())
	}
	client := &http.Client{Timeout: 10 * time.Second}
	base := "http://" + address
	optionalhttp.Assert(t, client, base, db, favorites)
	if !favorites && !reflect.DeepEqual(before, optionalhttp.Snapshot(t, db)) {
		t.Fatal("starting a shape without favorites changed its persistent state")
	}
	response, err := client.Get(base + "/matrix/ping")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	want := http.StatusNotFound
	if extra {
		want = http.StatusNoContent
	}
	if response.StatusCode != want {
		t.Errorf("optional route status %d, want %d", response.StatusCode, want)
	}
}

func TestFavoritesPhysicalRemoval(t *testing.T) {
	f := platformCheckout(t, "matrix3-favorites")
	_, db := mongotest.MongoDatabase(t, 0)
	optionalhttp.Seed(t, db)
	testdata := filepath.Join(f.root, "tests/arch/testdata/favoritesremoval")
	probe, err := os.ReadFile(filepath.Join(testdata, "plan/main.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"matrixcut", "matrixnever"} {
		source := bytes.ReplaceAll(probe, []byte("/catalog/testshape"), []byte("/catalog/"+id))
		writeRemovalFile(t, filepath.Join(f.dir, "cmd", id, "main.go"), source)
	}
	data, err := os.ReadFile(filepath.Join(f.dir, "extensions/catalog/serverfull/profile.json"))
	if err != nil {
		t.Fatal(err)
	}
	var full spi.Profile
	if err = json.Unmarshal(data, &full); err != nil {
		t.Fatal(err)
	}
	// Keep both shapes independent of video and tag providers.
	thin := []string{
		"domains.accounts.http",
		"domains.accounts.registration",
		"domains.accounts.session-proof",
		"domains.accounts.setup",
		"domains.accounts.store",
		"domains.assets.setup",
		"domains.assets.store",
		"domains.blocking.relations",
		"domains.blocking.setup",
		"domains.favorites.http",
		"domains.favorites.repository",
		"domains.favorites.setup",
		"domains.history.filter",
		"domains.history.http",
		"domains.history.setup",
		"domains.history.watch",
		"domains.invitations.claim",
		"domains.invitations.setup",
		"domains.probes.http",
		"domains.profiles.http",
		"domains.profiles.names",
		"domains.profiles.operations",
		"domains.profiles.seed",
		"domains.profiles.setup",
		"domains.rbac.effective-paths",
		"domains.rbac.path",
		"domains.rbac.path-proof",
		"domains.rbac.setup",
		"domains.relationships.read",
		"domains.relationships.setup",
		"domains.verification.factor-storage",
		"domains.verification.proof",
		"domains.verification.runtime",
		"domains.verification.setup",
		"integrations.datastore-mongo.driver",
		"integrations.datastore-sqlite.driver",
		"platform.sessionguard",
		"platform.sessionguard.cookies",
		"platform.webpolicy.json",
		"system.config.source",
		"system.controlconfig.store",
		"system.datastore.coordinator",
		"system.http.accept",
		"system.primitives.clock",
		"system.primitives.random",
		"system.storage.readiness",
		"system.storage.router",
		"system.storage.sync",
		"system.telemetry.logger",
	}
	for _, unit := range thin {
		if !slices.Contains(full.Selected, unit) {
			t.Fatalf("missing serverfull unit %s", unit)
		}
	}
	without := slices.DeleteFunc(slices.Clone(thin), func(id string) bool { return strings.HasPrefix(id, "domains.favorites.") })
	if len(thin)-len(without) != 3 || len(thin) == len(full.Selected) {
		t.Fatal("missing positive control with favorites routes, repository and setup")
	}
	writeRemovalProfile(f, "matrixcut", thin)
	writeRemovalProfile(f, "matrixnever", without)
	for _, id := range []string{"matrixcut", "matrixnever"} {
		regenerateRemovalProfile(f, id)
	}
	checkRemovalProfile(f, "matrixcut", thin, true, false, db)
	checkRemovalProfile(f, "matrixnever", without, false, false, db)
	// Exclude only the shapes and leaves whose selection or physical presence
	// changes. Hash commands, reusable modules, unrelated profiles and consumers.
	protected := func() map[string]string {
		return archiveHashes(t, f.dir, func(r string) bool {
			return !strings.HasPrefix(r, ".cache/") && !under(r, favoritesLeaf) && !under(r, extraLeaf) &&
				!under(r, "extensions/catalog/matrixcut") && !under(r, "extensions/catalog/matrixnever") &&
				!(strings.HasPrefix(r, "extensions/catalog/serverfull/") && inCatalogPackage(r))
		})
	}
	before := protected()
	neverProfile := filepath.Join(f.dir, "extensions/catalog/matrixnever/profile.json")
	neverBytes, err := os.ReadFile(neverProfile)
	if err != nil {
		t.Fatal(err)
	}
	var absentCatalog map[string]string
	if !t.Run("RemoveFavorites", func(t *testing.T) {
		cold := *f
		cold.t = t
		writeRemovalProfile(&cold, "matrixcut", without)
		cold.remove(favoritesLeaf)
		cold.startCold()
		for _, id := range []string{"matrixcut", "matrixnever", "serverfull"} {
			regenerateRemovalProfile(&cold, id)
		}
		checkRemovalProfile(&cold, "matrixcut", without, false, false, db)
		checkRemovalProfile(&cold, "matrixnever", without, false, false, db)
		after, err := os.ReadFile(neverProfile)
		if err != nil || !bytes.Equal(neverBytes, after) {
			t.Fatal("initially unselected profile changed", err)
		}
		strict := cold.catalog("check", "serverfull", 1)
		exe := cold.binary("server")
		startup := string(cold.command("run original serverfull without required favorites", exe, nil, 1))
		for _, diagnosis := range []string{strict, startup} {
			for _, required := range []string{"serverfull", "domains.favorites.http", "domains.favorites.setup"} {
				if !strings.Contains(diagnosis, required) {
					t.Fatalf("missing %s in %s", required, diagnosis)
				}
			}
		}
		if !maps.Equal(before, protected()) {
			t.Fatal("removing favorites changed unrelated source")
		}
		absentCatalog = cold.catalogs()
		writeMatrixEvidence(t, "matrix3-full-refusal", struct {
			Unrelated, Generated map[string]string
			Commands             []archiveCommand
		}{protected(), absentCatalog, cold.data.Commands})
	}) {
		return
	}
	t.Run("RemoveNewOptionalLeaf", func(t *testing.T) {
		cold := *f
		cold.t = t
		if err := testcheckout.Copy(filepath.Join(f.dir, extraLeaf), filepath.Join(testdata, "leaf")); err != nil {
			t.Fatal(err)
		}
		withExtra := append(slices.Clone(without), "domains.matrixextra.http")
		writeRemovalProfile(&cold, "matrixcut", withExtra)
		regenerateRemovalProfile(&cold, "matrixcut")
		checkRemovalProfile(&cold, "matrixcut", withExtra, false, true, db)
		if !maps.Equal(before, protected()) {
			t.Fatal("adding optional leaf changed unrelated source")
		}
		cold.remove(extraLeaf)
		writeRemovalProfile(&cold, "matrixcut", without)
		cold.startCold()
		regenerateRemovalProfile(&cold, "matrixcut")
		checkRemovalProfile(&cold, "matrixcut", without, false, false, db)
		if !maps.Equal(absentCatalog, cold.catalogs()) || !maps.Equal(before, protected()) {
			t.Fatal("removing new optional leaf changed generated or unrelated sources")
		}
		writeMatrixEvidence(t, "matrix3-restored", struct{ UnrelatedBefore, UnrelatedAfter, CatalogBefore, CatalogAfter map[string]string }{before, protected(), absentCatalog, cold.catalogs()})
	})
}
