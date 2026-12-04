package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestEventAccounting(t *testing.T) {
	start := `{"Action":"start","Package":"p"}
{"Action":"run","Package":"p","Test":"T"}
{"Action":"output","Package":"p","Output":"private test output"}
`
	end := `{"Action":"pass","Package":"p","Test":"T"}
{"Action":"pass","Package":"p"}`
	for _, tc := range []struct {
		name, input string
		pass        bool
	}{
		{"complete", start + end, true}, {"test-skip", start + strings.Replace(end, "pass", "skip", 1), false},
		{"test-fail", start + strings.Replace(end, "pass", "fail", 1), false}, {"truncated", start, false},
		{"empty-package", `{"Action":"start","Package":"p"} {"Action":"skip","Package":"p"}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			err := verify(strings.NewReader(tc.input), &out)
			if (err == nil) != tc.pass || strings.Contains(out.String(), "private") {
				t.Fatalf("err=%v evidence=%s", err, out.String())
			}
		})
	}
}

func TestShortTierAllowsExplicitSkipsWhenOtherTestsPass(t *testing.T) {
	input := `{"Action":"start","Package":"p"}
{"Action":"run","Package":"p","Test":"Static"}
{"Action":"pass","Package":"p","Test":"Static"}
{"Action":"run","Package":"p","Test":"ColdBuild"}
{"Action":"skip","Package":"p","Test":"ColdBuild"}
{"Action":"pass","Package":"p"}`
	var out bytes.Buffer
	if err := verifyMode(strings.NewReader(input), &out, true); err != nil {
		t.Fatalf("expected short mode to allow cold-build skip when static test passes: %v", err)
	}
	allSkipped := `{"Action":"start","Package":"p"}
{"Action":"run","Package":"p","Test":"ColdBuild"}
{"Action":"skip","Package":"p","Test":"ColdBuild"}
{"Action":"pass","Package":"p"}`
	out.Reset()
	if err := verifyMode(strings.NewReader(allSkipped), &out, true); err == nil {
		t.Fatal("expected short mode to fail when zero tests passed")
	}
}

func TestCollectAutoInputsNormalizesLeaves(t *testing.T) {
	inputs, err := collectAutoInputs(".", runOptions{
		leaves:  []string{"domains/site/secrets", "extensions/domains/video/tags"},
		changed: []string{"backend/extensions/catalog/serverfull/profile.json"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"extensions/domains/site/secrets/extension.json",
		"extensions/domains/video/tags/extension.json",
		"backend/extensions/catalog/serverfull/profile.json",
	}
	if strings.Join(inputs, ",") != strings.Join(want, ",") {
		t.Fatalf("inputs = %v, want %v", inputs, want)
	}
}
