package spi_test

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
)

func golden(t *testing.T, file string, target any) {
	t.Helper()
	b, err := os.ReadFile("testdata/" + file)
	if err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(bytes.NewReader(b))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(target)
	if err != nil {
		t.Fatal(err)
	}
	var expected, actual any
	if err := json.Unmarshal(b, &expected); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(encoded, &actual); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(expected, actual) {
		t.Fatalf("wire shape changed: %s", encoded)
	}
}

func TestV1DeclarationsRoundTrip(t *testing.T) {
	var m spi.Manifest
	var p spi.Profile
	golden(t, "extension.v1.json", &m)
	golden(t, "profile.v1.json", &p)
	if m.Version != (spi.Version{Major: 1, Minor: 3, Patch: 2}) || p.Selected[1] != m.Units[0].ID || m.Units[0].Requires[0].Range.MaxMinor != 3 {
		t.Fatal(m, p)
	}
}
func TestVersionRejectsAmbiguousAndOutOfRangeValues(t *testing.T) {
	for _, bad := range []string{"1.0", "1.00.0", "1.0.0.0", "1.+0.0", "-1.0.0", "1.65536.0", "1.0.0-beta", " 1.0.0"} {
		v := spi.Version{Major: 3}
		if v.UnmarshalText([]byte(bad)) == nil || v.Major != 3 {
			t.Errorf("accepted or partially applied %q", bad)
		}
	}
	var v spi.Version
	if err := v.UnmarshalText([]byte("0.65535.0")); err != nil || v.Minor != 65535 {
		t.Fatal(v, err)
	}
}
