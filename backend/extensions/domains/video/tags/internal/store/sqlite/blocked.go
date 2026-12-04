package sqlite

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
)

type Runner = interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}
type Database interface {
	Runner(context.Context) (Runner, error)
}
type BlockDocuments struct{ DB Database }

func Schema() []string {
	return []string{`CREATE TABLE video_tags(tag_key INTEGER PRIMARY KEY,tag_id INTEGER,doc_json TEXT NOT NULL CHECK(json_valid(doc_json) AND json_type(doc_json)='object')) STRICT`, `CREATE INDEX video_tags_by_id ON video_tags(tag_id)`}
}
func (s BlockDocuments) BlockTagDocuments(ctx context.Context, ids []int32) (map[int32][]json.RawMessage, error) {
	out := make(map[int32][]json.RawMessage)
	if len(ids) == 0 {
		return out, nil
	}
	r, err := s.DB.Runner(ctx)
	if err != nil {
		return nil, err
	}
	keys, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows, err := r.QueryContext(ctx, `SELECT tag_id,doc_json FROM video_tags WHERE tag_id IN (SELECT value FROM json_each(?)) ORDER BY tag_key`, string(keys))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var key int32
		var raw []byte
		if err = rows.Scan(&key, &raw); err != nil {
			return nil, err
		}
		wire, err := sortedDocument(raw)
		if err != nil {
			return nil, err
		}
		out[key] = append(out[key], wire)
	}
	return out, rows.Err()
}

// The established JSON response orders nested document keys and preserves integral identifiers.
func sortedDocument(raw []byte) (json.RawMessage, error) {
	var doc map[string]any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&doc); err != nil {
		return nil, err
	}
	return json.Marshal(doc)
}
func (s BlockDocuments) UnkeyedBlockTagDocuments(ctx context.Context) ([]json.RawMessage, error) {
	db, err := s.DB.Runner(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, "SELECT doc_json FROM video_tags WHERE tag_id IS NULL ORDER BY tag_key")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []json.RawMessage
	for rows.Next() {
		var raw []byte
		if err = rows.Scan(&raw); err != nil {
			return nil, err
		}
		wire, err := sortedDocument(raw)
		if err != nil {
			return nil, err
		}
		out = append(out, wire)
	}
	return out, rows.Err()
}
