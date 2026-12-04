package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/tools/extcatalog/internal/scan"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/internal/validate"
)

var openAPIMethodOrder = []string{"get", "post", "put", "patch", "delete", "head", "options"}

func writeOpenAPI(w io.Writer, root string, input scan.Inputs, target scan.Target) error {
	doc, err := assembleOpenAPI(root, input, target)
	if err != nil {
		return err
	}
	_, err = io.WriteString(w, doc)
	return err
}

// assembleOpenAPI merges openapi-base.yaml with every selected route-contributing
// leaf's openapi.yaml fragment and enforces strict 1:1 route parity against extension.json.
func assembleOpenAPI(root string, input scan.Inputs, target scan.Target) (string, error) {
	region := scan.Region{Active: map[string]bool{"": true}}
	for _, condition := range input.Conditions {
		region.Active[condition] = target.Allows(condition)
	}
	plan, err := validate.PlanFor(input, region)
	if err != nil {
		return "", err
	}
	if plan.Diagnostic != "" {
		return "", fmt.Errorf("profile %q: %s", input.Profile.ID, plan.Diagnostic)
	}

	basePath := filepath.Join(root, "contracts", "transport", "openapi-base.yaml")
	baseBytes, err := os.ReadFile(basePath)
	if err != nil {
		return "", fmt.Errorf("read OpenAPI base skeleton %s: %w", basePath, err)
	}

	// Map each selected route-contributing leaf path to its declared route IDs.
	leafRoutes := map[string]map[string]bool{}
	leafOrder := []string{}
	seenLeaf := map[string]bool{}
	for _, leaf := range input.Leaves {
		if !region.Active[leaf.Build] {
			continue
		}
		for _, u := range leaf.Manifest.Units {
			if _, selected := plan.Units[u.ID]; !selected {
				continue
			}
			for _, contrib := range u.Contributes {
				if contrib.Slot != "transport.http.routes" {
					continue
				}
				if !seenLeaf[leaf.Path] {
					seenLeaf[leaf.Path] = true
					leafOrder = append(leafOrder, leaf.Path)
					leafRoutes[leaf.Path] = map[string]bool{}
				}
				for _, id := range contrib.IDs {
					leafRoutes[leaf.Path][strings.TrimSpace(id)] = true
				}
			}
		}
	}
	slices.Sort(leafOrder)

	merged := map[string]map[string]string{} // path -> method(lower) -> YAML block
	var parityErrors []string

	for _, leafRel := range leafOrder {
		fragPath := filepath.Join(root, filepath.FromSlash(leafRel), "openapi.yaml")
		raw, err := os.ReadFile(fragPath)
		if err != nil {
			return "", fmt.Errorf("leaf %s contributes HTTP routes but lacks openapi.yaml: %w", leafRel, err)
		}
		parsed, err := parseOpenAPIPaths(string(raw))
		if err != nil {
			return "", fmt.Errorf("leaf %s openapi.yaml: %w", leafRel, err)
		}
		declared := leafRoutes[leafRel]
		documented := map[string]bool{}
		for p, methods := range parsed {
			for m, block := range methods {
				key := strings.ToUpper(m) + " " + p
				documented[key] = true
				if !declared[key] {
					parityErrors = append(parityErrors, fmt.Sprintf("%s: openapi.yaml documents undeclared route %q", leafRel, key))
				}
				if merged[p] == nil {
					merged[p] = map[string]string{}
				}
				if _, dup := merged[p][m]; dup {
					parityErrors = append(parityErrors, fmt.Sprintf("%s: duplicate OpenAPI operation %q", leafRel, key))
				}
				merged[p][m] = block
			}
		}
		for key := range declared {
			if !documented[key] {
				parityErrors = append(parityErrors, fmt.Sprintf("%s: extension.json route %q missing from openapi.yaml", leafRel, key))
			}
		}
	}

	if len(parityErrors) > 0 {
		slices.Sort(parityErrors)
		return "", fmt.Errorf("OpenAPI route parity check failed (%d issues):\n  %s", len(parityErrors), strings.Join(parityErrors, "\n  "))
	}

	var b strings.Builder
	b.WriteString(strings.TrimRight(string(baseBytes), "\r\n"))
	b.WriteString("\npaths:\n")
	paths := make([]string, 0, len(merged))
	for p := range merged {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	for _, p := range paths {
		b.WriteString("  ")
		b.WriteString(p)
		b.WriteString(":\n")
		methods := merged[p]
		for _, m := range openAPIMethodOrder {
			block, ok := methods[m]
			if !ok {
				continue
			}
			b.WriteString(block)
		}
	}
	return b.String(), nil
}

// parseOpenAPIPaths parses the `paths:` mapping from a standard 2-space-indented OpenAPI YAML fragment.
func parseOpenAPIPaths(src string) (map[string]map[string]string, error) {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	out := map[string]map[string]string{}
	inPaths := false
	currentPath := ""
	currentMethod := ""
	var block strings.Builder

	flush := func() {
		if currentPath != "" && currentMethod != "" {
			if out[currentPath] == nil {
				out[currentPath] = map[string]string{}
			}
			out[currentPath][currentMethod] = block.String()
		}
		currentMethod = ""
		block.Reset()
	}

	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			if currentMethod != "" && trimmed != "" {
				block.WriteString(line)
				block.WriteByte('\n')
			}
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		if indent == 0 {
			flush()
			currentPath = ""
			inPaths = strings.TrimSpace(line) == "paths:"
			continue
		}
		if !inPaths {
			continue
		}
		if indent == 2 && strings.HasSuffix(trimmed, ":") {
			flush()
			p := strings.TrimSuffix(trimmed, ":")
			p = strings.Trim(p, `"'`)
			if !strings.HasPrefix(p, "/") {
				return nil, fmt.Errorf("line %d: path key %q must start with '/'", i+1, p)
			}
			currentPath = p
			continue
		}
		if indent == 4 && currentPath != "" && strings.HasSuffix(trimmed, ":") {
			m := strings.ToLower(strings.TrimSuffix(trimmed, ":"))
			if slices.Contains(openAPIMethodOrder, m) {
				flush()
				currentMethod = m
				block.WriteString(line)
				block.WriteByte('\n')
				continue
			}
		}
		if currentMethod != "" {
			block.WriteString(line)
			block.WriteByte('\n')
		}
	}
	flush()
	if len(out) == 0 {
		return nil, fmt.Errorf("no paths found under 'paths:'")
	}
	return out, nil
}
