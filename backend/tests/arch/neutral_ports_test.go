package arch_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/constant"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

type portIssue struct{ Owner, File, Symbol, Rule, Evidence string }

func (v portIssue) String() string {
	return fmt.Sprintf("%s: owner=%s symbol=%s rule=%s dependency=%s; bind a neutral operation here and keep native details in the owning driver/adapter", v.File, v.Owner, v.Symbol, v.Rule, v.Evidence)
}

type portIssues map[portIssue]bool

func (s portIssues) add(owner, file, symbol, rule, detail string) {
	s[portIssue{owner, file, symbol, rule, detail}] = true
}

func vendorSDK(p string) bool {
	for _, prefix := range []string{"net/smtp", "modernc.org/sqlite", "github.com/mattn/go-sqlite3", "go.mongodb.org/mongo-driver", "database/sql", "github.com/jackc/pgx", "github.com/go-sql-driver/mysql", "github.com/aws/aws-sdk-go", "github.com/aws/aws-sdk-go-v2", "github.com/cloudflare/cloudflare-go", "github.com/elastic/elastic-transport-go", "github.com/elastic/go-elasticsearch", "github.com/wneessen/go-mail"} {
		if under(p, prefix) {
			return true
		}
	}
	return false
}

// Follow local aliases, embedded interfaces, fields, signatures, tuples and generic
// arguments. Standard containers are transparent, while unrelated SDK internals
// do not become part of a public method merely through their implementation.
func nativeTypes(t types.Type) []string {
	seen := map[types.Type]bool{}
	native := map[string]bool{}
	var walk func(types.Type)
	walk = func(t types.Type) {
		if t == nil || seen[t] {
			return
		}
		seen[t] = true
		switch v := t.(type) {
		case *types.Alias:
			walk(types.Unalias(v))
		case *types.Named:
			obj := v.Obj()
			if pkg := obj.Pkg(); pkg != nil {
				if vendorSDK(pkg.Path()) {
					native[pkg.Path()+"."+obj.Name()] = true
					return
				}
				for arg := range v.TypeArgs().Types() {
					walk(arg)
				}
				if !under(pkg.Path(), product) {
					return
				}
			}
			walk(v.Underlying())
			for i := range v.NumMethods() {
				method := v.Method(i)
				if method.Exported() {
					walk(method.Type())
				}
			}
		case *types.Pointer:
			walk(v.Elem())
		case *types.Array:
			walk(v.Elem())
		case *types.Slice:
			walk(v.Elem())
		case *types.Chan:
			walk(v.Elem())
		case *types.Map:
			walk(v.Key())
			walk(v.Elem())
		case *types.Signature:
			walk(v.Params())
			walk(v.Results())
			for p := range v.TypeParams().TypeParams() {
				walk(p.Constraint())
			}
		case *types.Struct:
			for i := range v.NumFields() {
				walk(v.Field(i).Type())
			}
		case *types.Tuple:
			for i := range v.Len() {
				walk(v.At(i).Type())
			}
		case *types.Interface:
			for m := range v.Methods() {
				walk(m.Type())
			}
			for i := range v.NumEmbeddeds() {
				walk(v.EmbeddedType(i))
			}
		case *types.TypeParam:
			walk(v.Constraint())
		case *types.Union:
			for i := range v.Len() {
				walk(v.Term(i).Type())
			}
		}
	}
	walk(t)
	return slices.Sorted(maps.Keys(native))
}

var boundaryWords = regexp.MustCompile(`[A-Z]+|[A-Z]?[a-z]+|[0-9]+`)

// Detect engine/product names at identifier, configuration and path boundaries.
// Prefixes like "draws" do not acquire an AWS attribution.
func supplier(name string) string {
	if strings.Contains(strings.ToUpper(name), "CF_IMAGES") || strings.Contains(strings.ToUpper(name), "CF_STREAM") {
		return "cloudflare"
	}
	name = splitCapitalRuns.ReplaceAllString(name, "$1 $2")
	for _, chunk := range strings.FieldsFunc(name, func(r rune) bool { return !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9') }) {
		lower := strings.ToLower(chunk)
		for _, needle := range []string{"mongo", "mongodb", "bson", "cloudflare", "cfimages", "cfstream", "awssecrets", "secretsmanager", "amazonaws", "elasticvideo", "elasticsearch", "smtp", "sqlite", "postgres", "mysql", "zipkin"} {
			if strings.Contains(lower, needle) {
				return needle
			}
		}
		for _, word := range boundaryWords.FindAllString(chunk, -1) {
			if strings.EqualFold(word, "aws") || strings.EqualFold(word, "elastic") {
				return strings.ToLower(word)
			}
		}
		if lower == "aws" || lower == "elastic" {
			return lower
		}
	}
	return ""
}

var splitCapitalRuns = regexp.MustCompile(`([A-Z])([A-Z][a-z])`)

func mongoOperator(s string) bool {
	// Operators are syntax, not arbitrary dollar-prefixed user input or a currency.
	switch s {
	case "$lookup", "$match", "$unwind", "$group", "$project", "$set", "$unset", "$addFields", "$sort", "$limit", "$skip", "$facet", "$count", "$expr", "$in", "$nin", "$not", "$and", "$or", "$eq", "$ne", "$gt", "$gte", "$lt", "$lte", "$push", "$pull", "$inc", "$setOnInsert", "$exists", "$type", "$cond", "$ifNull", "$sum", "$map", "$filter", "$regex", "$regexMatch", "$literal", "$arrayElemAt", "$getField", "$replaceRoot", "$first", "$max", "$min":
		return true
	}
	return false
}

func sqlStatement(s string) bool {
	words := strings.Fields(strings.ToUpper(s))
	if len(words) < 3 {
		return false
	}
	switch words[0] {
	case "SELECT":
		return slices.Contains(words, "FROM")
	case "INSERT":
		return words[1] == "INTO"
	case "DELETE":
		return words[1] == "FROM"
	case "UPDATE":
		return slices.Contains(words, "SET")
	case "ALTER", "CREATE", "DROP":
		return words[1] == "TABLE" || words[1] == "INDEX"
	}
	return false
}
func stringConstant(info *types.Info, x ast.Expr) string {
	v := info.Types[x].Value
	if v == nil || v.Kind() != constant.String {
		return ""
	}
	return constant.StringVal(v)
}

func storageImplementation(pkg string) bool {
	local := strings.TrimPrefix(pkg, product+"/")
	owner := leaf(local)
	sub := strings.TrimPrefix(local, owner+"/")
	switch {
	case under(local, "extensions/internal/dbconn"):
		return true
	case owner == "extensions/system/database":
		return under(sub, "internal")
	case owner == "extensions/system/auditstore":
		return under(sub, "internal/store")
	case strings.HasPrefix(owner, "extensions/domains/"):
		return under(sub, "internal/store") || under(sub, "internal/maintenance") || local == "extensions/domains/community/feed/internal/projection"
	}
	return false
}
func nativeAdapter(pkg string) bool {
	local := strings.TrimPrefix(pkg, product+"/")
	owner := leaf(local)
	return storageImplementation(pkg) || strings.HasPrefix(owner, "extensions/integrations/") && under(strings.TrimPrefix(local, owner+"/"), "internal")
}

func neutralScope(pkg string) (string, bool) {
	local := strings.TrimPrefix(pkg, product+"/")
	if under(local, "contracts") || under(local, "kernel") {
		return local, true
	}
	if under(local, "extensions/internal/dbconn") {
		return "extensions/internal/dbconn", true
	}
	if under(local, deploymentPackage) {
		return deploymentPackage, true
	}
	if owner := leaf(local); owner != "" {
		return owner, true
	}
	return "", false
}

func portSymbol(fn *types.Func) string {
	if receiver := fn.Signature().Recv(); receiver != nil {
		if n, ok := semanticType(receiver.Type()).(*types.Named); ok {
			return n.Obj().Name() + "." + fn.Name()
		}
	}
	return fn.Name()
}

func portDeclaration(issues portIssues, owner, pkg, file, symbol string, typ types.Type, node ast.Node, info *types.Info, flow operatorFlow, native bool) {
	store := storageImplementation(pkg)
	if !native {
		for _, d := range nativeTypes(typ) {
			issues.add(owner, file, symbol, "native signature", d)
		}
	}

	if pkg == product+"/contracts/infra/maintenance" {
		if s, ok := semanticType(typ).Underlying().(*types.Struct); ok {
			for i := range s.NumFields() {
				field := s.Field(i)
				switch field.Name() {
				case "Collection", "Sources", "Keys", "BSONType":
					issues.add(owner, file, symbol, "public storage layout", field.Name())
				}
			}
		}
	}
	if pkg == product+"/contracts/infra/naturalkey" && (symbol == "Provider" || symbol == "Resolve") {
		ast.Inspect(node, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && id.Name == "StableDocumentID" {
				issues.add(owner, file, symbol, "driver-shaped identity", "StableDocumentID")
			}
			return true
		})
	}
	key := func(e ast.Expr) {
		if store {
			return
		}
		observe := func(s string) {
			if mongoOperator(s) {
				issues.add(owner, file, symbol, "query operator", s)
			}
		}
		for s := range flow.values(e) {
			observe(s)
		}
	}
	if !native {
		if branded := supplier(symbol); branded != "" && !(pkg == product+"/extensions/system/observability/internal/tracing" && (symbol == "toZipkin" || symbol == "fromZipkin")) {
			issues.add(owner, file, symbol, "vendor public symbol", branded)
		}
	}
	ast.Inspect(node, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.Field:
			if !native {
				for _, field := range x.Names {
					if brand := supplier(field.Name); brand != "" {
						issues.add(owner, file, symbol, "vendor field", field.Name)
					}
				}
			}
			if x.Tag != nil {
				tag, _ := strconv.Unquote(x.Tag.Value)
				if branded := supplier(tag); !native && branded != "" && !historicalWireValue(pkg, reflect.StructTag(tag).Get("json")) {
					issues.add(owner, file, symbol, "vendor term", branded)
				}
				if _, ok := reflect.StructTag(tag).Lookup("bson"); !store && ok {
					issues.add(owner, file, symbol, "native serialization tag", "bson")
				}
			}
		case *ast.Ident:
			if !store && x.Name == "HasErrorLabel" {
				issues.add(owner, file, symbol, "driver label API", x.Name)
			}
			if obj := info.Uses[x]; obj != nil && obj.Pkg() != nil && obj.Pkg().Path() == product+"/extensions/internal/dbconn" && !allowedConnectionUse(pkg, symbol, obj.Name()) {
				issues.add(owner, file, symbol, "private connection operation", obj.Name())
			}
			if native {
				break
			}
			if obj := info.Uses[x]; obj != nil && obj.Pkg() != nil && vendorSDK(obj.Pkg().Path()) {
				issues.add(owner, file, symbol, "native use", obj.Pkg().Path()+"."+obj.Name())
			}
		case *ast.KeyValueExpr:
			key(x.Key)
		case *ast.IndexExpr:
			key(x.Index)
		case *ast.BinaryExpr:
			if !store && x.Op == token.ADD && stringConstant(info, x.X) == "$" {
				issues.add(owner, file, symbol, "database field expression", "$ + field")
			}
		case *ast.BasicLit:
			if x.Kind != token.STRING {
				return true
			}
			v := stringConstant(info, x)
			if !store && (v == "UnknownTransactionCommitResult" || v == "TransientTransactionError") {
				issues.add(owner, file, symbol, "driver error label", v)
			}
			if !store && sqlStatement(v) {
				issues.add(owner, file, symbol, "SQL statement", strings.Fields(strings.ToUpper(v))[0])
			}
			if !ownsProtocolWord(pkg, symbol, v) {
				issues.add(owner, file, symbol, "provider wire protocol", v)
			}
			if native {
				return true
			}
			tag := supplier(v)
			if historicalExport(pkg, symbol, v) {
				return true
			}
			// The deployed public HTTP error is preserved at its original presenter.
			if tag != "" && !historicalWireValue(pkg, v) {
				issues.add(owner, file, symbol, "vendor term", tag)
			}
		}
		return true
	})
}

func scanNeutralPorts(t *testing.T, root string) portIssues {
	t.Helper()
	data := goOutput(t, root, "list", "-mod=readonly", "-export", "-deps", "-json=ImportPath,Dir,GoFiles,Export", "./extensions/...", product+"/contracts/...", product+"/kernel/...")
	decoder := json.NewDecoder(bytes.NewReader(data))
	var pkgs []listedPackage
	for decoder.More() {
		var p listedPackage
		if err := decoder.Decode(&p); err != nil {
			t.Fatal(err)
		}
		pkgs = append(pkgs, p)
	}
	files := token.NewFileSet()
	imp := archiveImports(pkgs, files)
	issues := portIssues{}
	for _, p := range pkgs {
		owner, ok := neutralScope(p.ImportPath)
		if !ok || !under(p.ImportPath, product) {
			continue
		}
		info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}, Selections: map[*ast.SelectorExpr]*types.Selection{}}
		var input []*ast.File
		for _, name := range p.GoFiles {
			f, err := parser.ParseFile(files, filepath.Join(p.Dir, name), nil, parser.ParseComments)
			if err != nil {
				t.Fatal(err)
			}
			input = append(input, f)
		}
		cfg := types.Config{Importer: imp}
		if _, err := cfg.Check(p.ImportPath, files, input, info); err != nil {
			t.Fatal(err)
		}
		flow := packageOperatorFlow(input, info)
		for _, f := range input {
			rel := path.Join(strings.TrimPrefix(p.ImportPath, product+"/"), filepath.Base(files.Position(f.Pos()).Filename))
			for _, d := range f.Decls {
				switch decl := d.(type) {
				case *ast.FuncDecl:
					fn := directCall(info, decl.Name)
					portDeclaration(issues, owner, p.ImportPath, rel, portSymbol(fn), fn.Type(), decl, info, flow, nativeAdapter(p.ImportPath))
				case *ast.GenDecl:
					if decl.Tok == token.IMPORT {
						continue
					}
					for _, sp := range decl.Specs {
						switch x := sp.(type) {
						case *ast.TypeSpec:
							obj := info.Defs[x.Name]
							portDeclaration(issues, owner, p.ImportPath, rel, x.Name.Name, obj.Type(), x.Type, info, flow, nativeAdapter(p.ImportPath))
						case *ast.ValueSpec:
							for _, id := range x.Names {
								if id.Name != "_" {
									portDeclaration(issues, owner, p.ImportPath, rel, id.Name, info.Defs[id].Type(), x, info, flow, nativeAdapter(p.ImportPath))
								}
							}
						}
					}
				}
			}
		}
	}
	return issues
}

func allowedConnectionUse(pkg, symbol, op string) bool {
	local := strings.TrimPrefix(pkg, product+"/")
	switch op {
	case "Connection", "Preparation", "Preparations", "AddSetup", "ID", "Order", "Suborder", "Ensure":
		return true
	case "New":
		return under(local, "extensions/internal/dbconn") || local == "extensions/system/database" && symbol == "RegisterPool" || local == "extensions/system/database/internal/setup"
	default:
		return storageImplementation(pkg)
	}
}

func historicalExport(pkg, symbol, value string) bool {
	switch strings.TrimPrefix(pkg, product+"/") {
	case deploymentPackage:
		return historicalConfiguration(symbol, value)
	case "extensions/system/observability/internal/metrics":
		switch symbol {
		case "Registry.Record":
			return value == "mongo_regex"
		case "Registry.Active":
			return value == "mongo.checkout"
		case "dependencyExportName":
			return slices.Contains([]string{"cfimages", "cfstream", "smtp", "awssecrets", "elasticvideo"}, value)
		case "exportSignal", "allowed":
			return slices.Contains([]string{"mongo.command", "mongo.pool", "mongo.checkout", "smtp.send"}, value)
		}
	case "extensions/system/observability/internal/deployment":
		return symbol == "Read" && value == "TELEMETRY_ZIPKIN_URL"
	case "extensions/system/observability/internal/tracing":
		if symbol == "Load" && value == "TELEMETRY_ZIPKIN_URL" {
			return true
		}
		return symbol == "Tracer.Start" && (value == "mongo.transaction" || value == "smtp.send")
	}
	return false
}
func historicalWireValue(pkg, value string) bool {
	return strings.HasSuffix(pkg, "/domains/site/stagingsecrets/internal/http") && value == "获取预生产环境后端环境变量机密失败，未连接 AWS Secret Manage"
}

// Only historical deployment spellings and the owner text of an existing error
// can cross the selected configuration section's private compatibility boundary.
func historicalConfiguration(symbol, value string) bool {
	switch symbol {
	case "previousOwner":
		return slices.Contains(strings.Fields(`system.mongo.pool
system.mongomaintenance.run
integrations.cfimages.sign
integrations.cfstream.create
integrations.elasticvideo.index
integrations.awssecrets.read
integrations.smtp.delivery`), value)
	case "deploymentInputs":
		return previousSlot[value] != ""
	}
	return false
}

// Frozen deployment spellings must resolve through their own declared slot.
var previousSlot = map[string]string{
	"*_EMAIL_SENDER_ADDRESS":         "PREVIOUS_MAIL_FROM_SUFFIX",
	"AWS_SECRET_ACCESS_KEY":          "PREVIOUS_SECRET_ACCESS_ID",
	"AWS_SECRET_ACCESS_SECRET":       "PREVIOUS_SECRET_ACCESS_KEY",
	"AWS_SECRET_NAME":                "PREVIOUS_RESOURCE_BINDINGS_FALLBACK",
	"AWS_SECRET_REGION":              "PREVIOUS_SECRET_LOCATION",
	"AWS_STAGING_BACKEND_SECRET_ID":  "PREVIOUS_RESOURCE_BINDINGS",
	"CF_IMAGES_ENDPOINT_URL":         "PREVIOUS_IMAGE_UPLOAD_ENDPOINT",
	"CF_IMAGES_TOKEN":                "PREVIOUS_IMAGE_UPLOAD_BEARER_TOKEN",
	"CF_STREAM_TOKEN":                "PREVIOUS_VIDEO_UPLOAD_BEARER_TOKEN",
	"CF_STREAM_TUS_ENDPOINT_URL":     "PREVIOUS_VIDEO_UPLOAD_ENDPOINT",
	"DEPENDENCY_AWSSECRETS_POLICY":   "PREVIOUS_SECRET_READ_DEPENDENCY_POLICY",
	"DEPENDENCY_CFIMAGES_POLICY":     "PREVIOUS_IMAGE_SIGNING_DEPENDENCY_POLICY",
	"DEPENDENCY_CFSTREAM_POLICY":     "PREVIOUS_VIDEO_UPLOAD_DEPENDENCY_POLICY",
	"DEPENDENCY_ELASTICVIDEO_POLICY": "PREVIOUS_VIDEO_INDEX_DEPENDENCY_POLICY",
	"DEPENDENCY_SMTP_POLICY":         "PREVIOUS_EMAIL_DELIVERY_DEPENDENCY_POLICY",
	"DOKIDOKI_EMAIL_SENDER_ADDRESS":  "PREVIOUS_MAIL_FROM_ADDRESS",
	"ELASTICSEARCH_ADMIN_PASSWORD":   "PREVIOUS_VIDEO_SEARCH_SHARED_PASSWORD",
	"ELASTICSEARCH_ADMIN_USERNAME":   "PREVIOUS_VIDEO_SEARCH_SHARED_USER",
	"ELASTICSEARCH_CLUSTER_HOST":     "PREVIOUS_VIDEO_SEARCH_ENDPOINTS",
	"ELASTICSEARCH_READ_PASSWORD":    "PREVIOUS_VIDEO_SEARCH_READ_PASSWORD",
	"ELASTICSEARCH_READ_USERNAME":    "PREVIOUS_VIDEO_SEARCH_READ_USER",
	"ELASTICSEARCH_VIDEO_INDEX":      "PREVIOUS_VIDEO_SEARCH_TARGET",
	"ELASTICSEARCH_WRITE_PASSWORD":   "PREVIOUS_VIDEO_SEARCH_WRITE_PASSWORD",
	"ELASTICSEARCH_WRITE_USERNAME":   "PREVIOUS_VIDEO_SEARCH_WRITE_USER",
	"MONGODB_CLUSTER_HOST":           "PREVIOUS_CONNECTION_HOST",
	"MONGODB_MAX_POOL_SIZE":          "PREVIOUS_DATABASE_MAX_POOL_SIZE",
	"MONGODB_NAME":                   "PREVIOUS_DATABASE_NAME",
	"MONGODB_PASSWORD":               "PREVIOUS_DATABASE_PASSWORD",
	"MONGODB_PROTOCOL":               "PREVIOUS_CONNECTION_PROTOCOL",
	"MONGODB_TIMEOUT":                "PREVIOUS_DATABASE_TIMEOUT",
	"MONGODB_TLS_CA_BASE64":          "PREVIOUS_DATABASE_TLS_CA_BASE64",
	"MONGODB_TLS_CERT_BASE64":        "PREVIOUS_DATABASE_TLS_CERT_BASE64",
	"MONGODB_TLS_KEY_BASE64":         "PREVIOUS_DATABASE_TLS_KEY_BASE64",
	"MONGODB_URI":                    "PREVIOUS_DATABASE_URI",
	"MONGODB_USERNAME":               "PREVIOUS_DATABASE_USERNAME",
	"MONGO_MAINTENANCE_MODE":         "PREVIOUS_MAINTENANCE_MODE",
	"MONGO_MAINTENANCE_REPAIR":       "PREVIOUS_MAINTENANCE_REPAIR",
	"MONGO_MAINTENANCE_REPORT":       "PREVIOUS_MAINTENANCE_REPORT",
	"SMTP_ENDPOINT":                  "PREVIOUS_MAIL_DELIVERY_HOST",
	"SMTP_PASSWORD":                  "PREVIOUS_MAIL_DELIVERY_PASSWORD",
	"SMTP_PORT":                      "PREVIOUS_MAIL_DELIVERY_PORT",
	"SMTP_USER_NAME":                 "PREVIOUS_MAIL_DELIVERY_USER",
	"TELEMETRY_ZIPKIN_URL":           "PREVIOUS_TELEMETRY_TRACE_ENDPOINT",
}

func ownsProtocolWord(pkg, symbol, value string) bool {
	switch value {
	case "Tus-Resumable":
		return pkg == product+"/extensions/integrations/videoupload/internal/client"
	case "Upload-Length", "Upload-Metadata":
		return pkg == product+"/extensions/integrations/videoupload/internal/client" || pkg == product+"/extensions/domains/video/videos/internal/httpapi" && symbol == "AdmitStream"
	case "_source", "_doc", "_delete_by_query":
		return under(pkg, product+"/extensions/integrations/videosearch/internal")
	}
	return true
}
