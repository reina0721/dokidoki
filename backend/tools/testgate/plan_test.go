package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Use this test executable as the Go command for isolated gate tests. No release,
// replica set, compiler, or network participates in the fixture.
func TestMain(m *testing.M) {
	if fixture := os.Getenv("GO_TESTGATE_COMMAND_FIXTURE"); fixture != "" {
		if err := fixtureGo(fixture, os.Args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

type invocation struct {
	Dir, Edition string
	Args         []string
}

func fixtureGo(fixture string, args []string) error {
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	edition := os.Getenv("DOKIDOKI_SCENARIO_EDITION")
	log, err := os.OpenFile(filepath.Join(fixture, "calls"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	err = json.NewEncoder(log).Encode(invocation{filepath.Base(dir), edition, args})
	if err != nil {
		log.Close()
		return err
	}
	if err = log.Close(); err != nil {
		return err
	}
	e := json.NewEncoder(os.Stdout)
	switch args[0] {
	case "build":
		return nil
	case "list":
		name := "unit/" + filepath.Base(dir)
		if filepath.Base(dir) == "backend" {
			name = editionsPackage
			if err = e.Encode(pkg{ImportPath: compatPackage, TestGoFiles: []string{"mongo_wire_test.go"}}); err != nil {
				return err
			}
		}
		for _, p := range []pkg{{ImportPath: "pure"}, {ImportPath: name, TestGoFiles: []string{"local_test.go"}}, {ImportPath: name + "/external", XTestGoFiles: []string{"external_test.go"}}} {
			if err = e.Encode(p); err != nil {
				return err
			}
		}
		return nil
	case "test":
		var filter string
		if i := slices.Index(args, "-run"); i >= 0 {
			filter = args[i+1]
		}
		for _, name := range args[1:] {
			if name != compatPackage && !strings.HasPrefix(name, "unit/") && !strings.HasPrefix(name, editionsPackage) {
				continue
			}
			var ids []testID
			ids = append(ids, testID{name, "TestUnit"})
			if name == editionsPackage {
				if filter == "" || strings.HasPrefix(filter, "^"+scenarios+"$") {
					ids = append(ids, scenarioIDs(edition)...)
					if err = fixtureRelease(os.Getenv("DOKIDOKI_EDITION_EVIDENCE"), edition); err != nil {
						return err
					}
				}
			}
			isWire := edition == "mongo" && name == compatPackage || edition == "sqlite" && name == editionsPackage && filter == "^"+wire+"$"
			if isWire {
				routes, err := wireIDs(dir, edition)
				if err != nil {
					return err
				}
				wantTest := wire
				if edition == "mongo" {
					wantTest = "TestFullHTTPAnonymousWire"
				}
				for _, route := range routes {
					if route.pkg != name || !strings.HasPrefix(route.test, wantTest+"/") {
						return fmt.Errorf("wire case has wrong package or test: %+v", route)
					}
				}
				ids = append(ids, routes...)
			}
			e.Encode(event{Action: "start", Package: name})
			for _, id := range ids {
				if id.test == scenarios+"/sqlite/D" && os.Getenv("GO_TESTGATE_FIXTURE_OMIT") != "" {
					fmt.Fprint(os.Stdout, "{\"Action\":\"output\",\"Package\":\"fixture\",\"Output\":\"fixture diagnostic\\n\"}\n")
					continue
				}
				e.Encode(event{Action: "run", Package: name, Test: id.test})
				e.Encode(event{Action: "pass", Package: name, Test: id.test})
			}
			e.Encode(event{Action: "pass", Package: name})
		}
		return nil
	}
	return fmt.Errorf("unrecognized fixture command %v", args)
}

func fixtureRelease(dir, edition string) error {
	reports := make(map[string]map[string]any)
	sum := strings.Repeat("a", 64)
	for command, profile := range map[string]string{"server": "serverfull", "data-maintenance": "datamaintain", "mail-delivery-ops": "maildeliveryops", "video-index-ops": "videoindexops", "video-index-worker": "videoindexworker"} {
		reports[command] = map[string]any{"profile": profile, "profile_sha256": sum, "bindings_sha256": sum, "binary_sha256": sum, "packages": 1}
	}
	return writeJSON(filepath.Join(dir, edition+"-release.json"), reports)
}

func TestGatePlans(t *testing.T) {
	for _, version := range []string{"mongo", "sqlite", "incomplete"} {
		t.Run(version, func(t *testing.T) {
			fixture := t.TempDir()
			t.Setenv("GO_TESTGATE_COMMAND_FIXTURE", fixture)
			root := filepath.Join(fixture, "backend")
			for _, dir := range []string{"kernel", "contracts", "tests/compat/testdata/wire"} {
				if err := os.MkdirAll(filepath.Join(root, dir), 0700); err != nil {
					t.Fatal(err)
				}
			}
			golden, err := os.ReadFile(filepath.Join("..", "..", "tests", "compat", "testdata", "wire", "anonymous.json"))
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(filepath.Join(root, "tests", "compat", "testdata", "wire", "anonymous.json"), golden, 0600); err != nil {
				t.Fatal(err)
			}
			binary, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			edition := version
			if version == "incomplete" {
				edition = "sqlite"
				t.Setenv("GO_TESTGATE_FIXTURE_OMIT", "1")
			}
			g := gate{root: root, evidence: t.TempDir(), edition: edition, race: edition == "mongo", goCmd: binary}
			err = g.verify()
			if version == "incomplete" {
				if err == nil || !strings.Contains(err.Error(), scenarios+"/sqlite/D") {
					t.Fatalf("missing case passed: %v", err)
				}
				diag, readErr := os.ReadFile(filepath.Join(g.evidence, "sqlite-scenarios.log"))
				if readErr != nil || !strings.Contains(string(diag), "fixture diagnostic") {
					t.Fatalf("lost diagnostic: %s %v", diag, readErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			calls, err := os.Open(filepath.Join(fixture, "calls"))
			if err != nil {
				t.Fatal(err)
			}
			defer calls.Close()
			var commands []invocation
			d := json.NewDecoder(calls)
			for {
				var call invocation
				err = d.Decode(&call)
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Fatal(err)
				}
				if call.Edition != edition {
					t.Fatalf("wrong scenario edition: %+v", call)
				}
				commands = append(commands, call)
			}
			if edition == "sqlite" {
				if len(commands) != 2 {
					t.Fatal(commands)
				}
				for i, filter := range []string{"^" + scenarios + "$/^sqlite$", "^" + wire + "$"} {
					want := []string{"test", "-count=1", "-json", "-timeout=30m", "-run", filter, editionsPackage}
					if !slices.Equal(commands[i].Args, want) {
						t.Fatalf("SQLite %v", commands[i])
					}
				}
			} else {
				if len(commands) != 9 {
					t.Fatal(commands)
				}
				for i, dir := range []string{"kernel", "contracts", "backend"} {
					for j, verb := range []string{"build", "list"} {
						c := commands[2*i+j]
						if c.Dir != dir || c.Args[0] != verb || !slices.Contains(c.Args, "-race") || !slices.Contains(c.Args, "./...") {
							t.Fatal(c)
						}
					}
					c := commands[6+i]
					base := "unit/" + dir
					if dir == "backend" {
						base = editionsPackage
					}
					if c.Dir != dir || c.Args[0] != "test" || !slices.Contains(c.Args, "-race") || slices.Contains(c.Args, "pure") || !slices.Contains(c.Args, base) || !slices.Contains(c.Args, base+"/external") {
						t.Fatal(c)
					}
				}
			}
			if err = os.WriteFile(filepath.Join(g.evidence, edition+"-release.json"), []byte("{}"), 0600); err != nil {
				t.Fatal(err)
			}
			if verifyRelease(g.evidence, edition) == nil {
				t.Fatal("empty host inventory passed")
			}
		})
	}
	if options("sqlite", false, "") != nil || options("mongo", false, "") == nil || options("sqlite", true, "") == nil || options("other", false, "") == nil {
		t.Fatal("edition prerequisites changed")
	}
}
