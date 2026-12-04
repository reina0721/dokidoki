package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

type event struct {
	Action  string
	Package string
	Test    string  `json:",omitempty"`
	Elapsed float64 `json:",omitempty"`
}

type testID struct{ pkg, test string }

type audit struct {
	passed   map[testID]bool
	tests    int
	packages int
}

func verify(input io.Reader, output io.Writer) error {
	a := audit{}
	return errors.Join(a.read(input, output, io.Discard), a.complete())
}

func (a *audit) read(input io.Reader, results, diagnostics io.Writer) error {
	if a.passed == nil {
		a.passed = make(map[testID]bool)
	}
	decoder, encoder := json.NewDecoder(input), json.NewEncoder(results)
	active := map[testID]bool{}
	var failures []error
	for {
		var ev struct {
			event
			Output     string
			ImportPath string
		}
		err := decoder.Decode(&ev)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("invalid Go test event: %w", err)
		}
		key := testID{ev.Package, ev.Test}
		switch ev.Action {
		case "output", "build-output":
			owner := ev.Package
			if owner == "" {
				owner = ev.ImportPath
			}
			if _, err = fmt.Fprintf(diagnostics, "[%s] %s", owner, ev.Output); err != nil {
				return err
			}
		case "build-fail":
			ev.Package = ev.ImportPath
			if err = encoder.Encode(ev.event); err != nil {
				return err
			}
			failures = append(failures, fmt.Errorf("build-fail %s", ev.ImportPath))
		case "start", "run":
			if active[key] || a.passed[key] {
				failures = append(failures, fmt.Errorf("duplicate start %s %s", key.pkg, key.test))
			}
			active[key] = true
		case "pass", "fail", "skip":
			if !active[key] {
				failures = append(failures, fmt.Errorf("result without start %s %s", key.pkg, key.test))
			}
			delete(active, key)
			if ev.Test == "" {
				a.packages++
			} else {
				a.tests++
			}
			if err = encoder.Encode(ev.event); err != nil {
				return err
			}
			if ev.Action == "pass" {
				a.passed[key] = true
			} else {
				failures = append(failures, fmt.Errorf("%s %s %s", ev.Action, key.pkg, key.test))
			}
		}
	}
	for key := range active {
		failures = append(failures, fmt.Errorf("unfinished %s %s", key.pkg, key.test))
	}
	return errors.Join(failures...)
}

func (a *audit) complete() error {
	if a.packages == 0 || a.tests == 0 {
		return fmt.Errorf("incomplete test run: %d package and %d test results", a.packages, a.tests)
	}
	return nil
}

func (a *audit) require(ids []testID) error {
	for _, id := range ids {
		if !a.passed[id] {
			return fmt.Errorf("missing passing result for %s %s", id.pkg, id.test)
		}
	}
	return nil
}
