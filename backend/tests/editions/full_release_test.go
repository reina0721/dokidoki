package editions_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/support/siteprocess"
	"github.com/reina0721/dokidoki/backend/tests/support/wirecheck"
)

// The six business cases run against the same five production commands.
// The barrier build used by B changes the test-side timing only.
func TestCompleteReleaseScenarios(t *testing.T) {
	editions := []string{"mongo", "sqlite"}
	if selected := os.Getenv("DOKIDOKI_SCENARIO_EDITION"); selected != "" {
		if !slices.Contains(editions, selected) {
			t.Fatal("unknown scenario edition", selected)
		}
		editions = []string{selected}
	}
	for _, edition := range editions {
		t.Run(edition, func(t *testing.T) {
			stageProduct(t, edition)
			t.Run("A", func(t *testing.T) { verifyIdentity(t, edition) })
			t.Run("B", func(t *testing.T) { verifyVideoLifecycle(t, edition) })
			t.Run("C", func(t *testing.T) { verifyMedia(t, edition) })
			t.Run("D", func(t *testing.T) {
				t.Run("community", func(t *testing.T) { verifyCommunity(t, edition) })
				t.Run("capacity", func(t *testing.T) { verifyListCapacity(t, edition) })
			})
			t.Run("E", func(t *testing.T) { verifyLibrary(t, edition) })
			t.Run("F", func(t *testing.T) {
				t.Run("maintenance", func(t *testing.T) { verifyMaintenance(t, edition) })
				t.Run("audit", func(t *testing.T) { verifyAudit(t, edition) })
			})
		})
	}
}

func verifyMedia(t *testing.T, edition string) {
	bin := buildProductCommand(t, edition, "server", "serverfull", []string{"extensions/domains/library/assets/adapters/" + edition})
	db := identityStorage(t, edition)
	peer := newLibraryMediaPeer(t)
	env := slices.Concat(db.Writer, peer.env(), []string{"CORS_ALLOWED_ORIGINS=https://community.example", "ADMISSION_ALLOWED_ORIGINS=https://community.example", "ADMISSION_ENFORCE_ORIGIN=guarded"})
	p := siteprocess.StartControlled(t, bin, t.TempDir(), env, http.StatusOK)
	db.group("seed", "")
	db.library("seed")
	media := libraryMedia(t, librarySite{p.Client, p.URL}, db, peer)
	p.Stop()
	state := db.library("state")
	if state.Avatar != media.Avatar || state.Reservations != 4 || state.References != 2 {
		t.Fatal("media receipt, persisted references, or reservations differ", state)
	}
	checkLibraryInventory(t, edition, env)
}

var commands = map[string]string{"server": "serverfull", "data-maintenance": "datamaintain", "mail-delivery-ops": "maildeliveryops", "video-index-ops": "videoindexops", "video-index-worker": "videoindexworker"}

func fileDigest(t *testing.T, path string) string {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	hash := sha256.New()
	if _, err = io.Copy(hash, file); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(hash.Sum(nil))
}

func stageProduct(t *testing.T, edition string) string {
	t.Helper()
	t.Setenv("CGO_ENABLED", "0")
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	return stageProductFrom(t, edition, root, filepath.Join(t.TempDir(), "backend"))
}

// A cold release passes its already-pruned source checkout through exactly the
// same official generator, compiler and runtime selection as ordinary releases.
func stageProductFrom(t *testing.T, edition, source, dir string) string {
	t.Helper()
	workspace := filepath.Join(source, "go.work")
	if _, err := os.Stat(workspace); os.IsNotExist(err) {
		workspace = filepath.Join(source, ".cache", "go.work")
	}
	goCommand(t, source, workspace, "run", "./tools/edition", "-edition", edition, "-out", dir)
	var err error
	work := filepath.Join(dir, ".cache", "go.work")
	bins := t.TempDir()
	report := map[string]map[string]any{}
	evidence := os.Getenv("DOKIDOKI_EDITION_EVIDENCE")
	if evidence != "" {
		if err = os.MkdirAll(evidence, 0700); err != nil {
			t.Fatal(err)
		}
	}

	for command, profile := range commands {
		raw := goCommand(t, dir, work, "list", "-deps", "-json=ImportPath,Module", "./cmd/"+command)
		deps := releaseDependencies(t, edition, command, raw)
		if evidence != "" {
			if err = os.WriteFile(filepath.Join(evidence, edition+"-"+command+".deps.json"), []byte(raw), 0600); err != nil {
				t.Fatal(err)
			}
		}
		if err = os.WriteFile(filepath.Join(bins, command+".deps"), []byte(strings.Join(deps, "\n")), 0600); err != nil {
			t.Fatal(err)
		}
		bin := executable(bins, command)
		goCommand(t, dir, work, "build", "-mod=readonly", "-trimpath", "-buildvcs=false", "-o", bin, "./cmd/"+command)
		metadata := goCommand(t, dir, work, "version", "-m", bin)
		if !strings.Contains(metadata, "CGO_ENABLED=0") {
			t.Fatalf("%s requires a static release", command)
		}
		dirProfile := filepath.Join(dir, "extensions", "catalog", profile)
		report[command] = map[string]any{"profile": profile, "profile_sha256": fileDigest(t, filepath.Join(dirProfile, "profile.json")), "bindings_sha256": fileDigest(t, filepath.Join(dirProfile, "catalog_gen.go")), "binary_sha256": fileDigest(t, bin), "packages": len(deps)}
	}
	goCommand(t, dir, work, "test", "-count=1", "./extensions/catalog/minimal")
	b, _ := json.MarshalIndent(report, "", "  ")
	t.Logf("%s complete products: %s", edition, b)
	if evidence != "" {
		if err = os.WriteFile(filepath.Join(evidence, edition+"-release.json"), b, 0644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("DOKIDOKI_SCENARIO_BIN_"+strings.ToUpper(edition), bins)
	return bins
}

func TestSQLiteCompleteAnonymousWire(t *testing.T) {
	bin := buildProductCommand(t, "sqlite", "server", "serverfull", []string{"extensions/system/sqlite"})
	client, url, stop := siteprocess.StartWithReadiness(t, bin, t.TempDir(), []string{"SQLITE_PATH=" + filepath.Join(t.TempDir(), "server.db")}, http.StatusOK)
	defer stop()
	wirecheck.Anonymous(t, client, url, wirecheck.Read(t, filepath.Join("..", "compat", "testdata", "wire", "anonymous.json")))
}
