package main

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func TestReleaseTargetsCoverHostAndBothLinuxArchitecturesOnce(t *testing.T) {
	all, err := targets("all")
	if err != nil {
		t.Fatal(err)
	}
	want := []target{{"linux", "amd64"}, {"linux", "arm64"}}
	host := target{runtime.GOOS, runtime.GOARCH}
	if !slices.Contains(want, host) {
		want = append(want, host)
	}
	if !slices.Equal(all, want) {
		t.Fatalf("wrong release matrix: %v", all)
	}
	for _, sel := range []string{"host", "amd64", "arm64"} {
		selected, err := targets(sel)
		if err != nil || len(selected) != 1 || !slices.Contains(want, selected[0]) {
			t.Fatalf("bad selector %q", sel)
		}
	}
	if _, err := targets("../arm64"); err == nil {
		t.Fatal("invalid target accepted")
	}
}

func TestReleaseHashesTheBindingActuallySelectedForItsTarget(t *testing.T) {
	for _, file := range []string{"catalog_gen.go", "catalog_c615d0c3f78980e5_gen.go"} {
		got, err := selectedBinding([]string{"profile.go", file})
		if err != nil || got != file {
			t.Fatal(got, err)
		}
	}
	for _, files := range [][]string{{"profile.go"}, {"catalog_gen.go", "catalog_other_gen.go"}} {
		if _, err := selectedBinding(files); err == nil {
			t.Fatalf("accepted invalid compiled binding set %v", files)
		}
	}
}

func TestSymbolEvidenceRejectsFallbacksAndWrongBinary(t *testing.T) {
	header := `{"name":"govulncheck-extract","version":"0.1.0"}` + "\n"
	meta := `"path":"github.com/reina0721/dokidoki/backend/cmd/server","goVersion":"go1.27.4","goos":"windows","goarch":"amd64"`
	target := target{"windows", "amd64"}
	artifact := artifact{Command: "server", GoVersion: "go1.27.4"}
	valid := "{" + meta + `,"pkgSymbols":[{"pkg":"main","name":"main"},{"pkg":"hello","name":"inline"}]}`
	n, err := inspectSymbols([]byte(header+valid), target, artifact)
	if err != nil || n != 2 {
		t.Fatal("lost symbol records", err)
	}
	for _, data := range []string{
		header + "{" + meta + "}", header + "{" + meta + `,"pkgSymbols":[{"name":"main","pkg":"runtime"}]}`,
		header + valid + "{}", `{"version":"new"}` + "\n" + valid,
		header + `{"path":"other","goarch":"amd64","pkgSymbols":[{"pkg":"main","name":"main"}]}`,
	} {
		if _, err := inspectSymbols([]byte(data), target, artifact); err == nil {
			t.Fatal("accepted incomplete or mismatched extraction")
		}
	}
}

func TestManifestAndComponentsAreSpecificToTheRecordedTarget(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("dist", 0755); err != nil {
		t.Fatal(err)
	}
	tg := target{"linux", "amd64"}
	m := manifest{Format: 1, Target: tg, Binaries: []artifact{{Command: "server", Modules: []module{{"example.test/library", "v1.2.3", "hash"}}}}}
	path := filepath.Join("dist", "release-linux-amd64.json")
	if err := writeJSON(path, m); err != nil {
		t.Fatal(err)
	}
	if _, err := readManifest(tg); err != nil {
		t.Fatal(err)
	}
	other := m
	other.Target.Arch = "arm64"
	if err := writeJSON(path, other); err != nil {
		t.Fatal(err)
	}
	if _, err := readManifest(tg); err == nil {
		t.Fatal("cross-target manifest accepted")
	}
	for _, test := range []struct {
		body string
		pass bool
	}{
		{`{"bomFormat":"CycloneDX","components":[{"name":"example.test/library","version":"v1.2.3"}]}`, true},
		{`{"bomFormat":"CycloneDX","components":[{"name":"example.test/library","version":"v1.2.2"}]}`, false},
		{`{"bomFormat":"CycloneDX","components":[]}`, false}, {`{"components":[]}`, false},
	} {
		if err := os.WriteFile(path, []byte(test.body), 0600); err != nil {
			t.Fatal(err)
		}
		if (verifyBOM(path, m.Binaries[0]) == nil) != test.pass {
			t.Fatal("wrong inventory decision")
		}
	}
}

func TestLicenseInputsAreNamedDocuments(t *testing.T) {
	for _, name := range []string{"LICENSE", "License.md", "COPYING-APACHE", "NOTICE.txt", "PATENTS"} {
		if !legalFile(name) {
			t.Fatalf("missed %s", name)
		}
	}
	for _, name := range []string{".env", "private-key.pem", "credentials.json", "go.mod", "licensedata.go"} {
		if legalFile(name) {
			t.Fatalf("unexpected license input %q", name)
		}
	}
}
