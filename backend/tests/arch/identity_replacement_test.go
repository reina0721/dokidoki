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
	for _, capability := range []string{"accounts.subject@1", "profiles.names@1", "verification.proof@2"} {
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

	// This external v1 embedder calls the same public constructor as an older
	// application. It does not publish the optional observation capability.
	const legacy = "platform.legacyjson"
	legacyDir := filepath.Join(f.dir, "extensions/platform/legacyjson")
	writeRemovalFile(t, filepath.Join(legacyDir, "extension.go"), []byte(`package legacyjson

import (
	"github.com/reina0721/dokidoki/backend/extensions/platform/webpolicy"
	"github.com/reina0721/dokidoki/backend/extensions/platform/webpolicy/api"
)

func RegisterJSON() (api.JSON, error) { return webpolicy.RegisterJSON() }
`))
	writeRemovalFile(t, filepath.Join(legacyDir, "extension.json"), []byte(`{
  "format":1,"id":"platform.legacyjson","version":"1.0.0","spi":{"major":1,"minMinor":0,"maxMinor":0},
  "units":[{"id":"platform.legacyjson","register":"RegisterJSON","provides":[{"name":"webpolicy.json","version":"1.0.0"}]}]
}`))
	if !slices.Contains(profile.Selected, "platform.webpolicy.json") {
		t.Fatal("profile does not select the native JSON unit")
	}
	profile.Selected[slices.Index(profile.Selected, "platform.webpolicy.json")] = legacy
	slices.Sort(profile.Selected)
	data, err = json.MarshalIndent(profile, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	writeRemovalFile(t, name, append(data, '\n'))
	verify("original v1 JSON provider without the optional observer")
}
