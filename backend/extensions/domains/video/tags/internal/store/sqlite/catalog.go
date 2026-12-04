package sqlite

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/dlclark/regexp2/v2"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
	"math"
	"strings"
	"time"
)

type Store struct {
	DB Database
	Tx transaction.Transactor
}
type storedName struct {
	ID       string `json:"_id,omitempty"`
	Name     string `json:"name"`
	Default  *bool  `json:"isDefault,omitempty"`
	Original *bool  `json:"isOriginalTagName,omitempty"`
}
type storedLang struct {
	ID    string       `json:"_id,omitempty"`
	Lang  string       `json:"lang"`
	Names []storedName `json:"tagName"`
}
type storedDoc struct {
	ID        string       `json:"_id"`
	TagID     int64        `json:"tagId"`
	Languages []storedLang `json:"tagNameList"`
	Edited    int64        `json:"editDateTime"`
	Version   int          `json:"__v"`
}

func wireID(id string) (string, error) {
	if id == "" {
		return "", nil
	}
	if len(id) != 24 {
		return "", errors.New("invalid tag identifier")
	}
	if _, err := hex.DecodeString(id); err != nil {
		return "", err
	}
	return strings.ToLower(id), nil
}
func creation(t api.TagSnapshot) (storedDoc, error) {
	id, err := wireID(t.ID)
	if err != nil || id == "" {
		return storedDoc{}, errors.New("invalid tag identifier")
	}
	d := storedDoc{ID: id, Edited: t.EditDateTime}
	if t.TagNameList != nil {
		d.Languages = make([]storedLang, 0, len(t.TagNameList))
	}
	for _, g := range t.TagNameList {
		id, err := wireID(g.ID)
		if err != nil || id == "" {
			return storedDoc{}, errors.New("invalid tag language identifier")
		}
		l := storedLang{ID: id, Lang: g.Lang}
		if g.TagName != nil {
			l.Names = make([]storedName, 0, len(g.TagName))
		}
		for _, n := range g.TagName {
			id, err := wireID(n.ID)
			if err != nil || id == "" {
				return storedDoc{}, errors.New("invalid tag name identifier")
			}
			l.Names = append(l.Names, storedName{id, n.Name, n.IsDefault, n.IsOriginalTagName})
		}
		d.Languages = append(d.Languages, l)
	}
	return d, nil
}
func (s Store) CreateSnapshot(ctx context.Context, t api.TagSnapshot) (int64, error) {
	doc, err := creation(t)
	if err != nil {
		return 0, err
	}
	var next int64
	err = s.Tx.Within(ctx, func(tx context.Context) error {
		db, err := s.DB.Runner(tx)
		if err != nil {
			return err
		}
		// This first UPDATE acquires the write reservation before reading an imported high-water mark.
		err = db.QueryRowContext(tx, `UPDATE tag_catalog_counter SET value=max(value,coalesce((SELECT max(tag_id) FROM video_tags),0))+1 WHERE singleton=1 RETURNING value`).Scan(&next)
		if err != nil {
			return err
		}
		doc.TagID = next
		data, err := json.Marshal(doc)
		if err != nil {
			return err
		}
		_, err = db.ExecContext(tx, `INSERT INTO video_tags(tag_id,doc_json) VALUES(?,?)`, next, string(data))
		return err
	})
	return next, err
}
func project(raw []byte) (api.TagSnapshot, error) {
	var d storedDoc
	// The read routes do not project the edit timestamp, version, or extensions.
	var selected struct {
		ID        string       `json:"_id"`
		TagID     int64        `json:"tagId"`
		Languages []storedLang `json:"tagNameList"`
	}
	if err := json.Unmarshal(raw, &selected); err != nil {
		return api.TagSnapshot{}, err
	}
	d.ID, d.TagID, d.Languages = selected.ID, selected.TagID, selected.Languages
	id, err := wireID(d.ID)
	if err != nil {
		return api.TagSnapshot{}, err
	}
	t := api.TagSnapshot{ID: id, TagID: d.TagID}
	if d.Languages != nil {
		t.TagNameList = make([]api.TagLanguage, 0, len(d.Languages))
	}
	for _, l := range d.Languages {
		id, err := wireID(l.ID)
		if err != nil {
			return api.TagSnapshot{}, err
		}
		g := api.TagLanguage{ID: id, Lang: l.Lang}
		if l.Names != nil {
			g.TagName = make([]api.TagName, 0, len(l.Names))
		}
		for _, n := range l.Names {
			nid, err := wireID(n.ID)
			if err != nil {
				return api.TagSnapshot{}, err
			}
			g.TagName = append(g.TagName, api.TagName{ID: nid, Name: n.Name, IsDefault: n.Default, IsOriginalTagName: n.Original})
		}
		t.TagNameList = append(t.TagNameList, g)
	}
	return t, nil
}
func (s Store) ByIDs(ctx context.Context, ids []float64) ([]api.TagSnapshot, error) {
	keys := make([]int64, 0, len(ids))
	for _, id := range ids {
		if math.IsNaN(id) || math.IsInf(id, 0) || id >= math.MaxInt64 || id < math.MinInt64 || math.Trunc(id) != id {
			continue
		}
		keys = append(keys, int64(id))
	}
	db, err := s.DB.Runner(ctx)
	if err != nil {
		return nil, err
	}
	param, err := json.Marshal(keys)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT doc_json FROM video_tags WHERE tag_id IN (SELECT value FROM json_each(?)) ORDER BY tag_key`, string(param))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]api.TagSnapshot, 0)
	for rows.Next() {
		var raw []byte
		if err = rows.Scan(&raw); err != nil {
			return nil, err
		}
		row, err := project(raw)
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}
func (s Store) Search(ctx context.Context, pattern string) ([]api.TagSnapshot, error) {
	rx, err := regexp2.Compile(pattern, regexp2.IgnoreCase)
	if err != nil {
		return nil, err
	}
	rx.MatchTimeout = 100 * time.Millisecond
	if end, ok := ctx.Deadline(); ok && time.Until(end) < rx.MatchTimeout {
		rx.MatchTimeout = max(time.Nanosecond, time.Until(end))
	}
	db, err := s.DB.Runner(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT t.tag_key,t.doc_json,n.name FROM video_tags t JOIN tag_names n ON n.tag_key=t.tag_key WHERE n.name_type='text' ORDER BY t.tag_key,n.language_ordinal,n.ordinal`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]api.TagSnapshot, 0)
	var seen sql.NullInt64
	for rows.Next() {
		var key int64
		var name sql.NullString
		var raw []byte
		if err = rows.Scan(&key, &raw, &name); err != nil {
			return nil, err
		}
		if !name.Valid || seen.Valid && seen.Int64 == key {
			continue
		}
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		matched, err := rx.MatchString(name.String)
		if err != nil {
			return nil, err
		}
		if !matched {
			continue
		}
		row, err := project(raw)
		if err != nil {
			return nil, err
		}
		out = append(out, row)
		seen = sql.NullInt64{Int64: key, Valid: true}
	}
	return out, rows.Err()
}
