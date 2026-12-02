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
)

func TestProductAcceptsExternalIdentityAndVerification(t *testing.T) {
	f := platformCheckout(t, "identity-replacement")
	fixture := filepath.Join(f.root, "tests/arch/testdata/identity-replacement")
	if err := os.CopyFS(f.dir, os.DirFS(fixture)); err != nil {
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
	f.catalog("generate", "serverfull", 0)
	f.catalog("check", "serverfull", 0)
	out := f.command("three external providers over real HTTP", "go", []string{"test", "-mod=readonly", "-count=1", "-v", "./tests/identityreplacement"}, 0)
	if !bytes.Contains(out, []byte("--- PASS: TestLiveIdentityReplacements ")) || !maps.Equal(original, consumers()) {
		t.Fatalf("consumer source or expected evidence changed: %s", out)
	}
}
