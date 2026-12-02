package scan

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type Type struct {
	Code    string
	Imports map[string]string
}
type Function struct {
	Name            string
	Params, Results []Type
}
type Field struct {
	Name string
	Type Type
}
type Source struct {
	File, When, Package string
	Signatures          []string
	Functions           map[string]Function
	Records             map[string][]Field
	Names               []string
}

func Alias(importPath string) string {
	name := regexp.MustCompile("[^a-zA-Z0-9_]").ReplaceAllString(path.Base(importPath), "_")
	sum := sha256.Sum256([]byte(importPath))
	return fmt.Sprintf("p_%s_%x", name, sum[:4])
}

func formatNode(node any) string {
	var buf bytes.Buffer
	if err := format.Node(&buf, token.NewFileSet(), node); err != nil {
		panic(err)
	}
	return buf.String()
}

type Symbols struct {
	module, root string
	localNames   map[string]string
}

func (s Symbols) packageName(p string) string {
	if val, ok := s.localNames[p]; ok {
		return val
	}
	dir := ""
	if strings.HasPrefix(p, s.module+"/") {
		dir = filepath.Join(s.root, filepath.FromSlash(strings.TrimPrefix(p, s.module+"/")))
	}
	if dir != "" {
		entries, _ := os.ReadDir(dir)
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
				continue
			}
			f, e := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, entry.Name()), nil, parser.PackageClauseOnly)
			if e == nil {
				s.localNames[p] = f.Name.Name
				return f.Name.Name
			}
		}
	}
	name := path.Base(p)
	if n, e := strconv.Atoi(strings.TrimPrefix(name, "v")); strings.HasPrefix(name, "v") && n >= 2 && e == nil {
		name = path.Base(path.Dir(p))
	}
	return name
}

func reference(expr ast.Expr, leaf string, imports map[string]string) (Type, error) {
	copied, err := parser.ParseExpr(formatNode(expr))
	if err != nil {
		return Type{}, err
	}
	result := Type{Imports: map[string]string{}}
	add := func(p string) string { alias := Alias(p); result.Imports[alias] = p; return alias }
	var visit func(ast.Expr) error
	fields := func(list *ast.FieldList) error {
		if list != nil {
			for _, f := range list.List {
				if err := visit(f.Type); err != nil {
					return err
				}
			}
		}
		return nil
	}
	visit = func(node ast.Expr) error {
		switch n := node.(type) {
		case *ast.Ident:
			if types.Universe.Lookup(n.Name) == nil {
				n.Name = add(leaf) + "." + n.Name
			}
		case *ast.SelectorExpr:
			qualifier, ok := n.X.(*ast.Ident)
			if !ok {
				return fmt.Errorf("unsupported type selector %s", formatNode(n))
			}
			p, ok := imports[qualifier.Name]
			if !ok {
				return fmt.Errorf("cannot resolve type qualifier %s", qualifier.Name)
			}
			qualifier.Name = add(p)
		case *ast.StarExpr:
			return visit(n.X)
		case *ast.ArrayType:
			if n.Len != nil {
				switch v := n.Len.(type) {
				case *ast.BasicLit:
				case *ast.Ident:
					if err := visit(v); err != nil {
						return err
					}
				case *ast.SelectorExpr:
					if err := visit(v); err != nil {
						return err
					}
				default:
					return fmt.Errorf("use a named public array type for bound %s", formatNode(n.Len))
				}
			}
			return visit(n.Elt)
		case *ast.MapType:
			if e := visit(n.Key); e != nil {
				return e
			}
			return visit(n.Value)
		case *ast.ChanType:
			return visit(n.Value)
		case *ast.FuncType:
			if e := fields(n.Params); e != nil {
				return e
			}
			return fields(n.Results)
		case *ast.StructType:
			return fields(n.Fields)
		case *ast.InterfaceType:
			return fields(n.Methods)
		case *ast.IndexExpr:
			if e := visit(n.X); e != nil {
				return e
			}
			return visit(n.Index)
		case *ast.IndexListExpr:
			if e := visit(n.X); e != nil {
				return e
			}
			for _, x := range n.Indices {
				if e := visit(x); e != nil {
					return e
				}
			}
		case *ast.ParenExpr:
			return visit(n.X)
		case *ast.Ellipsis:
			return fmt.Errorf("variadic registration types do not have an explicit capability cardinality")
		default:
			return fmt.Errorf("unsupported registration type %T", node)
		}
		return nil
	}
	if err := visit(copied); err != nil {
		return Type{}, err
	}
	result.Code = formatNode(copied)
	return result, nil
}

func (s Symbols) source(file string, rel string, leaf string, wanted map[string]bool, platforms Platforms) (Source, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return Source{}, err
	}
	when, err := platforms.SourceCondition(filepath.Base(file), string(data))
	if err != nil {
		return Source{}, fmt.Errorf("%s: %w", rel, err)
	}
	tree, err := parser.ParseFile(token.NewFileSet(), file, data, parser.SkipObjectResolution)
	if err != nil {
		return Source{}, err
	}
	out := Source{File: rel, Package: tree.Name.Name, When: when, Functions: map[string]Function{}}
	imports := map[string]string{}
	for _, decl := range tree.Imports {
		p, e := strconv.Unquote(decl.Path.Value)
		if e != nil {
			return Source{}, e
		}
		name := s.packageName(p)
		if decl.Name != nil {
			name = decl.Name.Name
		}
		imports[name] = p
	}
	refs := func(list *ast.FieldList) ([]Type, error) {
		var values []Type
		if list == nil {
			return nil, nil
		}
		for _, f := range list.List {
			ref, e := reference(f.Type, leaf, imports)
			if e != nil {
				return nil, e
			}
			count := max(1, len(f.Names))
			for range count {
				values = append(values, ref)
			}
		}
		return values, nil
	}
	for _, decl := range tree.Decls {
		switch n := decl.(type) {
		case *ast.FuncDecl:
			if n.Recv == nil && n.Name.IsExported() {
				out.Names = append(out.Names, n.Name.Name)
			}
			if n.Name.IsExported() {
				n.Body = nil
				out.Signatures = append(out.Signatures, formatNode(n))
			}
			if wanted[n.Name.Name] && n.Recv == nil {
				if n.Type.TypeParams != nil {
					return Source{}, fmt.Errorf("%s: generic register symbol %s needs a concrete wrapper", rel, n.Name)
				}
				params, e := refs(n.Type.Params)
				if e != nil {
					return Source{}, fmt.Errorf("%s %s: %w", rel, n.Name, e)
				}
				results, e := refs(n.Type.Results)
				if e != nil {
					return Source{}, fmt.Errorf("%s %s: %w", rel, n.Name, e)
				}
				if _, ok := out.Functions[n.Name.Name]; ok {
					return Source{}, fmt.Errorf("%s: duplicate symbol %s", rel, n.Name)
				}
				out.Functions[n.Name.Name] = Function{n.Name.Name, params, results}
			}
		case *ast.GenDecl:
			if n.Tok == token.TYPE {
				for _, spec := range n.Specs {
					named := spec.(*ast.TypeSpec)
					if named.Name.IsExported() {
						out.Names = append(out.Names, named.Name.Name)
						// A named bundle can group the consumer's narrow ports.
						// Its field order follows the manifest's requires order.
						if fields, ok := named.Type.(*ast.StructType); ok && named.TypeParams == nil {
							var record []Field
							for _, f := range fields.Fields.List {
								for _, name := range f.Names {
									if name.IsExported() {
										t, e := reference(f.Type, leaf, imports)
										if e == nil {
											record = append(record, Field{name.Name, t})
										}
									}
								}
							}
							if len(record) > 0 {
								if out.Records == nil {
									out.Records = map[string][]Field{}
								}
								out.Records[Alias(leaf)+"."+named.Name.Name] = record
							}
						}
					}
					out.Signatures = append(out.Signatures, formatNode(spec))
				}
			}
			if n.Tok == token.VAR || n.Tok == token.CONST {
				for _, spec := range n.Specs {
					for _, name := range spec.(*ast.ValueSpec).Names {
						if name.IsExported() {
							out.Names = append(out.Names, name.Name)
						}
					}
				}
			}
		}
	}
	// Imported type names are part of a public signature. Body-only imports
	// need not perturb a catalogue when implementation details change.
	var used []string
	for name, p := range imports {
		for _, sig := range out.Signatures {
			if strings.Contains(sig, name+".") {
				used = append(used, name+"="+p)
				break
			}
		}
	}
	out.Signatures = append(out.Signatures, used...)
	sort.Strings(out.Signatures)
	sort.Strings(out.Names)
	return out, nil
}
