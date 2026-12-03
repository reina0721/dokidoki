package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
)

func TestNamedFingerprintTracksOnlySelectedBindings(t *testing.T) {
	root := wiringModule(t)
	const port = "reading.text"
	create := func(dir, owner, source string) {
		d := spi.Declaration{ID: owner, Register: "Bind", Provides: []spi.Capability{
			{Name: port, Version: spi.Version{Major: 1}, From: "out"},
		}}
		putJSON(t, root, dir+"/extension.json", spi.Manifest{Format: 2, ID: owner, Version: spi.Version{Major: 1}, SPI: spi.Span{Major: 1}, Units: []spi.Declaration{d}})
		put(t, root, dir+"/extension.go", source)
	}
	read := func() []byte {
		b, err := os.ReadFile(filepath.Join(root, "components/catalog/jobs/catalog_gen.go"))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	generate := func() []byte {
		if err := cli(t, root, "generate"); err != nil {
			t.Fatal(err)
		}
		if err := cli(t, root, "check"); err != nil {
			t.Fatal(err)
		}
		return read()
	}
	const code = "package reader\ntype Result = string\nfunc Bind() (out Result, err error) { return }\n"
	const chosen, other = "components/platform/selected", "components/platform/spare"
	create(chosen, "platform.selected", code)
	create(other, "platform.spare", code)
	profile(t, root, "platform.selected")
	initial := generate()
	put(t, root, other+"/extension.go", strings.Replace(code, "= string", "= int", 1))
	put(t, root, chosen+"/extension.go", code+"func Unrelated() bool { return true }\n")
	if !bytes.Equal(initial, generate()) {
		t.Fatal("an unrelated symbol changed selected catalog bytes")
	}
	put(t, root, chosen+"/extension.go", strings.Replace(code, "= string", "= int", 1))
	if err := cli(t, root, "check"); err == nil {
		t.Fatal("check accepted stale bindings after a selected alias changed")
	}
	if bytes.Equal(initial, generate()) {
		t.Fatal("selected alias changed without invalidating its fingerprint")
	}
	profile(t, root, "platform.selected", "platform.spare")
	_ = cli(t, root, "generate") // Generation also emits a pre-I/O diagnostic catalog.
	if err := cli(t, root, "check"); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("expected ambiguous providers for %s, got %v", port, err)
	}
	if !bytes.Contains(read(), []byte("ambiguous")) {
		t.Fatal("candidate conflict missing from generated catalog")
	}
}

func TestNamedCatalogIsStableWhenCapabilityRolesAreReordered(t *testing.T) {
	root := wiringModule(t)
	profile(t, root, "platform.pair")
	const dir = "components/platform/pair/"
	put(t, root, dir+"extension.go", "package pair\ntype Pair struct { Right, Left string }\nfunc Bind()(out Pair, err error){return}\n")
	d := spi.Declaration{ID: "platform.pair", Register: "Bind", Provides: []spi.Capability{
		{Name: "reading.right", Version: spi.Version{Major: 1}, From: "out.Right"},
		{Name: "reading.left", Version: spi.Version{Major: 1}, From: "out.Left"},
	}}
	generate := func() []byte {
		putJSON(t, root, dir+"extension.json", spi.Manifest{ID: d.ID, Format: spi.NamedFormat, Version: spi.Version{Major: 1}, SPI: spi.Span{Major: 1}, Units: []spi.Declaration{d}})
		if err := cli(t, root, "generate"); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(root, "components/catalog/jobs/catalog_gen.go"))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	original := generate()
	slices.Reverse(d.Provides)
	if !bytes.Equal(original, generate()) {
		t.Fatal("declaration order changed the named catalog")
	}
}
