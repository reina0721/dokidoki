package arch_test

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

func TestProductReplacesAWSSecretsWithExternalVault(t *testing.T) {
	f := platformCheckout(t, "secret-replacement")
	if err := testcheckout.Copy(f.dir, filepath.Join(f.root, "tests/arch/testdata/secret-replacement")); err != nil {
		t.Fatal(err)
	}
	consumer := filepath.Join(f.dir, "extensions/domains/site/secrets")
	hashes := func() map[string]string { return archiveHashes(t, consumer, func(string) bool { return true }) }
	before := hashes()
	native := filepath.Join(f.dir, "extensions/integrations/secretreader")
	archive := filepath.Join(t.TempDir(), "removed-vendor")
	if err := os.Rename(native, archive); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(f.dir, "extensions/catalog/serverfull/profile.json")
	input, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	f.catalog("generate", "serverfull", 0)
	f.checkFullPreflight("required native reader missing", []string{"integrations.secretreader.read"}, `missing selected unit "integrations.secretreader.read"`)
	var p spi.Profile
	if err = json.Unmarshal(input, &p); err != nil {
		t.Fatal(err)
	}
	i := slices.Index(p.Selected, "integrations.secretreader.read")
	if i < 0 {
		t.Fatal("missing native provider")
	}
	p.Selected[i] = "integrations.textvault.serve"
	slices.Sort(p.Selected)
	out, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	writeRemovalFile(t, file, append(out, '\n'))
	lite := filepath.Join(f.dir, "extensions/catalog/serverlite/profile.json")
	originalLite, err := os.ReadFile(lite)
	if err != nil {
		t.Fatal(err)
	}
	var lp spi.Profile
	if err = json.Unmarshal(originalLite, &lp); err != nil {
		t.Fatal(err)
	}
	li := slices.Index(lp.Selected, "integrations.secretreader.read")
	if li < 0 {
		t.Fatal("serverlite missing native provider")
	}
	lp.Selected[li] = "integrations.textvault.serve"
	slices.Sort(lp.Selected)
	liteJSON, err := json.MarshalIndent(lp, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	writeRemovalFile(t, lite, append(liteJSON, '\n'))
	f.catalog("generate", "serverlite", 0)
	f.catalog("check", "serverlite", 0)
	f.startCold()
	f.catalog("generate", "serverfull", 0)
	f.catalog("check", "serverfull", 0)
	deps := f.command("external vault build closure", "go", []string{"list", "-deps", "./cmd/server"}, 0)
	if bytes.Contains(deps, []byte("aws-sdk-go-v2/service/secretsmanager")) || bytes.Contains(deps, []byte("integrations/secretreader")) || !bytes.Contains(deps, []byte("integrations/textvault")) {
		t.Fatal("unexpected server dependency closure")
	}
	result := f.databaseTest("selected external logical resource over real HTTP", "secretreplacement")
	if !bytes.Contains(result, []byte("--- PASS: TestExternalVaultOverTheOriginalConsoleRoute ")) || bytes.Contains(result, []byte("private-fixture-diagnostic")) || !maps.Equal(before, hashes()) {
		t.Fatal("external provider changed the consumer or public diagnostics")
	}
	if err = os.Rename(archive, native); err != nil {
		t.Fatal(err)
	}
	writeRemovalFile(t, lite, originalLite)
	f.catalog("generate", "serverlite", 0)
	f.catalog("check", "serverlite", 0)
	writeRemovalFile(t, file, input)
	f.catalog("generate", "serverfull", 0)
	f.catalog("check", "serverfull", 0)
	exe := filepath.Join(f.binDir, exeName("native-rollback.test"))
	f.command("compile restored release", "go", []string{"test", "-c", "-p=3", "-mod=readonly", "-o", exe, "./tests/compat"}, 0)
	restored := f.command("restored native console HTTP", exe, []string{"-test.v", "-test.run", "^TestServerfullSecretsRejectsCookieOnlyWithCORSIntactLive$"}, 0, "DOKIDOKI_TEST_MONGODB_URI="+os.Getenv("DOKIDOKI_TEST_MONGODB_URI"))
	if !bytes.Contains(restored, []byte("--- PASS: TestServerfullSecretsRejectsCookieOnlyWithCORSIntactLive ")) {
		t.Fatal("native rollback did not run the original HTTP assertions")
	}
}
