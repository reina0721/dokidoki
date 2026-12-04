package main

import (
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSelectedRegistrationPackage(t *testing.T) {
	root := wiringModule(t)
	const owner = "system.storage"
	const dir = "components/system/storage/"
	manifest := spi.Manifest{Format: spi.NamedFormat, ID: owner, Version: spi.Version{Major: 1}, SPI: spi.Span{Major: 1},
		Units: []spi.Declaration{{ID: owner + ".facts", Register: "Bind", RegisterPackage: "facts"}, {ID: owner + ".base", Register: "Bind"}},
	}
	write := func() { putJSON(t, root, dir+"extension.json", manifest) }
	write()
	put(t, root, dir+"extension.go", "package storage\nfunc Bind()error{panic(\"unselected root\")}\n")
	put(t, root, dir+"facts/extension.go", "package facts\nimport \"fmt\"\nfunc Bind()error{fmt.Println(\"selected child\");return nil}\n")
	profile(t, root, owner+".facts")
	if err := cli(t, root, "generate"); err != nil {
		t.Fatal(err)
	}
	if err := cli(t, root, "check"); err != nil {
		t.Fatal(err)
	}
	out, err := runWiring(root)
	if err != nil || !strings.Contains(string(out), "selected child") {
		t.Fatalf("child registration: %s %v", out, err)
	}
	put(t, root, dir+"facts/extension.go", "package facts\nfunc Bind(_ int)error{return nil}\n")
	if err := cli(t, root, "check"); err == nil {
		t.Fatal("accepted stale child signature")
	}
	for _, invalid := range []string{"../other", "internal", "/tmp", "api", "testdata", "vendor"} {
		manifest.Units[0].RegisterPackage = invalid
		write()
		if err := cli(t, root, "generate"); err == nil {
			t.Fatalf("accepted %q", invalid)
		}
	}
	if err := os.Symlink(filepath.Join(root, dir, "facts"), filepath.Join(root, dir, "redirect")); err == nil {
		manifest.Units[0].RegisterPackage = "redirect"
		write()
		if err := cli(t, root, "generate"); err == nil {
			t.Fatal("accepted symlink registration")
		}
	}
}
