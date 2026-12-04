// Package publication owns the authoritative SQLite video records.
package publication

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
)

type Runner = interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}
type Database interface {
	Runner(context.Context) (Runner, error)
}
type Store struct{ DB Database }

func Schema() []string {
	return append([]string{
		`CREATE TABLE video_number_counter(singleton INTEGER PRIMARY KEY CHECK(singleton=1),value INTEGER NOT NULL) STRICT`,
		`INSERT INTO video_number_counter VALUES(1,max(0,coalesce((SELECT max(kvid) FROM videos),0),coalesce((SELECT max(kvid) FROM video_archives),0)))`,
		`CREATE TABLE video_versions(kvid INTEGER PRIMARY KEY,identity TEXT UNIQUE NOT NULL DEFAULT(lower(hex(randomblob(16)))),revision INTEGER NOT NULL DEFAULT 1,ordered INTEGER NOT NULL DEFAULT 0 CHECK(ordered IN (0,1)),typed_ids TEXT NOT NULL DEFAULT '[]' CHECK(json_valid(typed_ids) AND json_type(typed_ids)='array')) STRICT`,
		`INSERT INTO video_versions(kvid) SELECT kvid FROM videos`,
		`CREATE TRIGGER video_version_insert AFTER INSERT ON videos BEGIN INSERT INTO video_versions(kvid) VALUES(NEW.kvid); END`,
		`CREATE TRIGGER video_version_update AFTER UPDATE ON videos BEGIN UPDATE video_versions SET revision=revision+1,
 typed_ids=(SELECT json_group_array(value) FROM json_each(typed_ids)
 WHERE (OLD.doc_json -> (value||'._id')) IS (NEW.doc_json -> (value||'._id'))) WHERE kvid=NEW.kvid; END`,
		`CREATE TRIGGER video_version_delete AFTER DELETE ON videos BEGIN DELETE FROM video_versions WHERE kvid=OLD.kvid; END`,
		`CREATE TABLE video_archive_metadata(kvid INTEGER PRIMARY KEY,invalid_fields TEXT NOT NULL CHECK(json_valid(invalid_fields)),typed_ids TEXT NOT NULL CHECK(json_valid(typed_ids))) STRICT`,
		`CREATE INDEX videos_public_id_order ON videos(json_extract(doc_json,'$.videoId'),compat_ordinal) WHERE pending_review=0`,
		`CREATE INDEX videos_author_public ON videos(json_extract(doc_json,'$.uploaderId'),compat_ordinal) WHERE pending_review=0`,
		`CREATE INDEX videos_pending_order ON videos(json_extract(doc_json,'$.editDateTime') DESC,compat_ordinal) WHERE pending_review=1`,
	}, orderedSchema()...)
}

func (s Store) AllocateVideoNumber(ctx context.Context) (int64, error) {
	db, err := s.DB.Runner(ctx)
	if err != nil {
		return 0, err
	}
	for {
		var id int64
		err = db.QueryRowContext(ctx, `UPDATE video_number_counter SET value=value+1 WHERE singleton=1 AND value>=0 AND value<9007199254740991 RETURNING value`).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, api.ErrVideoID
		}
		if err != nil {
			return 0, err
		}
		switch id {
		case 9, 42, 233, 404, 2233, 10388, 10492, 114514:
			continue
		}
		return id, nil
	}
}
func (s Store) InsertSubmission(ctx context.Context, id, uid int64, actor string, in api.Submission) error {
	db, err := s.DB.Runner(ctx)
	if err != nil {
		return err
	}
	doc, aliases, err := submission(id, uid, actor, in)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `INSERT INTO videos(kvid,uploader_uuid,pending_review,compat_ordinal,doc_json) VALUES(?,?,1,(SELECT coalesce(max(compat_ordinal),0)+1 FROM videos),json_set(?,'$._id',lower(hex(randomblob(12)))))`, id, actor, string(raw))
	if err != nil {
		return err
	}
	for i := range aliases {
		aliases[i] = storagePath(aliases[i])
	}
	paths, err := json.Marshal(aliases)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "UPDATE video_versions SET typed_ids=?,ordered=1 WHERE kvid=?", string(paths), id)
	return err
}

func source(doc []byte) (api.IndexSource, error) {
	var row map[string]json.RawMessage
	if err := json.Unmarshal(doc, &row); err != nil {
		return api.IndexSource{}, err
	}
	return api.IndexSource{Title: row["title"], Description: row["description"], Category: row["videoCategory"], Tags: row["videoTagList"]}, nil
}
func (s Store) ReadForModeration(ctx context.Context, id int64, change api.Change) (api.ReviewProof, error) {
	db, err := s.DB.Runner(ctx)
	if err != nil {
		return api.ReviewProof{}, err
	}
	var proof api.ReviewProof
	var raw, invalid []byte
	err = db.QueryRowContext(ctx, `SELECT m.identity,m.revision,v.pending_review=0,v.uploader_uuid,d.document,v.invalid_feed_fields FROM videos v JOIN video_versions m USING(kvid) JOIN video_publication_documents d USING(kvid) WHERE kvid=? AND (?=0 OR v.pending_review=0)`, id, change == api.Remove).Scan(&proof.Identity, &proof.Revision, &proof.Published, &proof.Uploader, &raw, &invalid)
	if errors.Is(err, sql.ErrNoRows) {
		return proof, api.ErrNotFound
	}
	if err != nil {
		return proof, err
	}
	proof.Source, err = source(raw)
	if err == nil && len(invalid) > 2 {
		var fields map[string]json.RawMessage
		if err = json.Unmarshal(invalid, &fields); err != nil {
			return proof, err
		}
		for _, f := range []string{"title", "description", "videoCategory", "videoTagList"} {
			if _, ok := fields[f]; ok {
				proof.Source.EncodingError = errors.New("invalid stored video search field")
				break
			}
		}
	}
	return proof, err
}
func (s Store) ReadAuthoritative(ctx context.Context, id int64) (api.IndexSource, bool, error) {
	p, err := s.ReadForModeration(ctx, id, api.Reconcile)
	if errors.Is(err, api.ErrNotFound) {
		return api.IndexSource{}, false, nil
	}
	if err != nil || !p.Published {
		return api.IndexSource{}, false, err
	}
	return p.Source, true, p.Source.EncodingError
}
func (s Store) FinalizeReview(ctx context.Context, id int64, p api.ReviewProof, change api.Change, uid int64, actor string, now time.Time) (bool, error) {
	db, err := s.DB.Runner(ctx)
	if err != nil {
		return false, err
	}
	const guard = "kvid=? AND EXISTS(SELECT 1 FROM video_versions m WHERE m.kvid=videos.kvid AND m.identity=? AND m.revision=?)"
	var res sql.Result
	switch change {
	case api.Approve:
		res, err = db.ExecContext(ctx, "UPDATE videos SET pending_review=0,doc_json=json_set(doc_json,'$.pendingReview',json('false'),'$._publicDetailRevision',coalesce(json_extract(doc_json,'$._publicDetailRevision'),0)+1) WHERE "+guard+" AND (json_type(doc_json,'$._publicDetailRevision') IS NULL OR json_type(doc_json,'$._publicDetailRevision')='integer')", id, p.Identity, p.Revision)
	case api.Remove:
		// Only an archive collision receives the public archive error. Other SQLite
		// failures, including constraints on other data, preserve their own cause.
		var archived int64
		err = db.QueryRowContext(ctx, "INSERT INTO video_archives(kvid,archived_ms,doc_json) SELECT kvid,?,json_set((SELECT d.document FROM video_publication_documents d WHERE d.kvid=videos.kvid),'$._operatorUid_',?,'$._operatorUUID_',?,'$.editDateTime',?) FROM videos WHERE pending_review=0 AND "+guard+" ON CONFLICT(kvid) DO NOTHING RETURNING kvid", now.UnixMilli(), uid, actor, now.UnixMilli(), id, p.Identity, p.Revision).Scan(&archived)
		if errors.Is(err, sql.ErrNoRows) {
			current, e := s.ReadForModeration(ctx, id, api.Remove)
			if e == nil && current.Identity == p.Identity && current.Revision == p.Revision {
				return false, api.ErrArchive
			}
			if e != nil && !errors.Is(e, api.ErrNotFound) {
				return false, e
			}
			return false, transaction.ErrConflict
		}
		if err != nil {
			return false, err
		}
		// JSON cannot represent every historical field type. Archive the
		// provenance beside the complete rendered preimage in this commit.
		if _, err = db.ExecContext(ctx, `INSERT INTO video_archive_metadata SELECT v.kvid,v.invalid_feed_fields,m.typed_ids FROM videos v JOIN video_versions m USING(kvid) WHERE v.kvid=?`, id); err != nil {
			return false, err
		}
		res, err = db.ExecContext(ctx, "DELETE FROM videos WHERE pending_review=0 AND "+guard, id, p.Identity, p.Revision)
	default:
		return false, errors.New("unsupported video review change")
	}
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	if n != 1 {
		return false, transaction.ErrConflict
	}
	return change == api.Remove || !p.Published, nil
}
