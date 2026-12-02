package scan

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
)

func TestStrictProfileJSON(t *testing.T) {
	file := filepath.Join(t.TempDir(), "profile.json")
	for _, tc := range []struct{ json, want string }{
		{`{"format":1,"id":"x","selected":[]}`, ""},
		{`{"format":1,"id":"x","id":"y","selected":[]}`, "duplicate field"},
		{`{"format":1,"id":"x","Selected":[]}`, "unknown field"},
		{`{"format":1,"id":"x","selected":null}`, "null"},
		{`{"format":1,"id":"x"}`, "missing field"},
		{`{"format":1,"id":"x","selected":[]} {}`, "trailing"},
		{`{"format":1,"id":"x","selected":[],"providers":{"x":"a","x":"b"}}`, "duplicate field"},
	} {
		if err := os.WriteFile(file, []byte(tc.json), 0600); err != nil {
			t.Fatal(err)
		}
		var p spi.Profile
		err := ReadJSON(file, &p)
		if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
			t.Errorf("%s: got %v, want %s", tc.json, err, tc.want)
		}
	}
}

func TestBuildRegionsAreDisjoint(t *testing.T) {
	platforms, err := ToolPlatforms()
	if err != nil {
		t.Fatal(err)
	}
	pred, err := platforms.SourceCondition("x_linux_arm64.go", "//go:build feature\n\npackage x")
	if err != nil {
		t.Fatal(err)
	}
	regions, err := platforms.Regions([]string{pred, "windows || feature"})
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []Target{{OS: "linux", Arch: "arm64", Tags: []string{"feature"}}, {OS: "windows", Arch: "amd64"}, {OS: "android", Arch: "arm64"}, {OS: "linux", Arch: "amd64", Tags: []string{"feature"}}} {
		matches := 0
		for _, r := range regions {
			if target.Allows(r.Expr) {
				matches++
				if r.Active[pred] != target.Allows(pred) {
					t.Fatalf("wrong active signature on %+v", target)
				}
			}
		}
		if matches != 1 {
			t.Fatalf("%+v matched %d variants", target, matches)
		}
	}
}

func TestDirectPathRejectsEscape(t *testing.T) {
	root := t.TempDir()
	for _, relative := range []string{"../outside", filepath.Join(root, "absolute")} {
		if _, err := DirectPath(root, relative); err == nil {
			t.Fatalf("accepted %q", relative)
		}
	}
}
