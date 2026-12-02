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

func TestProductAcceptsExternalIdentityAndVerification(t *testing.T) {
	f := platformCheckout(t, "identity-replacement")
	fixture := filepath.Join(f.root, "tests/arch/testdata/identity-replacement")
	if err := testcheckout.Copy(f.dir, fixture); err != nil {
		t.Fatal(err)
	}
	consumers := func() map[string]string {
		files := map[string]string{}
		for _, leaf := range []string{"accounts", "avatars", "profiles", "verification"} {
			path := filepath.Join(f.dir, "extensions/domains/identity", leaf)
			for name, h := range archiveHashes(t, path, func(string) bool { return true }) {
				files[leaf+"/"+name] = h
			}
		}
		return files
	}
	original := consumers()
	name := filepath.Join(f.dir, "extensions/catalog/serverfull/profile.json")
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	var profile spi.Profile
	if err = json.Unmarshal(data, &profile); err != nil {
		t.Fatal(err)
	}
	const external = "platform.identityfixture.providers"
	profile.Selected = append(profile.Selected, external, "platform.identityfixture.observer")
	slices.Sort(profile.Selected)
	if profile.Providers == nil {
		profile.Providers = map[string]string{}
	}
	for _, capability := range []string{"accounts.subject@1", "profiles.names@1", "verification.proof@1"} {
		profile.Providers[capability] = external
	}
	data, err = json.MarshalIndent(profile, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(name, append(data, '\n'), 0644); err != nil {
		t.Fatal(err)
	}
	verify := func(step string) {
		t.Helper()
		f.catalog("generate", "serverfull", 0)
		f.catalog("check", "serverfull", 0)
		out := f.databaseTest(step, "identityreplacement")
		if !bytes.Contains(out, []byte("--- PASS: TestLiveIdentityReplacements ")) ||
			!bytes.Contains(out, []byte("--- PASS: TestUnknownProofFailuresOverHTTP ")) ||
			bytes.Contains(out, []byte("private-proof-provider-fixture")) || !maps.Equal(original, consumers()) {
			t.Fatal("consumer sources, public projection or diagnostics changed")
		}
	}
	verify("three external providers over real HTTP")

	// A v1 JSON provider may publish only webpolicy.json. The newer access
	// layer must still start, preserve wire responses and observe HTTP results.
	path := filepath.Join(f.dir, "extensions/platform/webpolicy/extension.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var manifest spi.Manifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	for i, unit := range manifest.Units {
		if unit.ID == "platform.webpolicy.json" {
			manifest.Units[i].Register = "RegisterJSON"
			manifest.Units[i].Provides = slices.DeleteFunc(unit.Provides, func(p spi.Capability) bool { return p.Name != "webpolicy.json" })
		}
	}
	raw, err = json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	writeRemovalFile(t, path, append(raw, '\n'))
	verify("original v1 JSON provider without the optional observer")
}
