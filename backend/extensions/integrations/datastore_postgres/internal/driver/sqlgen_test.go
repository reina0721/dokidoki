package driver

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

func TestInitMetaTablesDDL(t *testing.T) {
	ddls := InitMetaTablesDDL()
	if len(ddls) != 4 || !strings.Contains(ddls[2], `ADD COLUMN IF NOT EXISTS "index_directory"`) || !strings.Contains(ddls[3], `ADD COLUMN IF NOT EXISTS "projected_columns"`) {
		t.Fatalf("expected index_directory and projected_columns upgrades in metadata DDL statements, got %d", len(ddls))
	}
	if !strings.Contains(ddls[0], `CREATE TABLE IF NOT EXISTS "_dokidoki_collections"`) {
		t.Fatalf("unexpected collections meta DDL: %s", ddls[0])
	}
	for _, want := range []string{
		`CREATE TABLE IF NOT EXISTS "_dokidoki_sequences"`,
		`"owner" TEXT NOT NULL`,
		`"seq_key" TEXT NOT NULL`,
		`"val" BIGINT NOT NULL`,
		`PRIMARY KEY ("owner", "seq_key")`,
	} {
		if !strings.Contains(ddls[1], want) {
			t.Fatalf("sequences DDL missing %q: %s", want, ddls[1])
		}
	}
}

func TestTableNameValidationAndCollisionResistance(t *testing.T) {
	if got, err := TableName("users"); err != nil || got != "col_users" {
		t.Fatalf("TableName(users) = (%q, %v), want (col_users, nil)", got, err)
	}
	if got, err := TableName("video_comments_v2"); err != nil || got != "col_video_comments_v2" {
		t.Fatalf("TableName(video_comments_v2) = (%q, %v)", got, err)
	}

	// Distinct names that sanitize to the same characters must not collide.
	tDot, err := TableName("auth.sessions")
	if err != nil {
		t.Fatalf("TableName(auth.sessions): %v", err)
	}
	tDash, err := TableName("auth-sessions")
	if err != nil {
		t.Fatalf("TableName(auth-sessions): %v", err)
	}
	tUnder, err := TableName("auth_sessions")
	if err != nil {
		t.Fatalf("TableName(auth_sessions): %v", err)
	}
	tUpper, err := TableName("Auth_Sessions")
	if err != nil {
		t.Fatalf("TableName(Auth_Sessions): %v", err)
	}
	seen := map[string]bool{tDot: true, tDash: true, tUnder: true, tUpper: true}
	if len(seen) != 4 {
		t.Fatalf("expected 4 distinct table names, got dot=%q dash=%q under=%q upper=%q", tDot, tDash, tUnder, tUpper)
	}

	// PostgreSQL 63-byte identifier limit must be respected even for long names.
	longA := strings.Repeat("a", 90) + "_1"
	longB := strings.Repeat("a", 90) + "_2"
	ta, err := TableName(longA)
	if err != nil {
		t.Fatalf("TableName(longA): %v", err)
	}
	tb, err := TableName(longB)
	if err != nil {
		t.Fatalf("TableName(longB): %v", err)
	}
	if len(ta) > maxPGIdentLen || len(tb) > maxPGIdentLen {
		t.Fatalf("table name exceeded %d chars: len(ta)=%d len(tb)=%d", maxPGIdentLen, len(ta), len(tb))
	}
	if ta == tb {
		t.Fatalf("long table names collided: %q", ta)
	}

	// Unsafe / injection collection names must be rejected.
	for _, bad := range []string{
		"",
		"users; DROP TABLE col_users; --",
		"users' OR '1'='1",
		`users"x`,
		"bad name",
		"path/traversal",
		"col$bad",
		strings.Repeat("x", 129),
	} {
		if _, err := TableName(bad); !errors.Is(err, datastore.ErrInvalidQuery) {
			t.Errorf("TableName(%q) expected ErrInvalidQuery, got %v", bad, err)
		}
	}
}

func TestCompileCollectionDDL(t *testing.T) {
	spec := datastore.CollectionSpec{
		Name:        "accounts",
		PrimaryKey:  "_id",
		RetentionAt: "purgeAt",
		Indexes: []datastore.IndexSpec{
			{
				Name:   "email_unique_active",
				Keys:   []datastore.IndexKey{datastore.AscKey("profile.email")},
				Unique: true,
				PartialFilter: datastore.And(
					datastore.Exists("profile.email", true),
					datastore.Ne("profile.email", ""),
					datastore.Eq("deleted", false),
				),
			},
			{
				Name: "tenant_created",
				Keys: []datastore.IndexKey{
					datastore.AscKey("tenantId"),
					datastore.DescKey("createdAt"),
				},
			},
			{
				Name: "roles_multikey",
				Keys: []datastore.IndexKey{datastore.MultikeyKey("roles")},
			},
			{
				Name: "nested_tags_multikey",
				Keys: []datastore.IndexKey{datastore.MultikeyKey("meta.tags")},
			},
			{
				Name:        "session_ttl",
				Keys:        []datastore.IndexKey{datastore.AscKey("createdAt")},
				ExpireAfter: 24 * time.Hour,
			},
		},
	}

	ddls, err := CompileCollectionDDL(spec)
	if err != nil {
		t.Fatalf("CompileCollectionDDL: %v", err)
	}
	// 1 table + 5 primary indexes + 4 zero-row partial array guard indexes
	// (profile, profile.email, tenantId, createdAt).
	if len(ddls) != 10 {
		t.Fatalf("expected 10 DDL statements (1 table + 5 indexes + 4 array guard indexes), got %d:\n%s", len(ddls), strings.Join(ddls, "\n"))
	}

	// 1. Base table DDL
	wantTable := `CREATE TABLE IF NOT EXISTS "col_accounts" ("_id" TEXT PRIMARY KEY, "_doc" JSONB NOT NULL, "_expires_at" TIMESTAMPTZ)`
	if ddls[0] != wantTable {
		t.Fatalf("table DDL mismatch:\ngot:  %s\nwant: %s", ddls[0], wantTable)
	}

	// 2. Partial unique B-Tree index on nested JSONB path (+ guard indexes for profile & profile.email)
	wantPartialUnique := `CREATE UNIQUE INDEX IF NOT EXISTS "idx_accounts_email_unique_active" ON "col_accounts" ((_doc#>>'{profile,email}') ASC) WHERE ((_doc#>'{profile,email}') IS NOT NULL) AND (((_doc#>>'{profile,email}') IS NULL OR (_doc#>>'{profile,email}') <> '')) AND ((_doc->'deleted') = 'false'::jsonb)`
	if ddls[1] != wantPartialUnique {
		t.Fatalf("partial unique DDL mismatch:\ngot:  %s\nwant: %s", ddls[1], wantPartialUnique)
	}
	if !strings.Contains(ddls[2], `WHERE jsonb_typeof((_doc->'profile')) = 'array'`) {
		t.Fatalf("expected prefix guard DDL for profile, got: %s", ddls[2])
	}
	if !strings.Contains(ddls[3], `WHERE jsonb_typeof((_doc#>'{profile,email}')) = 'array'`) {
		t.Fatalf("expected guard DDL for profile.email, got: %s", ddls[3])
	}

	// 3. Compound B-Tree index with ASC/DESC (+ guard indexes for tenantId & createdAt)
	wantCompound := `CREATE INDEX IF NOT EXISTS "idx_accounts_tenant_created" ON "col_accounts" ((_doc#>>'{tenantId}') ASC, (_doc#>>'{createdAt}') DESC)`
	if ddls[4] != wantCompound {
		t.Fatalf("compound DDL mismatch:\ngot:  %s\nwant: %s", ddls[4], wantCompound)
	}
	if !strings.Contains(ddls[5], `WHERE jsonb_typeof((_doc->'tenantId')) = 'array'`) {
		t.Fatalf("expected guard DDL for tenantId, got: %s", ddls[5])
	}
	if !strings.Contains(ddls[6], `WHERE jsonb_typeof((_doc->'createdAt')) = 'array'`) {
		t.Fatalf("expected guard DDL for createdAt, got: %s", ddls[6])
	}

	// 4. Single-segment GIN multikey index
	wantGIN := `CREATE INDEX IF NOT EXISTS "idx_accounts_roles_multikey" ON "col_accounts" USING GIN ((_doc->'roles') jsonb_path_ops)`
	if ddls[7] != wantGIN {
		t.Fatalf("GIN DDL mismatch:\ngot:  %s\nwant: %s", ddls[7], wantGIN)
	}

	// 5. Multi-segment GIN multikey index
	wantNestedGIN := `CREATE INDEX IF NOT EXISTS "idx_accounts_nested_tags_multikey" ON "col_accounts" USING GIN ((_doc#>'{meta,tags}') jsonb_path_ops)`
	if ddls[8] != wantNestedGIN {
		t.Fatalf("nested GIN DDL mismatch:\ngot:  %s\nwant: %s", ddls[8], wantNestedGIN)
	}

	// 6. TTL index on _expires_at
	wantTTL := `CREATE INDEX IF NOT EXISTS "idx_accounts_session_ttl" ON "col_accounts" ("_expires_at" ASC) WHERE "_expires_at" IS NOT NULL`
	if ddls[9] != wantTTL {
		t.Fatalf("TTL DDL mismatch:\ngot:  %s\nwant: %s", ddls[9], wantTTL)
	}
}

func TestCompileCollectionDDLRetentionAutoTTLAndMixedIndex(t *testing.T) {
	spec := datastore.CollectionSpec{
		Name:        "ephemeral",
		RetentionAt: "expiresAt",
		Indexes: []datastore.IndexSpec{
			{
				Name: "tags_and_date",
				Keys: []datastore.IndexKey{
					datastore.MultikeyKey("tags"),
					datastore.DescKey("createdAt"),
				},
			},
		},
	}
	ddls, err := CompileCollectionDDL(spec)
	if err != nil {
		t.Fatalf("CompileCollectionDDL: %v", err)
	}
	// Expect: CREATE TABLE + GIN index + B-Tree index + array guard index + auto _expires_at TTL index
	if len(ddls) != 5 {
		t.Fatalf("expected 5 DDL statements, got %d:\n%s", len(ddls), strings.Join(ddls, "\n"))
	}
	if !strings.Contains(ddls[1], `USING GIN ((_doc->'tags') jsonb_path_ops)`) {
		t.Fatalf("expected GIN index for multikey part, got %s", ddls[1])
	}
	if !strings.Contains(ddls[2], `((_doc#>>'{createdAt}') DESC)`) {
		t.Fatalf("expected B-Tree index for scalar part, got %s", ddls[2])
	}
	if !strings.Contains(ddls[3], `WHERE jsonb_typeof((_doc->'createdAt')) = 'array'`) {
		t.Fatalf("expected array guard index for scalar part, got %s", ddls[3])
	}
	if !strings.Contains(ddls[4], `("_expires_at" ASC) WHERE "_expires_at" IS NOT NULL`) {
		t.Fatalf("expected auto retention TTL index, got %s", ddls[4])
	}
}

func TestCompileIndexDDLRejectsInvalidAndInjectionInputs(t *testing.T) {
	cases := []struct {
		name string
		spec datastore.IndexSpec
	}{
		{
			name: "empty keys without TTL",
			spec: datastore.IndexSpec{Name: "empty"},
		},
		{
			name: "unique multikey forbidden",
			spec: datastore.IndexSpec{
				Name:   "bad_unique_gin",
				Keys:   []datastore.IndexKey{datastore.MultikeyKey("tags")},
				Unique: true,
			},
		},
		{
			name: "unique TTL forbidden",
			spec: datastore.IndexSpec{
				Name:        "bad_unique_ttl",
				Keys:        []datastore.IndexKey{datastore.AscKey("createdAt")},
				Unique:      true,
				ExpireAfter: time.Hour,
			},
		},
		{
			name: "SQL injection in index key field",
			spec: datastore.IndexSpec{
				Name: "inject_key",
				Keys: []datastore.IndexKey{datastore.AscKey("email}'); DROP TABLE col_users; --")},
			},
		},
		{
			name: "SQL injection in partial filter field",
			spec: datastore.IndexSpec{
				Name:          "inject_partial",
				Keys:          []datastore.IndexKey{datastore.AscKey("email")},
				PartialFilter: datastore.Eq("status'; DROP TABLE col_users; --", "active"),
			},
		},
		{
			name: "unsupported regex operator in partial filter",
			spec: datastore.IndexSpec{
				Name:          "regex_partial",
				Keys:          []datastore.IndexKey{datastore.AscKey("email")},
				PartialFilter: datastore.Regex("email", "^a", false),
			},
		},
		{
			name: "invalid key direction",
			spec: datastore.IndexSpec{
				Name: "bad_dir",
				Keys: []datastore.IndexKey{{Field: "email", Direction: datastore.KeyDirection(99)}},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := CompileIndexDDL("col_users", tc.spec); !errors.Is(err, datastore.ErrInvalidQuery) {
				t.Fatalf("expected ErrInvalidQuery, got %v", err)
			}
		})
	}
}

func TestCompilePartialFilterEscapesQuotesAndSupportsOperators(t *testing.T) {
	f := datastore.And(
		datastore.Eq("org", "O'Brien"),
		datastore.Gt("score", 10),
		datastore.In("tier", []string{"pro", "enterprise"}),
		datastore.Not(datastore.Eq("archived", true)),
	)
	sql, err := CompilePartialFilterSQL(f)
	if err != nil {
		t.Fatalf("CompilePartialFilterSQL: %v", err)
	}
	for _, want := range []string{
		`(_doc#>>'{org}') = 'O''Brien'`,
		`(CASE WHEN jsonb_typeof((_doc->'score')) = 'number' THEN (_doc#>>'{score}')::numeric END) > 10`,
		`(_doc->'tier') ?| ARRAY['pro', 'enterprise']`,
		`NOT ((_doc->'archived') = 'true'::jsonb)`,
	} {
		if !strings.Contains(sql, want) {
			t.Fatalf("partial filter SQL missing %q:\ngot: %s", want, sql)
		}
	}
}

func TestCompileFilterParameterizedPredicates(t *testing.T) {
	t.Run("empty filter with TTL", func(t *testing.T) {
		c, err := CompileFilterWithTTL(datastore.All())
		if err != nil {
			t.Fatalf("CompileFilterWithTTL: %v", err)
		}
		if c.SQL != ttlLiveCondition || !c.Exact || len(c.Args) != 0 {
			t.Fatalf("unexpected compiled empty filter: %+v", c)
		}
	})

	t.Run("primary key exact predicates", func(t *testing.T) {
		c, err := CompileFilter(datastore.Eq("_id", "u123"))
		if err != nil {
			t.Fatalf("CompileFilter: %v", err)
		}
		if c.SQL != `"_id" = $1` || !c.Exact || len(c.Args) != 1 || c.Args[0] != "u123" {
			t.Fatalf("unexpected _id eq compilation: %+v", c)
		}

		cIn, err := CompileFilter(datastore.In("_id", []string{"u1", "u2"}))
		if err != nil {
			t.Fatalf("CompileFilter In _id: %v", err)
		}
		if cIn.SQL != `"_id" = ANY($1::text[])` || !cIn.Exact {
			t.Fatalf("unexpected _id in compilation: %+v", cIn)
		}

		cEmptyIn, err := CompileFilter(datastore.In("_id", []string{}))
		if err != nil {
			t.Fatalf("CompileFilter empty In: %v", err)
		}
		if cEmptyIn.SQL != "FALSE" || !cEmptyIn.Exact || len(cEmptyIn.Args) != 0 {
			t.Fatalf("unexpected empty In compilation: %+v", cEmptyIn)
		}
	})

	t.Run("scalar and array membership via ?| and #>>", func(t *testing.T) {
		f := datastore.And(
			datastore.Eq("status", "published"),
			datastore.In("tags", []string{"anime", "manga"}),
			datastore.Gte("stats.views", 100),
		)
		c, err := CompileFilter(f)
		if err != nil {
			t.Fatalf("CompileFilter: %v", err)
		}
		if c.Exact {
			t.Fatal("array/nested JSONB filter must retain MatchFilter verification (Exact=false)")
		}
		for _, want := range []string{
			`(_doc#>>'{status}') = $1`,
			`(_doc->'status') ?| $2::text[]`,
			`(_doc#>>'{tags}') = ANY($3::text[])`,
			`(_doc->'tags') ?| $3::text[]`,
			`((_doc#>'{stats,views}') #>> '{}')::numeric`,
			`jsonb_typeof(_doc->'stats') = 'array'`,
			`($4)::numeric`,
		} {
			if !strings.Contains(c.SQL, want) {
				t.Fatalf("compiled SQL missing %q:\ngot: %s", want, c.SQL)
			}
		}
		if len(c.Args) != 4 {
			t.Fatalf("expected 4 args ($1..$4), got %d: %#v", len(c.Args), c.Args)
		}
		if c.Args[0] != "published" || c.Args[3] != "100" {
			t.Fatalf("unexpected args: %#v", c.Args)
		}
	})

	t.Run("NOT soundness guard", func(t *testing.T) {
		// Exact inner predicate pushes down NOT cleanly.
		cExact, err := CompileFilter(datastore.Not(datastore.Exists("deletedAt", true)))
		if err != nil {
			t.Fatalf("CompileFilter Not(Exists): %v", err)
		}
		if !cExact.Exact || cExact.SQL != `NOT ((_doc->'deletedAt') IS NOT NULL)` {
			t.Fatalf("unexpected exact NOT compilation: %+v", cExact)
		}

		// Approximate inner predicate must NOT be negated in SQL (avoid false negatives).
		cApprox, err := CompileFilter(datastore.Not(datastore.Eq("tags.name", "nsfw")))
		if err != nil {
			t.Fatalf("CompileFilter Not(Eq): %v", err)
		}
		if cApprox.Exact || cApprox.SQL != "TRUE" || len(cApprox.Args) != 0 {
			t.Fatalf("approximate NOT must fall back to TRUE with zero leaked args, got %+v", cApprox)
		}
	})

	t.Run("OR with non-pushable regex branch falls back safely", func(t *testing.T) {
		c, err := CompileFilter(datastore.Or(
			datastore.Eq("status", "ok"),
			datastore.Regex("title", "^foo.*bar$", true),
		))
		if err != nil {
			t.Fatalf("CompileFilter Or(Eq, Regex): %v", err)
		}
		if c.Exact || c.SQL != "TRUE" {
			t.Fatalf("OR containing Regex must fall back to TRUE, got %+v", c)
		}
	})

	t.Run("AND keeps selective pushdown alongside regex and fieldCmp", func(t *testing.T) {
		c, err := CompileFilter(datastore.And(
			datastore.Eq("_id", "w1"),
			datastore.FieldCmp("spent", datastore.OpLt, "budget"),
			datastore.Regex("title", "doki", true),
			datastore.ElemMatch("items", datastore.Eq("sku", "A1")),
		))
		if err != nil {
			t.Fatalf("CompileFilter mixed AND: %v", err)
		}
		if c.Exact {
			t.Fatal("mixed AND with Regex/FieldCmp/ElemMatch must have Exact=false")
		}
		if !strings.Contains(c.SQL, `"_id" = $1`) || !strings.Contains(c.SQL, `jsonb_typeof((_doc->'items')) = 'array'`) {
			t.Fatalf("expected _id and ElemMatch array pushdowns preserved, got: %s", c.SQL)
		}
	})

	t.Run("timestamp range retains nanosecond precision", func(t *testing.T) {
		ts := time.Date(2026, 12, 8, 10, 20, 30, 500000000, time.UTC)
		cGt, err := CompileFilter(datastore.Gt("createdAt", ts))
		if err != nil {
			t.Fatalf("CompileFilter Gt time: %v", err)
		}
		if !cGt.Exact || len(cGt.Args) != 3 || cGt.Args[0] != ts.Unix() || cGt.Args[1] != ts.Nanosecond() || cGt.Args[2] != "2026-12-08T10:20:30.5" {
			t.Fatalf("unexpected Gt time compilation: %+v", cGt)
		}
		cLt, err := CompileFilter(datastore.Lt("createdAt", ts))
		if err != nil {
			t.Fatalf("CompileFilter Lt time: %v", err)
		}
		if !cLt.Exact || len(cLt.Args) != 3 || cLt.Args[0] != ts.Unix() || cLt.Args[1] != ts.Nanosecond() || cLt.Args[2] != "2026-12-08T10:20:30.5" {
			t.Fatalf("unexpected Lt time compilation: %+v", cLt)
		}
	})

	t.Run("LIKE wildcard escaping and non-ASCII case-insensitive fallback", func(t *testing.T) {
		c, err := CompileFilter(datastore.Prefix("name", `100%_a\b`, false))
		if err != nil {
			t.Fatalf("CompileFilter Prefix: %v", err)
		}
		if len(c.Args) != 1 || c.Args[0] != `100\%\_a\\b%` {
			t.Fatalf("unexpected escaped LIKE pattern: %#v", c.Args)
		}

		cUnicode, err := CompileFilter(datastore.Contains("title", "東京", true))
		if err != nil {
			t.Fatalf("CompileFilter Unicode Contains: %v", err)
		}
		if cUnicode.SQL != "TRUE" || len(cUnicode.Args) != 0 {
			t.Fatalf("expected non-ASCII case-insensitive Contains to fall back to TRUE, got %+v", cUnicode)
		}
	})
}

func TestCompileFilterRejectsInjectionPaths(t *testing.T) {
	badFilters := []datastore.Filter{
		datastore.Eq("a'; DROP TABLE col_users; --", "x"),
		datastore.In("a..b", []string{"x"}),
		datastore.Exists("bad path", true),
		datastore.FieldCmp("spent", datastore.OpLt, "budget; DELETE FROM col_x"),
		datastore.ElemMatch("items->'x'", datastore.Eq("id", "1")),
		datastore.And(datastore.Eq("ok", 1), datastore.Gt(`x"y`, 5)),
		datastore.Not(datastore.Ne("bad/field", "z")),
		{Op: datastore.CmpOp("bogus"), Field: "x"},
	}
	for i, f := range badFilters {
		if _, err := CompileFilter(f); !errors.Is(err, datastore.ErrInvalidQuery) {
			t.Errorf("case %d (%+v): expected ErrInvalidQuery, got %v", i, f, err)
		}
	}
}

func TestMapPgError(t *testing.T) {
	if MapPgError(nil) != nil {
		t.Fatal("expected nil for nil error")
	}
	if !errors.Is(MapPgError(pgx.ErrNoRows), datastore.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for pgx.ErrNoRows")
	}
	dup := &pgconn.PgError{Code: "23505", ConstraintName: "idx_users_email"}
	if got := MapPgError(dup); !errors.Is(got, datastore.ErrDuplicateKey) || !strings.Contains(got.Error(), "idx_users_email") {
		t.Fatalf("expected ErrDuplicateKey with constraint name, got %v", got)
	}
	wrapped := fmt.Errorf("exec insert: %w", &pgconn.PgError{Code: "23505"})
	if got := MapPgError(wrapped); !errors.Is(got, datastore.ErrDuplicateKey) {
		t.Fatalf("expected wrapped 23505 to map to ErrDuplicateKey, got %v", got)
	}
	other := &pgconn.PgError{Code: "40001", Message: "serialization failure"}
	if got := MapPgError(other); errors.Is(got, datastore.ErrDuplicateKey) || !errors.Is(got, other) {
		t.Fatalf("non-23505 PgError should pass through unchanged, got %v", got)
	}
}

func TestParseIndexDefKeys(t *testing.T) {
	cases := []struct {
		def  string
		want []string
	}{
		{
			def:  `CREATE UNIQUE INDEX col_users_pkey ON public.col_users USING btree (_id)`,
			want: []string{"_id"},
		},
		{
			def:  `CREATE UNIQUE INDEX idx_users_tenant_email ON public.col_users USING btree (((_doc #>> '{tenant,id}'::text[])), ((_doc #>> '{email}'::text[])) DESC) WHERE ((_doc -> 'email'::text) IS NOT NULL)`,
			want: []string{`((_doc #>> '{tenant,id}'::text[]))`, `((_doc #>> '{email}'::text[])) DESC`},
		},
		{
			def:  `CREATE INDEX idx_posts_tags ON public.col_posts USING gin (((_doc -> 'tags'::text)) jsonb_path_ops)`,
			want: []string{`((_doc -> 'tags'::text)) jsonb_path_ops`},
		},
	}
	for _, tc := range cases {
		got := parseIndexDefKeys(tc.def)
		if len(got) != len(tc.want) {
			t.Fatalf("parseIndexDefKeys(%q) = %#v, want %#v", tc.def, got, tc.want)
		}
		for i := range tc.want {
			if got[i] != tc.want[i] {
				t.Fatalf("key[%d] = %q, want %q", i, got[i], tc.want[i])
			}
		}
	}
}

func TestCollectionMetaComputeExpiresAt(t *testing.T) {
	spec := datastore.CollectionSpec{
		Name:        "tokens",
		RetentionAt: "expiresAt",
		Indexes: []datastore.IndexSpec{
			{
				Name:        "created_ttl",
				Keys:        []datastore.IndexKey{datastore.AscKey("createdAt")},
				ExpireAfter: 30 * time.Minute,
			},
		},
	}
	meta := &collectionMeta{
		name:       spec.Name,
		tableName:  "col_tokens",
		primaryKey: "_id",
		ttlRules:   extractTTLRules(spec),
	}

	t0 := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	doc := datastore.Document{
		"_id":       "tok1",
		"createdAt": t0.Format(time.RFC3339Nano),
		"expiresAt": t0.Add(10 * time.Minute),
	}
	exp := meta.computeExpiresAt(doc)
	if exp == nil || !exp.Equal(t0.Add(10*time.Minute)) {
		t.Fatalf("expected earliest expiry %v, got %v", t0.Add(10*time.Minute), exp)
	}

	docOnlyCreated := datastore.Document{
		"_id":       "tok2",
		"createdAt": t0.UnixMilli(),
	}
	exp2 := meta.computeExpiresAt(docOnlyCreated)
	if exp2 == nil || !exp2.Equal(t0.Add(30*time.Minute)) {
		t.Fatalf("expected 30m TTL from epoch ms %v, got %v", t0.Add(30*time.Minute), exp2)
	}

	if exp3 := meta.computeExpiresAt(datastore.Document{"_id": "tok3"}); exp3 != nil {
		t.Fatalf("expected nil expiry when TTL fields absent, got %v", exp3)
	}
}

func TestPostgresIndexPreservationAndEdgeCaseSQL(t *testing.T) {
	// 1. Positive scalar Eq / In must NOT wrap in COALESCE((...), FALSE) which defeats expression indexes.
	eqC, err := CompileFilter(datastore.Eq("accountId", "acc-1"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(eqC.SQL, "COALESCE(") {
		t.Fatalf("positive Eq wrapped in COALESCE defeats B-tree expression index: %s", eqC.SQL)
	}
	inC, err := CompileFilter(datastore.In("accountId", []string{"acc-1", "acc-2"}))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(inC.SQL, "COALESCE(") {
		t.Fatalf("positive In wrapped in COALESCE defeats B-tree expression index: %s", inC.SQL)
	}

	// 2. CompileIndexDDL must emit a zero-row partial array guard index alongside scalar B-tree indexes.
	ddls, _, err := CompileIndexDDL("col_users", datastore.IndexSpec{
		Name: "idx_account",
		Keys: []datastore.IndexKey{datastore.AscKey("accountId")},
	})
	if err != nil {
		t.Fatal(err)
	}
	hasGuard := false
	for _, stmt := range ddls {
		if strings.Contains(stmt, "WHERE jsonb_typeof((_doc->'accountId')) = 'array'") {
			hasGuard = true
		}
	}
	if !hasGuard {
		t.Fatalf("CompileIndexDDL missing zero-row partial array guard index: %v", ddls)
	}

	// 3. FieldCmp with dotted/numeric path segments ("items.0") must NOT claim Exact=true.
	fc, err := CompileFilter(datastore.FieldCmp("items.0", datastore.OpEq, "target"))
	if err != nil {
		t.Fatal(err)
	}
	if fc.Exact {
		t.Fatalf("FieldCmp on numeric path segment items.0 must not claim Exact=true: %+v", fc)
	}

	// 4. compareTime out-of-range years (<0 or >9999) must fall back to Exact=false.
	for _, badTime := range []time.Time{
		time.Date(-1, 1, 1, 0, 0, 0, 0, time.UTC),
		time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC),
	} {
		tc, err := CompileFilter(datastore.Gt("createdAt", badTime))
		if err != nil {
			t.Fatal(err)
		}
		if tc.Exact {
			t.Fatalf("out-of-range year %v must not claim Exact=true: %+v", badTime, tc)
		}
	}

	// 5. epochNanos regex must enforce strict RFC3339 hours, 1..9 fractional digits, and valid tz offsets.
	en := epochNanos("(_doc->'ts')")
	if strings.Contains(en, "[01]?[0-9]") || strings.Contains(en, "[.,]([0-9]+)") || strings.Contains(en, "2[0-4]") || strings.Contains(en, "|60") {
		t.Fatalf("epochNanos regex still permits invalid timestamps/offsets: %s", en)
	}

	// 6. pageSQL for ORDER BY ... LIMIT must NOT use full-table bit_or(...) OVER () WindowAgg.
	compiled, err := CompileFilterWithTTL(datastore.Eq("accountId", "acc-1"))
	if err != nil {
		t.Fatal(err)
	}
	pq, err := pageSQL("col_users", compiled, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt")},
		Limit: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(pq, "bit_or(") || strings.Contains(pq, "OVER (") {
		t.Fatalf("pageSQL still triggers WindowAgg: %s", pq)
	}
	if !isPGGuardIndexName(guardArrayIndexIdent("col_"+strings.Repeat("a", 58), "veryLongFieldName")) {
		t.Fatalf("isPGGuardIndexName failed on 63-char truncated guard index identifier")
	}
}
