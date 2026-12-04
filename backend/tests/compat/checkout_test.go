package compat_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/manifestfile"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/serverfull"
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

const fixtureEnv = "DOKIDOKI_PRODUCT_COMPOSITION_CHECKOUT"
const testUnit = "domains.contextfixture.http"

var checkout string
var buildFixture = sync.OnceValue(func() error { return prepareCheckout(checkout) })

func TestMain(m *testing.M) {
	if os.Getenv(fixtureEnv) != "" {
		os.Exit(m.Run())
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		panic(err)
	}
	tmp := filepath.Join(root, ".cache", "tmp")
	if err = os.MkdirAll(tmp, 0755); err != nil {
		panic(err)
	}
	checkout, err = os.MkdirTemp(tmp, "compose-")
	if err != nil {
		panic(err)
	}
	code := m.Run()
	if err = os.RemoveAll(checkout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		code = 1
	}
	os.Exit(code)
}

func fixtureBinary() string {
	if runtime.GOOS == "windows" {
		return "composition.test.exe"
	}
	return "composition.test"
}

// The parent runs each named test in its own process. All cases use a single
// regenerated, independently compiled checkout and isolated database names.
func inFixture(t *testing.T, needsDatabase bool) bool {
	t.Helper()
	if dir := os.Getenv(fixtureEnv); dir != "" {
		actual, err := filepath.Abs("../..")
		if err != nil || actual != dir || !slices.Contains(serverfull.Catalog().Profile.Selected, testUnit) {
			t.Fatal("invalid isolated composition test binary", err)
		}
		return true
	}
	if err := buildFixture(); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), filepath.Join(checkout, fixtureBinary()), "-test.run", "^"+t.Name()+"$", "-test.v")
	cmd.Dir = filepath.Join(checkout, "tests", "compat")
	cmd.Env = append(testcheckout.RuntimeEnv(), fixtureEnv+"="+checkout)
	if needsDatabase {
		cmd.Env = append(cmd.Env, "DOKIDOKI_TEST_MONGODB_URI="+os.Getenv("DOKIDOKI_TEST_MONGODB_URI"))
	}
	output, err := cmd.CombinedOutput()
	if err != nil || !bytes.Contains(output, []byte("--- PASS: "+t.Name()+" ")) {
		t.Fatalf("isolated %s: %v\n%s", t.Name(), err, output)
	}
	return false
}

func copyFile(src, dst string) error {
	data, err := testcheckout.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0644)
}

func jsonFile[T any](path string, edit func(*T) error) error {
	var value T
	if err := manifestfile.Read(path, &value); err != nil {
		return err
	}
	if err := edit(&value); err != nil {
		return err
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0644)
}

func prepareCheckout(dir string) error {
	root, err := filepath.Abs("../..")
	if err != nil {
		return err
	}
	if err = stageCheckout(root, dir); err != nil {
		return err
	}
	fixture := filepath.Join(dir, "tests", "compat", "testdata", "composition")
	extensions := filepath.Join(dir, "extensions")
	if err = testcheckout.Copy(filepath.Join(extensions, "domains", "site", "contextfixture"), filepath.Join(fixture, "contextfixture")); err != nil {
		return err
	}
	if err = testcheckout.Copy(filepath.Join(extensions, "integrations", "smtpfixture"), filepath.Join(fixture, "smtpfixture")); err != nil {
		return err
	}
	for _, item := range []struct{ from, to, id, field, symbol string }{
		{"history", "domains/library/history", "domains.history.http", "register", "FixtureHTTP"},
		{"favorites", "domains/library/favorites/adapters/mongo", "domains.favorites.adapter.mongo.setup", "register", "FixtureSetups"},
		{"votes", "domains/video/votes", "domains.votes.http", "register", "FixtureHTTP"},
		{"greeting", "domains/site/greeting", "domains.greeting.http", "register", "FixtureHTTP"},
		{"hostconfig", "system/http", "system.http.accept", "load", "Ephemeral"},
	} {
		leaf := filepath.Join(extensions, filepath.FromSlash(item.to))
		if err = copyFile(filepath.Join(fixture, item.from, "fixture.go"), filepath.Join(leaf, "fixture.go")); err != nil {
			return err
		}
		err = jsonFile(filepath.Join(leaf, "extension.json"), func(m *spi.Manifest) error {
			for i := range m.Units {
				if m.Units[i].ID == item.id {
					if item.field == "load" {
						m.Units[i].Load = item.symbol
					} else {
						m.Units[i].Register = item.symbol
					}
					return nil
				}
			}
			return fmt.Errorf("missing fixture target %s", item.id)
		})
		if err != nil {
			return err
		}
	}
	for _, observer := range []struct{ leaf, pkg, source, unit, slot, method string }{
		{"system/http", "internal/router", "routeobserver", "system.http.accept", "transport.http.routes", "ObserveRoute"},
		{"system/mongo", "", "setupobserver", "system.mongo.pool", "mongo.setup", "ObserveSetup"},
	} {
		leaf := filepath.Join(extensions, filepath.FromSlash(observer.leaf))
		if err = copyFile(filepath.Join(fixture, observer.source, "fixture.go"), filepath.Join(leaf, filepath.FromSlash(observer.pkg), "observe_fixture.go")); err != nil {
			return err
		}
		err = jsonFile(filepath.Join(leaf, "extension.json"), func(m *spi.Manifest) error {
			for i := range m.Units {
				if m.Units[i].ID != observer.unit {
					continue
				}
				for j := range m.Units[i].Accepts {
					s := &m.Units[i].Accepts[j]
					if s.Slot == observer.slot {
						s.OwnedMethod = observer.method
						return nil
					}
				}
			}
			return fmt.Errorf("missing contribution receiver %s for %s", observer.slot, observer.unit)
		})
		if err != nil {
			return err
		}
	}
	if err = jsonFile(filepath.Join(extensions, "catalog", "serverfull", "profile.json"), func(p *spi.Profile) error {
		index := slices.Index(p.Selected, "integrations.mail-delivery.send")
		if index < 0 {
			return errors.New("site profile omits native SMTP")
		}
		p.Selected[index] = "integrations.smtpfixture.delivery"
		p.Selected = append(p.Selected, testUnit)
		slices.Reverse(p.Selected)
		return nil
	}); err != nil {
		return err
	}
	goRun := func(work string, args ...string) error {
		cmd := exec.CommandContext(context.Background(), "go", args...)
		cmd.Dir = dir
		cmd.Env = append(testcheckout.BuildEnv(), "GOWORK="+work)
		out, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("go %v: %w\n%s", args, err, out)
		}
		return nil
	}
	if err = goRun("off", "run", "./tools/workspace/main.go"); err != nil {
		return err
	}
	work := filepath.Join(dir, ".cache", "go.work")
	if err = goRun(work, "run", "./tools/extcatalog", "generate", "-root", ".", "-profile", "serverfull", "-reverse"); err != nil {
		return err
	}
	if err = goRun(work, "run", "./tools/extcatalog", "check", "-root", ".", "-profile", "serverfull"); err != nil {
		return err
	}
	return goRun(work, "test", "-c", "-o", filepath.Join(dir, fixtureBinary()), "./tests/compat")
}

func stageCheckout(root, dir string) error {
	for _, name := range []string{"go.mod", "go.sum"} {
		if err := copyFile(filepath.Join(root, name), filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	for _, name := range []string{"kernel", "contracts", "extensions", "tools/workspace", "tools/extcatalog", "tests/compat", "tests/support"} {
		if err := testcheckout.Copy(filepath.Join(dir, name), filepath.Join(root, name)); err != nil {
			return err
		}
	}
	return nil
}
