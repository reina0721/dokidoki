// Package sqlite implements the favorites repository on a file-backed SQLite store.
package sqlite

// NULL optional JSON columns mean absent; the token "null" is a present
// JSON null. Ordered editor values are separate rows so a folder is written
// and read with its complete editor set.
func Schema() []string {
	return []string{
		`CREATE TABLE favorites (
			row_id INTEGER PRIMARY KEY,
			wire_id TEXT NOT NULL UNIQUE CHECK(json_valid(wire_id)),
			favorites_id INTEGER UNIQUE,
			creator INTEGER,
			title TEXT,
			bio_json TEXT CHECK (bio_json IS NULL OR json_valid(bio_json)),
			cover_json TEXT CHECK (cover_json IS NULL OR json_valid(cover_json)),
			-- Store the numeric JSON token to preserve signed zero and historical large integers.
			visibility TEXT CHECK (visibility IS NULL OR json_type(visibility) IN ('integer','real')),
			opened_at INTEGER,
			created_at INTEGER,
			edited_at INTEGER,
			revision INTEGER,
			editors_state TEXT NOT NULL DEFAULT 'missing' CHECK (editors_state IN ('missing', 'null', 'array')),
			-- For projected scalar fields distinguish a missing legacy key from a present null.
			number_null INTEGER NOT NULL DEFAULT 0 CHECK (number_null IN (0,1) AND (number_null=0 OR favorites_id IS NULL)),
			title_null INTEGER NOT NULL DEFAULT 0 CHECK (title_null IN (0,1) AND (title_null=0 OR title IS NULL)),
			visibility_null INTEGER NOT NULL DEFAULT 0 CHECK (visibility_null IN (0,1) AND (visibility_null=0 OR visibility IS NULL)),
			opened_null INTEGER NOT NULL DEFAULT 0 CHECK (opened_null IN (0,1) AND (opened_null=0 OR opened_at IS NULL))
		) STRICT`,
		`CREATE INDEX favorites_owner ON favorites(creator)`,
		// The full unique Mongo index treats missing favoritesId and null as one key.
		`CREATE UNIQUE INDEX favorites_missing_number ON favorites((1)) WHERE favorites_id IS NULL`,
		`CREATE TABLE favorites_editors (
			folder_row INTEGER NOT NULL REFERENCES favorites(row_id) ON DELETE CASCADE,
			ordinal INTEGER NOT NULL CHECK (ordinal >= 0),
			editor_json TEXT NOT NULL CHECK (json_valid(editor_json)),
			PRIMARY KEY (folder_row, ordinal)
		) STRICT`,
		`CREATE TABLE favorites_sequence (
			singleton INTEGER PRIMARY KEY CHECK (singleton = 1),
			value INTEGER NOT NULL
		) STRICT`,
	}
}
