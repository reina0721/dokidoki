package arch_test

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/manifestfile"
	"go.yaml.in/yaml/v3"
)

// SyncContext provides preloaded repository root and discovered leaf manifests
// to all pluggable synchronization facets.
type SyncContext struct {
	BackendRoot string
	Leaves      []SyncLeaf
}

// SyncLeaf represents one discovered domain extension leaf and its declared routes.
type SyncLeaf struct {
	RelDir       string // e.g. "extensions/domains/community/blocking"
	Group        string // e.g. "community"
	Name         string // e.g. "blocking"
	AbsDir       string
	Manifest     spi.Manifest
	HTTPRoutes   []string
	StreamRoutes []string
}

// SyncFacet represents an orthogonal code-to-contract/documentation synchronization probe.
// New dimensions (such as dynamic config schemas, SPI provider docs, or generated client SDKs)
// extend synchronization coverage by registering a new SyncFacet without modifying existing skills.
type SyncFacet interface {
	Name() string
	Verify(ctx *SyncContext) []string
}

func registeredSyncFacets() []SyncFacet {
	return []SyncFacet{
		HTTPContractAndUsageFacet{},
		DomainCatalogTopologyFacet{},
		StorageAndControlPlaneFacet{},
	}
}

func loadSyncContext(backendRoot string) (*SyncContext, error) {
	matches, err := filepath.Glob(filepath.Join(backendRoot, "extensions", "domains", "*", "*", "extension.json"))
	if err != nil {
		return nil, err
	}
	slices.Sort(matches)
	ctx := &SyncContext{BackendRoot: backendRoot}
	for _, mPath := range matches {
		var ext manifestfile.ExtensionFile
		if err := manifestfile.Read(mPath, &ext); err != nil {
			return nil, fmt.Errorf("read %s: %w", mPath, err)
		}
		if ext.Build != "" {
			continue
		}
		absDir := filepath.Dir(mPath)
		relDir, err := filepath.Rel(backendRoot, absDir)
		if err != nil {
			return nil, err
		}
		relSlash := filepath.ToSlash(relDir)
		parts := strings.Split(relSlash, "/")
		var group, name string
		if len(parts) >= 4 {
			group, name = parts[2], parts[3]
		}
		var httpRoutes, streamRoutes []string
		for _, u := range ext.Manifest.Units {
			for _, c := range u.Contributes {
				switch c.Slot {
				case "transport.http.routes":
					for _, id := range c.IDs {
						if trimmed := strings.TrimSpace(id); trimmed != "" {
							httpRoutes = append(httpRoutes, trimmed)
						}
					}
				case "transport.stream.routes":
					for _, id := range c.IDs {
						if trimmed := strings.TrimSpace(id); trimmed != "" {
							streamRoutes = append(streamRoutes, trimmed)
						}
					}
				}
			}
		}
		slices.Sort(httpRoutes)
		slices.Sort(streamRoutes)
		ctx.Leaves = append(ctx.Leaves, SyncLeaf{
			RelDir:       relSlash,
			Group:        group,
			Name:         name,
			AbsDir:       absDir,
			Manifest:     ext.Manifest,
			HTTPRoutes:   slices.Compact(httpRoutes),
			StreamRoutes: slices.Compact(streamRoutes),
		})
	}
	return ctx, nil
}

func runAllSyncFacets(backendRoot string) ([]string, error) {
	ctx, err := loadSyncContext(backendRoot)
	if err != nil {
		return nil, err
	}
	var allIssues []string
	for _, facet := range registeredSyncFacets() {
		for _, issue := range facet.Verify(ctx) {
			allIssues = append(allIssues, fmt.Sprintf("[%s] %s", facet.Name(), issue))
		}
	}
	slices.Sort(allIssues)
	return allIssues, nil
}

// TestContextSyncFacets verifies all registered code-contract-documentation SyncFacets across the live repository.
func TestContextSyncFacets(t *testing.T) {
	root := projectRoot(t)
	issues, err := runAllSyncFacets(root)
	if err != nil {
		t.Fatalf("load sync context: %v", err)
	}
	for _, issue := range issues {
		t.Error(issue)
	}
}

// HTTPContractAndUsageFacet enforces semantic parity across Go HTTP transport AST,
// internal/locales/en.json, openapi.yaml, and colocated leaf README.md manuals.
type HTTPContractAndUsageFacet struct{}

func (HTTPContractAndUsageFacet) Name() string { return "http-contract-usage" }

var (
	routeLineTokenRe    = regexp.MustCompile(`\b(GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS)\s+(/[^\s` + "`" + `|)<>\]]*)`)
	semanticErrorCodeRe = regexp.MustCompile(`^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$`)
	docCodeSpanTokenRe  = regexp.MustCompile("`([a-z][a-z0-9_]*\\.[a-z][a-z0-9_]*)`")
)

var platformReservedErrorPrefixes = []string{
	"http.",
	"admission.",
	"auth.",
	"validation.",
}

func isPlatformErrorPrefix(code string) bool {
	for _, p := range platformReservedErrorPrefixes {
		if strings.HasPrefix(code, p) {
			return true
		}
	}
	return false
}

type leafASTFacts struct {
	permissions      map[string]bool
	hasBearerOnly    bool
	bearerOnlyRoutes map[string]bool // "METHOD /path" -> true
	errorCodes       map[string]string
	errorPrefixes    map[string]bool
	restJSONFields   map[string]string // fieldName -> "file:line (StructName)"
	streamJSONFields map[string]string
}

func (HTTPContractAndUsageFacet) Verify(ctx *SyncContext) []string {
	var issues []string
	for _, leaf := range ctx.Leaves {
		if len(leaf.HTTPRoutes) == 0 && len(leaf.StreamRoutes) == 0 {
			continue
		}
		issues = append(issues, verifyHTTPLeaf(leaf)...)
	}
	return issues
}

func verifyHTTPLeaf(leaf SyncLeaf) []string {
	var issues []string

	readmePath := filepath.Join(leaf.AbsDir, "README.md")
	readmeRaw, readmeErr := os.ReadFile(readmePath)
	if readmeErr != nil {
		issues = append(issues, fmt.Sprintf("%s: missing colocated HTTP usage manual README.md", leaf.RelDir))
	}
	readmeText := strings.ReplaceAll(string(readmeRaw), "\r\n", "\n")

	var oaRoot yaml.Node
	oaValid := false
	var oaRaw []byte
	if len(leaf.HTTPRoutes) > 0 {
		oaPath := filepath.Join(leaf.AbsDir, "openapi.yaml")
		var oaErr error
		oaRaw, oaErr = os.ReadFile(oaPath)
		if oaErr != nil {
			issues = append(issues, fmt.Sprintf("%s: missing openapi.yaml", leaf.RelDir))
		} else if err := yaml.Unmarshal(oaRaw, &oaRoot); err != nil {
			issues = append(issues, fmt.Sprintf("%s/openapi.yaml: invalid YAML: %v", leaf.RelDir, err))
		} else {
			oaValid = true
		}
	}

	facts, err := extractLeafHTTPFacts(leaf)
	if err != nil {
		issues = append(issues, fmt.Sprintf("%s: parse Go HTTP AST: %v", leaf.RelDir, err))
		return issues
	}

	// 1. Verify README.md sections, 1:1 route matrix, permissions, Bearer-Only notes, and error codes.
	if readmeErr == nil {
		sections := parseMarkdownH2Sections(readmeText)
		authSection, hasAuthSec := sections["接口与鉴权"]
		_, hasUsageSec := sections["能力详解与调用示例"]
		errSection, hasErrSec := sections["错误示范与排障"]
		for _, secName := range []string{"接口与鉴权", "能力详解与调用示例", "错误示范与排障"} {
			if _, ok := sections[secName]; !ok {
				issues = append(issues, fmt.Sprintf("%s/README.md: missing required H2 section '## %s'", leaf.RelDir, secName))
			}
		}
		_ = hasUsageSec

		if hasAuthSec {
			declaredAll := map[string]bool{}
			for _, r := range leaf.HTTPRoutes {
				declaredAll[r] = true
			}
			for _, r := range leaf.StreamRoutes {
				declaredAll[r] = true
			}
			documentedRoutes := map[string]bool{}
			for _, m := range routeLineTokenRe.FindAllStringSubmatch(authSection, -1) {
				routeKey := m[1] + " " + strings.TrimRight(m[2], ".,;:")
				documentedRoutes[routeKey] = true
			}
			for r := range declaredAll {
				if !documentedRoutes[r] {
					issues = append(issues, fmt.Sprintf("%s/README.md: '## 接口与鉴权' missing declared route %q", leaf.RelDir, r))
				}
			}
			for r := range documentedRoutes {
				if !declaredAll[r] {
					issues = append(issues, fmt.Sprintf("%s/README.md: '## 接口与鉴权' lists undeclared/stale route %q", leaf.RelDir, r))
				}
			}
		}

		for perm := range facts.permissions {
			if !strings.Contains(readmeText, perm) {
				issues = append(issues, fmt.Sprintf("%s/README.md: missing RBAC permission code %q used in Go handlers", leaf.RelDir, perm))
			}
		}
		if facts.hasBearerOnly && !strings.Contains(readmeText, "RequireBearerOnly") && !strings.Contains(readmeText, "Bearer-Only") {
			issues = append(issues, fmt.Sprintf("%s/README.md: leaf uses RequireBearerOnly in Go handlers but README.md does not document Bearer-Only isolation", leaf.RelDir))
		}

		// Cross-check error codes against internal/locales/en.json and README '## 错误示范与排障'.
		localeKeys := loadEnglishLocaleKeys(leaf.AbsDir)
		for code, pos := range facts.errorCodes {
			if len(localeKeys) > 0 && !localeKeys[code] {
				issues = append(issues, fmt.Sprintf("%s: HTTP error code %q (%s) missing from internal/locales/en.json", leaf.RelDir, code, pos))
			}
			if hasErrSec && !strings.Contains(errSection, code) {
				issues = append(issues, fmt.Sprintf("%s/README.md: '## 错误示范与排障' missing HTTP error code %q (%s)", leaf.RelDir, code, pos))
			}
		}
		if hasErrSec && len(facts.errorPrefixes) > 0 && len(localeKeys) > 0 {
			for _, m := range docCodeSpanTokenRe.FindAllStringSubmatch(errSection, -1) {
				tok := m[1]
				if isPlatformErrorPrefix(tok) || facts.permissions[tok] {
					continue
				}
				prefix, _, _ := strings.Cut(tok, ".")
				if facts.errorPrefixes[prefix] && !localeKeys[tok] && facts.errorCodes[tok] == "" {
					issues = append(issues, fmt.Sprintf("%s/README.md: '## 错误示范与排障' references stale/non-existent error code %q", leaf.RelDir, tok))
				}
			}
		}
	}

	// 2. Verify openapi.yaml operationId/summary completeness, Bearer-Only security accuracy, and DTO JSON field coverage.
	if oaValid && len( oaRoot.Content) > 0 {
		docMap := oaRoot.Content[0]
		oaProps := collectOpenAPIPropertyNames(docMap)

		for field, origin := range facts.restJSONFields {
			if !oaProps[field] {
				issues = append(issues, fmt.Sprintf("%s/openapi.yaml: missing wire DTO JSON property %q (defined at %s)", leaf.RelDir, field, origin))
			}
		}
		for field, origin := range facts.streamJSONFields {
			if !oaProps[field] && (readmeErr != nil || !strings.Contains(readmeText, field)) {
				issues = append(issues, fmt.Sprintf("%s: stream frame JSON field %q (defined at %s) missing from README.md and openapi.yaml", leaf.RelDir, field, origin))
			}
		}

		pathsNode := yamlMapLookup(docMap, "paths")
		if pathsNode != nil && pathsNode.Kind == yaml.MappingNode {
			for i := 0; i+1 < len(pathsNode.Content); i += 2 {
				p := pathsNode.Content[i].Value
				pItem := pathsNode.Content[i+1]
				if pItem.Kind != yaml.MappingNode {
					continue
				}
				for j := 0; j+1 < len(pItem.Content); j += 2 {
					method := strings.ToLower(pItem.Content[j].Value)
					if !isOpenAPIMethod(method) {
						continue
					}
					opNode := pItem.Content[j+1]
					routeKey := strings.ToUpper(method) + " " + p
					opID := yamlScalarLookup(opNode, "operationId")
					if strings.TrimSpace(opID) == "" {
						issues = append(issues, fmt.Sprintf("%s/openapi.yaml: %s missing required operationId", leaf.RelDir, routeKey))
					}
					summary := yamlScalarLookup(opNode, "summary")
					if strings.TrimSpace(summary) == "" {
						issues = append(issues, fmt.Sprintf("%s/openapi.yaml: %s missing required summary", leaf.RelDir, routeKey))
					}
					if facts.bearerOnlyRoutes[routeKey] {
						schemes := extractOperationSecuritySchemes(opNode)
						if !schemes["bearerAuth"] || schemes["sessionCookie"] {
							issues = append(issues, fmt.Sprintf("%s/openapi.yaml: RequireBearerOnly route %s must declare security bearerAuth exclusively (got %v)", leaf.RelDir, routeKey, slices.Sorted(maps.Keys(schemes))))
						}
					}
				}
			}
		}
	}

	return issues
}

// DomainCatalogTopologyFacet keeps backend/docs/specs/domain-catalog.md in 1:1 topological sync
// with all domain extension manifests and their colocated README.md / openapi.yaml entrypoints.
type DomainCatalogTopologyFacet struct{}

func (DomainCatalogTopologyFacet) Name() string { return "domain-topology" }

var catalogDomainPathRe = regexp.MustCompile(`\.\./\.\./extensions/domains/([a-z0-9-]+)/([a-z0-9-]+)/(extension\.json|README\.md|openapi\.yaml)`)

func (DomainCatalogTopologyFacet) Verify(ctx *SyncContext) []string {
	var issues []string
	catalogPath := filepath.Join(ctx.BackendRoot, "docs", "specs", "domain-catalog.md")
	raw, err := os.ReadFile(catalogPath)
	if err != nil {
		return []string{fmt.Sprintf("docs/specs/domain-catalog.md: %v", err)}
	}
	text := string(raw)

	liveByKey := map[string]SyncLeaf{}
	for _, leaf := range ctx.Leaves {
		key := leaf.Group + "/" + leaf.Name
		liveByKey[key] = leaf
		if !strings.Contains(text, "`"+leaf.Manifest.ID+"`") {
			issues = append(issues, fmt.Sprintf("docs/specs/domain-catalog.md: missing manifest ID %q for %s", leaf.Manifest.ID, leaf.RelDir))
		}
		if len(leaf.HTTPRoutes) > 0 || len(leaf.StreamRoutes) > 0 {
			wantReadmeLink := fmt.Sprintf("../../extensions/domains/%s/README.md", key)
			if !strings.Contains(text, wantReadmeLink) {
				issues = append(issues, fmt.Sprintf("docs/specs/domain-catalog.md: missing usage manual link %q for route-contributing leaf %s", wantReadmeLink, leaf.RelDir))
			}
		}
		if len(leaf.HTTPRoutes) > 0 {
			wantOALink := fmt.Sprintf("../../extensions/domains/%s/openapi.yaml", key)
			if !strings.Contains(text, wantOALink) {
				issues = append(issues, fmt.Sprintf("docs/specs/domain-catalog.md: missing OpenAPI link %q for HTTP leaf %s", wantOALink, leaf.RelDir))
			}
		}
	}

	for _, m := range catalogDomainPathRe.FindAllStringSubmatch(text, -1) {
		key := m[1] + "/" + m[2]
		if _, exists := liveByKey[key]; !exists {
			issues = append(issues, fmt.Sprintf("docs/specs/domain-catalog.md: references retired or non-existent domain leaf %q", "extensions/domains/"+key))
		}
	}
	return issues
}

// StorageAndControlPlaneFacet keeps Tier 0 storage topology, Quadrant-0 dynamic
// control-plane config keys, and active human docs/spigraph synchronized with the
// multi-store engine-neutral architecture, blocking any regression to retired
// single-database symbols.
type StorageAndControlPlaneFacet struct{}

func (StorageAndControlPlaneFacet) Name() string { return "storage-control-plane" }

var retiredStorageTokens = []string{
	"extensions/system/database",
	"system/database",
	"internal/dbconn",
	"system.database",
	"database.connection",
	"database.setup",
	"transaction.within",
	"extensions/system/docstore",
	"extensions/system/sqlstore",
	"system/docstore",
	"system/sqlstore",
	"internal/docconn",
	"internal/sqlconn",
	"system.docstore",
	"system.sqlstore",
	"docstore.connection",
	"docstore.setup",
	"docstore.transactions",
	"sqlstore.connection",
	"sqlstore.setup",
	"sqlstore.transactions",
}

func (StorageAndControlPlaneFacet) Verify(ctx *SyncContext) []string {
	var issues []string

	// 1. Verify every config key declared by system/{storage,controlconfig,datastore,eventbus}
	// is documented in docs/specs/configuration.md when those manifests are present.
	cfgDocPath := filepath.Join(ctx.BackendRoot, "docs", "specs", "configuration.md")
	cfgDocRaw, cfgDocErr := os.ReadFile(cfgDocPath)
	for _, relManifest := range []string{
		"extensions/system/storage/extension.json",
		"extensions/system/controlconfig/extension.json",
		"extensions/system/datastore/extension.json",
		"extensions/system/eventbus/extension.json",
	} {
		absManifest := filepath.Join(ctx.BackendRoot, filepath.FromSlash(relManifest))
		if _, statErr := os.Stat(absManifest); statErr != nil {
			continue
		}
		var ext manifestfile.ExtensionFile
		if err := manifestfile.Read(absManifest, &ext); err != nil {
			issues = append(issues, fmt.Sprintf("%s: read manifest: %v", relManifest, err))
			continue
		}
		if cfgDocErr != nil {
			issues = append(issues, fmt.Sprintf("docs/specs/configuration.md: missing configuration dictionary for %s", relManifest))
			continue
		}
		cfgText := string(cfgDocRaw)
		for _, u := range ext.Manifest.Units {
			for _, key := range u.Config {
				if !strings.Contains(cfgText, "`"+key+"`") {
					issues = append(issues, fmt.Sprintf("docs/specs/configuration.md: missing config key %q declared by %s", key, u.ID))
				}
			}
		}
	}

	// 2. When system/datastore exists, require the canonical persistence & dynamic topology
	// specification docs/specs/storage-and-datastore.md and its registration in docs/README.md.
	if _, err := os.Stat(filepath.Join(ctx.BackendRoot, "extensions", "system", "datastore", "extension.json")); err == nil {
		specPath := filepath.Join(ctx.BackendRoot, "docs", "specs", "storage-and-datastore.md")
		if _, sErr := os.Stat(specPath); sErr != nil {
			issues = append(issues, "docs/specs/storage-and-datastore.md: missing storage topology, engine-agnostic datastore, and dynamic control-plane specification")
		}
		if idxRaw, iErr := os.ReadFile(filepath.Join(ctx.BackendRoot, "docs", "README.md")); iErr == nil {
			if !strings.Contains(string(idxRaw), "specs/storage-and-datastore.md") {
				issues = append(issues, "docs/README.md: missing index link to specs/storage-and-datastore.md")
			}
		}
	}

	// 3. Verify active documentation and spigraph tooling contain zero retired
	// single-database or docstore/sqlstore namespace symbols.
	var scanTargets []string
	for _, pattern := range []string{
		"docs/README.md",
		"docs/architecture/*.md",
		"docs/specs/*.md",
		"docs/guides/*.md",
		"extensions/README.md",
		"extensions/domains/*/*/README.md",
		"tools/internal/spigraph/*.go",
	} {
		matches, _ := filepath.Glob(filepath.Join(ctx.BackendRoot, filepath.FromSlash(pattern)))
		scanTargets = append(scanTargets, matches...)
	}
	slices.Sort(scanTargets)
	for _, abs := range scanTargets {
		raw, err := os.ReadFile(abs)
		if err != nil {
			continue
		}
		text := string(raw)
		rel, _ := filepath.Rel(ctx.BackendRoot, abs)
		relSlash := filepath.ToSlash(rel)
		for _, tok := range retiredStorageTokens {
			if strings.Contains(text, tok) {
				issues = append(issues, fmt.Sprintf("%s: contains retired single-DB symbol %q; migrate to storage.*/datastore.*", relSlash, tok))
			}
		}
	}
	return issues
}

func extractLeafHTTPFacts(leaf SyncLeaf) (leafASTFacts, error) {
	facts := leafASTFacts{
		permissions:      map[string]bool{},
		bearerOnlyRoutes: map[string]bool{},
		errorCodes:       map[string]string{},
		errorPrefixes:    map[string]bool{},
		restJSONFields:   map[string]string{},
		streamJSONFields: map[string]string{},
	}

	// Discover catalog namespace prefix from internal/locales/embed.go if present.
	embedPath := filepath.Join(leaf.AbsDir, "internal", "locales", "embed.go")
	if raw, err := os.ReadFile(embedPath); err == nil {
		fset := token.NewFileSet()
		if f, pErr := parser.ParseFile(fset, embedPath, raw, 0); pErr == nil {
			ast.Inspect(f, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok || len(call.Args) == 0 {
					return true
				}
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "LazyCatalog" {
					if lit, ok := call.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
						if ns, uErr := strconv.Unquote(lit.Value); uErr == nil && ns != "" {
							facts.errorPrefixes[ns] = true
						}
					}
				}
				return true
			})
		}
	}

	var httpGoFiles []string
	err := filepath.WalkDir(leaf.AbsDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if d.Name() == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".go") || strings.HasSuffix(d.Name(), "_test.go") {
			return nil
		}
		rel, _ := filepath.Rel(leaf.AbsDir, p)
		relSlash := filepath.ToSlash(rel)
		if !strings.Contains(relSlash, "/") ||
			strings.HasPrefix(relSlash, "internal/http/") ||
			strings.HasPrefix(relSlash, "internal/httpapi/") ||
			strings.HasPrefix(relSlash, "internal/transport/") {
			httpGoFiles = append(httpGoFiles, p)
		}
		return nil
	})
	if err != nil {
		return facts, err
	}

	fset := token.NewFileSet()
	type parsedFile struct {
		path    string
		relPath string
		astFile *ast.File
	}
	var parsed []parsedFile
	constStrings := map[string]string{}

	for _, p := range httpGoFiles {
		f, pErr := parser.ParseFile(fset, p, nil, 0)
		if pErr != nil {
			return facts, pErr
		}
		rel, _ := filepath.Rel(leaf.AbsDir, p)
		parsed = append(parsed, parsedFile{
			path:    p,
			relPath: filepath.ToSlash(rel),
			astFile: f,
		})
		for _, decl := range f.Decls {
			gd, ok := decl.(*ast.GenDecl)
			if !ok || gd.Tok != token.CONST {
				continue
			}
			for _, spec := range gd.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for idx, ident := range vs.Names {
					if idx < len(vs.Values) {
						if lit, ok := vs.Values[idx].(*ast.BasicLit); ok && lit.Kind == token.STRING {
							if val, uErr := strconv.Unquote(lit.Value); uErr == nil {
								constStrings[ident.Name] = val
							}
						}
					}
				}
			}
		}
	}

	resolveStr := func(expr ast.Expr) (string, bool) {
		switch e := expr.(type) {
		case *ast.BasicLit:
			if e.Kind == token.STRING {
				if val, err := strconv.Unquote(e.Value); err == nil {
					return val, true
				}
			}
		case *ast.Ident:
			if val, ok := constStrings[e.Name]; ok {
				return val, true
			}
		case *ast.SelectorExpr:
			if id, ok := e.X.(*ast.Ident); ok && id.Name == "http" {
				switch e.Sel.Name {
				case "MethodGet":
					return "GET", true
				case "MethodPost":
					return "POST", true
				case "MethodPut":
					return "PUT", true
				case "MethodPatch":
					return "PATCH", true
				case "MethodDelete":
					return "DELETE", true
				case "MethodHead":
					return "HEAD", true
				case "MethodOptions":
					return "OPTIONS", true
				}
			}
		}
		return "", false
	}

	for _, pf := range parsed {
		isHTTPSubpkg := strings.HasPrefix(pf.relPath, "internal/http/") ||
			strings.HasPrefix(pf.relPath, "internal/httpapi/") ||
			strings.HasPrefix(pf.relPath, "internal/transport/")
		isStreamFile := filepath.Base(pf.relPath) == "stream.go"

		// Extract named HTTP wire DTO JSON fields.
		if isHTTPSubpkg {
			for _, decl := range pf.astFile.Decls {
				gd, ok := decl.(*ast.GenDecl)
				if !ok || gd.Tok != token.TYPE {
					continue
				}
				for _, spec := range gd.Specs {
					ts, ok := spec.(*ast.TypeSpec)
					if !ok {
						continue
					}
					st, ok := ts.Type.(*ast.StructType)
					if !ok || st.Fields == nil || isNonHTTPInternalStructName(ts.Name.Name) {
						continue
					}
					for _, field := range st.Fields.List {
						if field.Tag == nil {
							continue
						}
						rawTag, uErr := strconv.Unquote(field.Tag.Value)
						if uErr != nil {
							continue
						}
						jsonTag := reflect.StructTag(rawTag).Get("json")
						if jsonTag == "" || jsonTag == "-" {
							continue
						}
						name, _, _ := strings.Cut(jsonTag, ",")
						name = strings.TrimSpace(name)
						if name == "" || name == "-" {
							continue
						}
						loc := fmt.Sprintf("%s:%d (%s)", pf.relPath, fset.Position(field.Pos()).Line, ts.Name.Name)
						if isStreamFile {
							if _, exists := facts.streamJSONFields[name]; !exists {
								facts.streamJSONFields[name] = loc
							}
						} else {
							if _, exists := facts.restJSONFields[name]; !exists {
								facts.restJSONFields[name] = loc
							}
						}
					}
				}
			}
		}

		// Extract permissions, RequireBearerOnly routes, and HTTP error codes.
		ast.Inspect(pf.astFile, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.CallExpr:
				sel, ok := node.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				fnName := sel.Sel.Name
				switch {
				case fnName == "RequirePermission" && len(node.Args) >= 1:
					if perm, ok := resolveStr(node.Args[0]); ok && perm != "" {
						facts.permissions[perm] = true
					}
				case fnName == "RequireBearerOnly" && len(node.Args) >= 1:
					facts.hasBearerOnly = true
					if perm, ok := resolveStr(node.Args[0]); ok && perm != "" {
						facts.permissions[perm] = true
					}
				case isErrorWriteFuncName(fnName):
					for _, arg := range node.Args {
						if s, ok := resolveStr(arg); ok && semanticErrorCodeRe.MatchString(s) && !isPlatformErrorPrefix(s) {
							recordErrorCode(&facts, s, fmt.Sprintf("%s:%d", pf.relPath, fset.Position(arg.Pos()).Line))
						}
					}
				}
			case *ast.CompositeLit:
				var routeMethod, routePath, routePerm string
				routeIsBearerOnly := false
				var errBodyCode string
				var errBodyPos token.Pos
				for _, elt := range node.Elts {
					kv, ok := elt.(*ast.KeyValueExpr)
					if !ok {
						continue
					}
					keyID, ok := kv.Key.(*ast.Ident)
					if !ok {
						continue
					}
					switch keyID.Name {
					case "Method":
						routeMethod, _ = resolveStr(kv.Value)
					case "Path":
						routePath, _ = resolveStr(kv.Value)
					case "Permission":
						if p, ok := resolveStr(kv.Value); ok && p != "" {
							routePerm = p
							facts.permissions[p] = true
						}
					case "Handle":
						if callContainsMethod(kv.Value, "RequireBearerOnly") {
							routeIsBearerOnly = true
						}
					case "Code":
						if c, ok := resolveStr(kv.Value); ok && semanticErrorCodeRe.MatchString(c) && !isPlatformErrorPrefix(c) {
							errBodyCode = c
							errBodyPos = kv.Value.Pos()
						}
					}
				}
				_ = routePerm
				if routeIsBearerOnly && routeMethod != "" && strings.HasPrefix(routePath, "/") {
					facts.bearerOnlyRoutes[routeMethod+" "+routePath] = true
				}
				if errBodyCode != "" && isErrorStructTypeExpr(node.Type) {
					recordErrorCode(&facts, errBodyCode, fmt.Sprintf("%s:%d", pf.relPath, fset.Position(errBodyPos).Line))
				}
			}
			return true
		})
	}

	return facts, nil
}

func isNonHTTPInternalStructName(name string) bool {
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, "cursor"):
		return true
	case strings.Contains(lower, "job") && strings.HasSuffix(lower, "payload"):
		return true
	case strings.HasSuffix(lower, "frame"):
		return true
	default:
		return false
	}
}

func isErrorWriteFuncName(fn string) bool {
	lower := strings.ToLower(fn)
	return fn == "WriteError" ||
		fn == "WriteRetryAfterError" ||
		strings.HasPrefix(lower, "writeerr") ||
		(strings.HasPrefix(lower, "write") && strings.HasSuffix(lower, "error"))
}

func isErrorStructTypeExpr(expr ast.Expr) bool {
	switch t := expr.(type) {
	case *ast.Ident:
		return t.Name == "ErrorBody" || t.Name == "FieldError" || t.Name == "ErrorSpec"
	case *ast.SelectorExpr:
		return t.Sel.Name == "ErrorBody" || t.Sel.Name == "FieldError" || t.Sel.Name == "ErrorSpec"
	default:
		return false
	}
}

func callContainsMethod(expr ast.Expr, want string) bool {
	found := false
	ast.Inspect(expr, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == want {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

func recordErrorCode(facts *leafASTFacts, code, loc string) {
	if _, exists := facts.errorCodes[code]; !exists {
		facts.errorCodes[code] = loc
	}
	prefix, _, _ := strings.Cut(code, ".")
	if prefix != "" {
		facts.errorPrefixes[prefix] = true
	}
}

func loadEnglishLocaleKeys(absLeafDir string) map[string]bool {
	enPath := filepath.Join(absLeafDir, "internal", "locales", "en.json")
	raw, err := os.ReadFile(enPath)
	if err != nil {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil
	}
	out := make(map[string]bool, len(m))
	for k := range m {
		out[k] = true
	}
	return out
}

func parseMarkdownH2Sections(text string) map[string]string {
	sections := map[string]string{}
	lines := strings.Split(text, "\n")
	curHeading := ""
	var buf []string
	inFence := false
	fenceMarker := ""

	flush := func() {
		if curHeading != "" {
			sections[curHeading] = strings.Join(buf, "\n")
		}
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			ch := trimmed[0]
			n := 0
			for n < len(trimmed) && trimmed[n] == ch {
				n++
			}
			marker := trimmed[:n]
			if !inFence {
				inFence = true
				fenceMarker = marker
			} else if strings.HasPrefix(trimmed, fenceMarker) && strings.TrimSpace(trimmed[len(fenceMarker):]) == "" {
				inFence = false
				fenceMarker = ""
			}
		}
		if !inFence && strings.HasPrefix(line, "## ") {
			flush()
			curHeading = strings.TrimSpace(strings.TrimPrefix(line, "## "))
			buf = nil
			continue
		}
		if curHeading != "" {
			buf = append(buf, line)
		}
	}
	flush()
	return sections
}

func isOpenAPIMethod(m string) bool {
	switch m {
	case "get", "post", "put", "patch", "delete", "head", "options":
		return true
	default:
		return false
	}
}

func yamlMapLookup(m *yaml.Node, key string) *yaml.Node {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

func yamlScalarLookup(m *yaml.Node, key string) string {
	v := yamlMapLookup(m, key)
	if v != nil && v.Kind == yaml.ScalarNode {
		return v.Value
	}
	return ""
}

func extractOperationSecuritySchemes(opNode *yaml.Node) map[string]bool {
	out := map[string]bool{}
	sec := yamlMapLookup(opNode, "security")
	if sec == nil || sec.Kind != yaml.SequenceNode {
		return out
	}
	for _, elem := range sec.Content {
		if elem.Kind != yaml.MappingNode {
			continue
		}
		for i := 0; i+1 < len(elem.Content); i += 2 {
			out[elem.Content[i].Value] = true
		}
	}
	return out
}

func collectOpenAPIPropertyNames(root *yaml.Node) map[string]bool {
	props := map[string]bool{}
	var walk func(n *yaml.Node)
	walk = func(n *yaml.Node) {
		if n == nil {
			return
		}
		if n.Kind == yaml.MappingNode {
			for i := 0; i+1 < len(n.Content); i += 2 {
				k, v := n.Content[i], n.Content[i+1]
				if k.Value == "properties" && v.Kind == yaml.MappingNode {
					for j := 0; j+1 < len(v.Content); j += 2 {
						props[v.Content[j].Value] = true
						walk(v.Content[j+1])
					}
					continue
				}
				walk(v)
			}
			return
		}
		for _, child := range n.Content {
			walk(child)
		}
	}
	walk(root)
	return props
}

// TestContextSyncFacetsDetectDriftViolations is the negative-control suite verifying that
// every SyncFacet deterministically catches micro-drift, stale residues, and topology omissions.
func TestContextSyncFacetsDetectDriftViolations(t *testing.T) {
	writeFixture := func(t *testing.T, mutate func(root string)) []string {
		t.Helper()
		root := t.TempDir()
		mustWrite := func(rel, content string) {
			t.Helper()
			full := filepath.Join(root, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte(content), 0644); err != nil {
				t.Fatal(err)
			}
		}

		mustWrite("extensions/domains/site/vault/extension.json", `{
  "format": 2,
  "id": "domains.vault",
  "version": "1.0.0",
  "spi": {"major": 1, "minMinor": 0, "maxMinor": 0},
  "units": [{
    "id": "domains.vault.http",
    "register": "Register",
    "contributes": [{
      "slot": "transport.http.routes",
      "major": 1,
      "ids": ["POST /api/v1/admin/vault/keys"],
      "to": "in.Routes"
    }]
  }]
}`)
		mustWrite("extensions/domains/site/vault/internal/locales/embed.go", `package locales
import "embed"
import "github.com/reina0721/dokidoki/backend/contracts/expression"
var files embed.FS
var catalog = expression.LazyCatalog("vault", files)
`)
		mustWrite("extensions/domains/site/vault/internal/locales/en.json", `{
  "vault.invalid_name": "Invalid key name.",
  "vault.already_exists": "Key already exists."
}`)
		mustWrite("extensions/domains/site/vault/internal/http/handler.go", `package httpapi

import (
	"net/http"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

const PermVaultWrite = "admin.vault.write"

type createKeyRequest struct {
	KeyName string `+"`"+`json:"keyName"`+"`"+`
}

type keyView struct {
	KeyID   string `+"`"+`json:"keyId"`+"`"+`
	KeyName string `+"`"+`json:"keyName"`+"`"+`
}

type Guard interface {
	RequireBearerOnly(string, http.HandlerFunc) http.HandlerFunc
}

type Handlers struct {
	Guard Guard
	Resp  transport.Responder
}

func (h Handlers) Register(routes transport.Routes) error {
	return routes.AddRoute(transport.Route{
		Method:     http.MethodPost,
		Path:       "/api/v1/admin/vault/keys",
		Permission: PermVaultWrite,
		Handle:     h.Guard.RequireBearerOnly(PermVaultWrite, h.create),
	})
}

func (h Handlers) writeErr(w http.ResponseWriter, r *http.Request, status int, code string) {}

func (h Handlers) create(w http.ResponseWriter, r *http.Request) {
	h.writeErr(w, r, 422, "vault.invalid_name")
	h.writeErr(w, r, 409, "vault.already_exists")
}
`)
		mustWrite("extensions/domains/site/vault/openapi.yaml", `paths:
  /api/v1/admin/vault/keys:
    post:
      operationId: createVaultKey
      summary: Create a managed vault key
      security:
        - bearerAuth: []
      requestBody:
        required: true
        content:
          application/json:
            schema:
              type: object
              required: [keyName]
              properties:
                keyName:
                  type: string
      responses:
        "201":
          description: Created key
          content:
            application/json:
              schema:
                type: object
                required: [data]
                properties:
                  data:
                    type: object
                    properties:
                      keyId:
                        type: string
                      keyName:
                        type: string
`)
		mustWrite("extensions/domains/site/vault/README.md", `# 密钥库管理（`+"`"+`domains.vault`+"`"+`）

[OpenAPI 契约](openapi.yaml)

管理受控密钥项，所有写操作走 `+"`"+`Bearer-Only`+"`"+` 隔离通道。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `+"`"+`POST /api/v1/admin/vault/keys`+"`"+` | `+"`"+`RequireBearerOnly`+"`"+` + `+"`"+`admin.vault.write`+"`"+` | 非幂等 | 创建密钥项 |

## 能力详解与调用示例

通过 Bearer 会话创建密钥。

## 错误示范与排障

| 错误码 | HTTP 状态码 | 触发条件 |
|---|---|---|
| `+"`"+`vault.invalid_name`+"`"+` | `+"`"+`422`+"`"+` | 名称不合法 |
| `+"`"+`vault.already_exists`+"`"+` | `+"`"+`409`+"`"+` | 名称已存在 |
`)
		mustWrite("docs/specs/domain-catalog.md", `# 六大业务域目录

| 扩展叶 | 职责 | 能力 | 契约与文档 |
|---|---|---|---|
| [site/vault](../../extensions/domains/site/vault/extension.json) (`+"`"+`domains.vault`+"`"+`) | 密钥库 | — | [使用说明](../../extensions/domains/site/vault/README.md) · [openapi.yaml](../../extensions/domains/site/vault/openapi.yaml) |
`)

		if mutate != nil {
			mutate(root)
		}
		issues, err := runAllSyncFacets(root)
		if err != nil {
			t.Fatalf("runAllSyncFacets: %v", err)
		}
		return issues
	}

	t.Run("clean baseline passes with zero issues", func(t *testing.T) {
		if issues := writeFixture(t, nil); len(issues) != 0 {
			t.Fatalf("expected 0 issues on clean fixture, got:\n%s", strings.Join(issues, "\n"))
		}
	})

	t.Run("detects undocumented new DTO JSON field in Go handler", func(t *testing.T) {
		issues := writeFixture(t, func(root string) {
			p := filepath.Join(root, "extensions/domains/site/vault/internal/http/handler.go")
			raw, _ := os.ReadFile(p)
			updated := strings.Replace(string(raw), "KeyName string `json:\"keyName\"`", "KeyName string `json:\"keyName\"`\n\tRotationDays int `json:\"rotationDays\"`", 1)
			_ = os.WriteFile(p, []byte(updated), 0644)
		})
		if !slices.ContainsFunc(issues, func(s string) bool { return strings.Contains(s, `missing wire DTO JSON property "rotationDays"`) }) {
			t.Fatalf("expected missing rotationDays DTO field error, got: %v", issues)
		}
	})

	t.Run("detects undocumented new error code and stale retired error code in README", func(t *testing.T) {
		issues := writeFixture(t, func(root string) {
			p := filepath.Join(root, "extensions/domains/site/vault/README.md")
			raw, _ := os.ReadFile(p)
			updated := strings.Replace(string(raw), "`vault.already_exists`", "`vault.retired_legacy_error`", 1)
			_ = os.WriteFile(p, []byte(updated), 0644)
		})
		if !slices.ContainsFunc(issues, func(s string) bool { return strings.Contains(s, `missing HTTP error code "vault.already_exists"`) }) {
			t.Fatalf("expected missing vault.already_exists error, got: %v", issues)
		}
		if !slices.ContainsFunc(issues, func(s string) bool { return strings.Contains(s, `stale/non-existent error code "vault.retired_legacy_error"`) }) {
			t.Fatalf("expected stale vault.retired_legacy_error error, got: %v", issues)
		}
	})

	t.Run("detects stale route in README and RequireBearerOnly misconfigured with sessionCookie", func(t *testing.T) {
		issues := writeFixture(t, func(root string) {
			rp := filepath.Join(root, "extensions/domains/site/vault/README.md")
			rRaw, _ := os.ReadFile(rp)
			_ = os.WriteFile(rp, append(rRaw, []byte("\n")...), 0644)
			rUpdated := strings.Replace(string(rRaw), "| `POST /api/v1/admin/vault/keys` |", "| `DELETE /api/v1/admin/vault/old` | `RequireBearerOnly` | x | y |\n| `POST /api/v1/admin/vault/keys` |", 1)
			_ = os.WriteFile(rp, []byte(rUpdated), 0644)

			op := filepath.Join(root, "extensions/domains/site/vault/openapi.yaml")
			oRaw, _ := os.ReadFile(op)
			oUpdated := strings.Replace(string(oRaw), "- bearerAuth: []", "- sessionCookie: []\n        - bearerAuth: []", 1)
			_ = os.WriteFile(op, []byte(oUpdated), 0644)
		})
		if !slices.ContainsFunc(issues, func(s string) bool { return strings.Contains(s, `undeclared/stale route "DELETE /api/v1/admin/vault/old"`) }) {
			t.Fatalf("expected stale route error, got: %v", issues)
		}
		if !slices.ContainsFunc(issues, func(s string) bool { return strings.Contains(s, `RequireBearerOnly route POST /api/v1/admin/vault/keys must declare security bearerAuth exclusively`) }) {
			t.Fatalf("expected RequireBearerOnly security error, got: %v", issues)
		}
	})

	t.Run("detects domain-catalog topology omission on newly added leaf", func(t *testing.T) {
		issues := writeFixture(t, func(root string) {
			cp := filepath.Join(root, "docs/specs/domain-catalog.md")
			_ = os.WriteFile(cp, []byte("# 六大业务域目录\n"), 0644)
		})
		if !slices.ContainsFunc(issues, func(s string) bool { return strings.Contains(s, `[domain-topology]`) && strings.Contains(s, `domains.vault`) }) {
			t.Fatalf("expected domain-topology missing leaf error, got: %v", issues)
		}
	})

	t.Run("detects missing storage config key and retired single-DB symbol drift", func(t *testing.T) {
		issues := writeFixture(t, func(root string) {
			write := func(rel, content string) {
				full := filepath.Join(root, filepath.FromSlash(rel))
				_ = os.MkdirAll(filepath.Dir(full), 0755)
				_ = os.WriteFile(full, []byte(content), 0644)
			}
			write("extensions/system/storage/extension.json", `{
  "format": 2,
  "id": "system.storage",
  "version": "1.0.0",
  "spi": {"major": 1, "minMinor": 0, "maxMinor": 0},
  "units": [{"id": "system.storage.router", "register": "Register", "config": ["CLUSTER_MODE", "STORAGE_TOPOLOGY_JSON"]}]
}`)
			write("docs/specs/configuration.md", "# 配置\n仅记录 `CLUSTER_MODE`。\n")
			write("docs/architecture/data-and-integrations.md", "# 数据\n旧链接 extensions/system/database 与 docstore.setup 残留。\n")
		})
		if !slices.ContainsFunc(issues, func(s string) bool {
			return strings.Contains(s, `[storage-control-plane]`) && strings.Contains(s, `STORAGE_TOPOLOGY_JSON`)
		}) {
			t.Fatalf("expected missing STORAGE_TOPOLOGY_JSON error, got: %v", issues)
		}
		if !slices.ContainsFunc(issues, func(s string) bool {
			return strings.Contains(s, `[storage-control-plane]`) && strings.Contains(s, `extensions/system/database`)
		}) {
			t.Fatalf("expected retired extensions/system/database error, got: %v", issues)
		}
		if !slices.ContainsFunc(issues, func(s string) bool {
			return strings.Contains(s, `[storage-control-plane]`) && strings.Contains(s, `docstore.setup`)
		}) {
			t.Fatalf("expected retired docstore.setup error, got: %v", issues)
		}
	})
}
