package arch_test

import (
	"bytes"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

func TestVideoAcceptsIndependentUploadAndSearchProviders(t *testing.T) {
	f := platformCheckout(t, "media-replacement")
	if err := testcheckout.Copy(f.dir, filepath.Join(f.root, "tests/arch/testdata/media-replacement")); err != nil {
		t.Fatal(err)
	}
	worker := "cmd/video-index-worker"
	if err := testcheckout.Copy(filepath.Join(f.dir, worker), filepath.Join(f.root, worker)); err != nil {
		t.Fatal(err)
	}
	hashConsumers := func() map[string]string {
		hashes := map[string]string{}
		for _, leaf := range []string{"video/videos", "identity/avatars", "library/assets", "community/feedgroups"} {
			for name, digest := range archiveHashes(t, filepath.Join(f.dir, "extensions/domains", leaf), func(string) bool { return true }) {
				hashes[leaf+"/"+name] = digest
			}
		}
		return hashes
	}
	original := hashConsumers()
	for _, leaf := range []string{"imageupload", "videoupload", "videosearch"} {
		f.remove("extensions/integrations/" + leaf)
	}
	const selected = "integrations.mediafixture.ports"
	for _, name := range []string{"serverfull", "videoindexworker"} {
		editPermissionJSON(t, filepath.Join(f.dir, "extensions/catalog", name, "profile.json"), func(p *spi.Profile) {
			p.Selected = slices.DeleteFunc(p.Selected, func(id string) bool {
				return id == "integrations.image-upload.sign" || id == "integrations.video-upload.reserve" || id == "integrations.video-search.index"
			})
			p.Selected = append(p.Selected, selected)
			if name == "serverfull" {
				p.Selected = append(p.Selected, "integrations.image-gateway.sign", "integrations.video-gateway.reserve")
			}
			slices.Sort(p.Selected)
		})
		f.catalog("generate", name, 0)
		f.catalog("check", name, 0)
	}
	f.startCold()
	for _, command := range []string{"server", "video-index-worker"} {
		absent := []string{"extensions/integrations/imageupload", "extensions/integrations/videoupload", "extensions/integrations/videosearch"}
		if command == "video-index-worker" {
			absent = append(absent, "extensions/integrations/imagegateway", "extensions/integrations/videogateway")
		}
		f.platformDependencies(command, absent...)
		expected := []string{"mediafixture"}
		if command == "server" {
			expected = append(expected, "imagegateway", "videogateway")
		}
		for _, provider := range expected {
			seen := slices.ContainsFunc(f.data.Dependencies[command], func(p archivePackage) bool {
				return p.ImportPath == product+"/extensions/integrations/"+provider
			})
			if !seen {
				t.Fatalf("%s does not contain the selected provider %s", command, provider)
			}
		}
		f.command("build independent "+command, "go", []string{"build", "-p=3", "-mod=readonly", "-o", filepath.Join(f.binDir, exeName(command)), "./cmd/" + command}, 0)
	}
	out := f.databaseTest("real website and worker use alternate media protocol", "mediareplacement")
	for _, name := range []string{"TestSiteConsumesNeutralMediaProtocols", "TestSiteReplacesImageGrantProviderAndCancels", "TestWorkerRepairsThroughNeutralProjection"} {
		if !bytes.Contains(out, []byte("--- PASS: "+name+" ")) {
			t.Fatal("missing wire exercise", name)
		}
	}
	if !maps.Equal(original, hashConsumers()) {
		t.Fatal("consumer changed during replacement")
	}
	// A different projection major cannot satisfy the installed management and worker contracts.
	path := filepath.Join(f.dir, "extensions/integrations/mediafixture/extension.json")
	editPermissionJSON(t, path, func(m *spi.Manifest) {
		for i, p := range m.Units[0].Provides {
			if p.Name == "video-search.projection" {
				m.Units[0].Provides[i].Version.Major = 3
			}
		}
	})
	for _, shape := range []struct{ profile, owner string }{
		{"serverfull", "domains.videos.management-http"},
		{"videoindexworker", "domains.videos.index-restorer"},
	} {
		f.catalog("generate", shape.profile, 0)
		diagnostic := f.catalog("check", shape.profile, 1)
		if !strings.Contains(diagnostic, "video-search.projection") || !strings.Contains(diagnostic, shape.owner) {
			t.Fatal("incomplete owner diagnostic", diagnostic)
		}
	}
	f.command("missing projection rejects before configuration", "go", []string{"test", "-mod=readonly", "-count=1", "./tests/mediarejected"}, 0)
}
