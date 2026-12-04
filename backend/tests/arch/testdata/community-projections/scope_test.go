package projections_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
	blockM "github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/adapters/mongo"
	blockS "github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/adapters/sqlite"
	feedM "github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/adapters/mongo"
	feedS "github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/adapters/sqlite"
	relationM "github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/adapters/mongo"
	relationS "github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/adapters/sqlite"
	profileM "github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/adapters/mongo"
	profileS "github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/adapters/sqlite"
	videoM "github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/adapters/mongo"
	videoS "github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/adapters/sqlite"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/manifestfile"
	_ "modernc.org/sqlite"
)

type communityExports struct{ profiles, videos string }

func (v communityExports) CommunityProfileSourceV1() string { return v.profiles }
func (v communityExports) FeedVideoSourceV1() string        { return v.videos }

type profileProjection interface{ CommunityProfileSourceV1() string }
type videoProjection interface{ FeedVideoSourceV1() string }
type tagProjection interface {
	UnkeyedBlockTagDocuments(context.Context) ([]json.RawMessage, error)
	BlockTagDocuments(context.Context, []int32) (map[int32][]json.RawMessage, error)
}
type communityTags struct{ calls int }

func (t *communityTags) UnkeyedBlockTagDocuments(context.Context) ([]json.RawMessage, error) {
	return nil, errors.New("unexpected unkeyed lookup for rows with known tag ids")
}

func (t *communityTags) BlockTagDocuments(_ context.Context, ids []int32) (map[int32][]json.RawMessage, error) {
	if !slices.Equal(ids, []int32{9}) {
		return nil, fmt.Errorf("unexpected tag request %v", ids)
	}
	t.calls++
	return map[int32][]json.RawMessage{9: {json.RawMessage(`{"tagId":9}`)}}, nil
}

type communityWindow = struct {
	Owner, Kind string
	Page, Size  int64
}

func sameCommunityPort(got, want reflect.Type) bool {
	if got.Kind() != reflect.Interface || got.NumMethod() != want.NumMethod() {
		return false
	}
	for i := 0; i < want.NumMethod(); i++ {
		m := want.Method(i)
		x, exists := got.MethodByName(m.Name)
		if !exists || x.Type != m.Type {
			return false
		}
	}
	return true
}

var exportName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

func registeredCommunityExport(name, registered string) bool {
	return name == registered && exportName.MatchString(name)
}

func TestCommunityReadModels(t *testing.T) {
	t.Run("manifest", checkCommunityPorts)
	t.Run("sqlite", communitySQLiteQueries)
	t.Run("mongo", communityMongoQueries)
}
func checkCommunityPorts(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..")
	wants := map[string]reflect.Type{"profiles.community-source": reflect.TypeFor[profileProjection](), "videos.feed-source": reflect.TypeFor[videoProjection](), "tags.block-documents": reflect.TypeFor[tagProjection]()}
	for _, b := range []struct {
		owner, engine, unit, register string
		factory                       any
		ports                         []string
	}{
		{"feed", "mongo", "read", "Bind", feedM.Bind, []string{"videos.feed-source", "profiles.community-source"}},
		{"feed", "sqlite", "read", "Bind", feedS.Bind, []string{"videos.feed-source", "profiles.community-source"}},
		{"relationships", "mongo", "list", "BindList", relationM.BindList, []string{"profiles.community-source"}},
		{"relationships", "sqlite", "list", "BindList", relationS.BindList, []string{"profiles.community-source"}},
		{"blocking", "mongo", "list", "BindList", blockM.BindList, []string{"profiles.community-source", "tags.block-documents"}},
		{"blocking", "sqlite", "list", "BindList", blockS.BindList, []string{"profiles.community-source", "tags.block-documents"}},
	} {
		var m spi.Manifest
		if err := manifestfile.Read(filepath.Join(root, "extensions/domains/community", b.owner, "adapters", b.engine, "extension.json"), &m); err != nil {
			t.Fatal(err)
		}
		found := map[string]bool{}
		for _, unit := range m.Units {
			if unit.ID != m.ID+"."+b.unit || unit.Register != b.register {
				continue
			}
			for _, need := range unit.Requires {
				if !slices.Contains(b.ports, need.Name) {
					continue
				}
				fn := reflect.TypeOf(b.factory)
				if fn.NumIn() != 1 || fn.In(0).Kind() != reflect.Struct {
					t.Fatalf("%s binder %s must accept one named input struct, got %s", unit.ID, b.register, fn)
				}
				field, ok := fn.In(0).FieldByName(strings.TrimPrefix(need.To, "in."))
				if !ok || need.Optional || !sameCommunityPort(field.Type, wants[need.Name]) {
					t.Fatalf("%s %s must require its field-limited owner port at %s", unit.ID, need.Name, need.To)
				}
				found[need.Name] = true
			}
		}
		if len(found) != len(b.ports) {
			t.Fatal(m.ID, "missing owner bindings", b.ports, found)
		}
	}
	// Pin the registered owner, its selected factory, the returned port and
	// the actual versioned view. A plain physical table is also an identifier.
	for _, p := range []struct {
		path, engine, unit, register, capability string
		factory                                  any
	}{
		{"identity/profiles/adapters/mongo", "mongo", "community-source", "BindCommunitySource", "profiles.community-source", profileM.BindCommunitySource},
		{"identity/profiles/adapters/sqlite", "sqlite", "community-source", "BindCommunitySource", "profiles.community-source", profileS.BindCommunitySource},
		{"video/videos/adapters/mongo", "mongo", "feed-source", "BindFeedSource", "videos.feed-source", videoM.BindFeedSource},
		{"video/videos/adapters/sqlite", "sqlite", "feed-source", "BindFeedSource", "videos.feed-source", videoS.BindFeedSource},
	} {
		var m spi.Manifest
		if err := manifestfile.Read(filepath.Join(root, "extensions/domains", p.path, "extension.json"), &m); err != nil {
			t.Fatal(err)
		}
		bound := slices.ContainsFunc(m.Units, func(u spi.Declaration) bool {
			if u.ID != m.ID+"."+p.unit || u.Register != p.register {
				return false
			}
			host := slices.ContainsFunc(u.Requires, func(n spi.Need) bool {
				return n.Name == p.engine+".database" && n.To == "db" && !n.Optional
			})
			owner := slices.ContainsFunc(u.Provides, func(c spi.Capability) bool {
				return c.Name == p.capability && c.From == "result"
			})
			return host && owner
		})
		if !bound {
			t.Fatal("missing registered projection owner", p.path, p.capability)
		}
		fn := reflect.TypeOf(p.factory)
		if fn.NumIn() != 1 || fn.In(0).Kind() != reflect.Interface || fn.NumOut() != 2 || fn.Out(1) != reflect.TypeFor[error]() || !sameCommunityPort(fn.Out(0), wants[p.capability]) {
			t.Fatalf("%s.%s must accept a database and return the field-limited %s port and an error, got %v", m.ID, p.unit, p.capability, fn)
		}
	}
	if sameCommunityPort(reflect.TypeFor[interface{ CommunityProfileSourceV1() []byte }](), wants["profiles.community-source"]) || sameCommunityPort(reflect.TypeFor[interface {
		CommunityProfileSourceV1() string
		Query(string) any
	}](), wants["profiles.community-source"]) || registeredCommunityExport("SELECT uuid FROM profiles", "SELECT uuid FROM profiles") {
		t.Fatal("accepted unbounded query or pipeline port")
	}
}

type communityQuery struct {
	stmt string
	args []any
}
type communitySQL struct {
	*sql.DB
	calls []communityQuery
}
type nativeRunner = interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func (h *communitySQL) Runner(context.Context) (nativeRunner, error) { return h, nil }
func (h *communitySQL) QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	h.calls = append(h.calls, communityQuery{q, args})
	return h.DB.QueryContext(ctx, q, args...)
}
func (h *communitySQL) QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row {
	h.calls = append(h.calls, communityQuery{q, args})
	return h.DB.QueryRowContext(ctx, q, args...)
}
func (h *communitySQL) ExecContext(ctx context.Context, q string, args ...any) (sql.Result, error) {
	h.calls = append(h.calls, communityQuery{q, args})
	return h.DB.ExecContext(ctx, q, args...)
}
func (h *communitySQL) Within(ctx context.Context, f func(context.Context) error) error {
	return f(ctx)
}
func (h *communitySQL) AddSetup(s struct {
	ID         string
	Version    int
	Statements []string
}) error {
	for _, q := range s.Statements {
		if _, e := h.DB.Exec(q); e != nil {
			return e
		}
	}
	return nil
}

func checkedSQLRelations(ctx context.Context, db *sql.DB, calls []communityQuery, allowed []string) (map[string]bool, error) {
	// P2 of OpenRead is a schema root page. An index root belongs to its
	// underlying table. This checks the database's parsed statement even when a
	// table is hidden behind a CTE, a quoted alias, concatenation or a helper.
	roots := map[int]string{1: "sqlite_schema"}
	rows, err := db.QueryContext(ctx, "SELECT rootpage,tbl_name FROM sqlite_schema WHERE rootpage>0")
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var page int
		var table string
		if err := rows.Scan(&page, &table); err != nil {
			rows.Close()
			return nil, err
		}
		roots[page] = table
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	accessed := map[string]bool{}
	for _, call := range calls {
		ops, err := db.QueryContext(ctx, "EXPLAIN "+call.stmt, call.args...)
		if err != nil {
			return nil, err
		}
		for ops.Next() {
			var address, p1, p2, p3, p5 int
			var op string
			var p4, comment any
			if err := ops.Scan(&address, &op, &p1, &p2, &p3, &p4, &p5, &comment); err != nil {
				ops.Close()
				return nil, err
			}
			if op == "OpenWrite" {
				ops.Close()
				return nil, errors.New("write operation in community read model")
			}
			if op != "OpenRead" && op != "ReopenIdx" {
				continue
			}
			table := roots[p2]
			if p3 != 0 || !slices.Contains(allowed, table) {
				ops.Close()
				return nil, fmt.Errorf("undeclared SQL read of %q", table)
			}
			accessed[table] = true
		}
		if err := ops.Err(); err != nil {
			ops.Close()
			return nil, err
		}
		ops.Close()
	}
	return accessed, nil
}

func communitySQLiteQueries(t *testing.T) {
	ctx := t.Context()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "scope.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	h := &communitySQL{DB: db}
	profiles, e := profileS.BindCommunitySource(h)
	if e != nil || profiles == nil || !registeredCommunityExport(profiles.CommunityProfileSourceV1(), "profile_community_v1") {
		t.Fatal("unregistered profile projection", profiles, e)
	}
	videos, e := videoS.BindFeedSource(h)
	if e != nil || videos == nil || !registeredCommunityExport(videos.FeedVideoSourceV1(), "video_feed_public_v1") {
		t.Fatal("unregistered video projection", videos, e)
	}

	for _, setup := range []func() error{func() error { return relationS.RegisterSetup(h) }, func() error { return blockS.RegisterSetup(h) }} {
		if err := setup(); err != nil {
			t.Fatal(err)
		}
	}
	names := communityExports{"guard_profiles", "guard_videos"}
	for _, q := range []string{
		"CREATE TABLE guard_profiles(uuid TEXT,uid_json TEXT,username_json TEXT,nickname_json TEXT,avatar_json TEXT)",
		"CREATE TABLE guard_videos(uploader_uuid TEXT,compat_ordinal INTEGER,upload_sort_kind INTEGER,upload_order INTEGER,id_json TEXT,description_json TEXT,duration_json TEXT,edited_json TEXT,image_json TEXT,title_json TEXT,uploaded_json TEXT,uploader_id_json TEXT,video_id_json TEXT,watched_json TEXT)",
		"CREATE TABLE private_account_material(uuid TEXT)",
		`INSERT INTO guard_profiles VALUES ('target','2','"projection"','null',NULL)`,
		`INSERT INTO guard_videos(uploader_uuid,compat_ordinal,upload_sort_kind,upload_order,video_id_json) VALUES('target',1,2,10,'23')`,
		"INSERT INTO follow_edges(follower_uuid,following_uuid) VALUES('actor','target')",
		"INSERT INTO block_rules(owner_uuid,kind,value) VALUES('actor','block','target'),('actor','tag','9')",
	} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := checkedSQLRelations(ctx, db, []communityQuery{{stmt: "UPDATE guard_profiles SET nickname_json=NULL WHERE uuid='target'"}}, []string{names.profiles}); err == nil || !strings.Contains(err.Error(), "write operation") {
		t.Fatalf("write through registered source accepted: %v", err)
	}

	check := func(allowed ...string) {
		t.Helper()
		seen, e := checkedSQLRelations(ctx, db, h.calls, allowed)
		h.calls = nil
		if e != nil || len(seen) != len(allowed) {
			t.Fatalf("reads %v allowed %v: %v", seen, allowed, e)
		}
	}
	f, e := feedS.Bind(feedS.Inputs{Database: h, Profiles: names, Videos: names})
	if e != nil {
		t.Fatal(e)
	}
	p, e := f.Page(ctx, []string{"target"}, 1, 5)
	if e != nil || p.Count != 1 || len(p.Cards) != 1 {
		t.Fatal(p, e)
	}
	check(names.profiles, names.videos)
	r, e := relationS.BindList(relationS.PageInputs{Database: h, Profiles: names})
	if e != nil {
		t.Fatal(e)
	}
	n, rows, e := r.Window(ctx, "actor", false, 0, 5)
	if e != nil || n != 1 || len(rows) != 1 {
		t.Fatal(n, rows, e)
	}
	check("follow_edges", names.profiles)
	tags := new(communityTags)
	b, e := blockS.BindList(blockS.ListInputs{Database: h, Profiles: names, Tags: tags, Transactions: h})
	if e != nil {
		t.Fatal(e)
	}
	for _, kind := range []string{"block", "tag"} {
		page, e := b.Page(ctx, communityWindow{"actor", kind, 1, 5})
		if e != nil || page.Count != 1 || len(page.Items) != 1 {
			t.Fatal(kind, page, e)
		}
		if kind == "block" {
			check("block_rules", names.profiles)
		} else {
			check("block_rules")
		}
	}
	if tags.calls != 1 {
		t.Fatal("tag documents did not come from the registered owner")
	}
	bad := communityQuery{stmt: `WITH p AS MATERIALIZED (SELECT uuid FROM "private_account_material") SELECT * FROM p`}
	if _, e := checkedSQLRelations(ctx, db, []communityQuery{bad}, []string{names.profiles}); e == nil || !strings.Contains(e.Error(), "private_account_material") {
		t.Fatal("accepted or misdiagnosed undeclared SQL source", e)
	}
}
