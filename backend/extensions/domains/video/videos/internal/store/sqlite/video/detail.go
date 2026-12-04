package video

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publicdetail"
)

func (r Reader) PrivateView(ctx context.Context) (bool, error) {
	v, err := r.Boundary.View(ctx)
	return v != transaction.Public, err
}

const selected = "SELECT v.kvid,d.document AS doc_json,v.invalid_feed_fields," + uploaderUUID + " AS author FROM videos v JOIN video_publication_documents d USING(kvid) WHERE pending_review=0 AND " + numericVideo + " AND " + videoID + "=? ORDER BY compat_ordinal"

func detailProjection(raw, bad, author []byte) (record, error) {
	row, err := project(raw, bad, card+" videoPart uploaderUUID editDateTime videoCategory copyright videoTagList ensureOriginal pushToFeed")
	if err != nil {
		return nil, err
	}
	p, err := decode(author)
	if err != nil {
		return nil, err
	}
	row["uploaderInfo"] = selectFields(p, "uid username userNickname avatar userBannerImage signature")
	return row, nil
}
func (r Reader) FindDetail(ctx context.Context, id int64) (record, bool, error) {
	db, err := r.DB.Runner(ctx)
	if err != nil {
		return nil, false, err
	}
	rows, err := db.QueryContext(ctx, "WITH selected AS MATERIALIZED ("+selected+" LIMIT 1) SELECT v.doc_json,v.invalid_feed_fields,p.doc_json FROM selected v JOIN "+r.DetailSource+" p ON p.uuid IS v.author", id)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	var first record
	for rows.Next() {
		var raw, bad, author []byte
		if err = rows.Scan(&raw, &bad, &author); err != nil {
			return nil, false, err
		}
		row, err := detailProjection(raw, bad, author)
		if err != nil {
			return nil, false, err
		}
		if first == nil {
			first = row
		}
	}
	if err = rows.Err(); err != nil {
		return nil, false, err
	}
	return first, first != nil, nil
}
func (r Reader) Current(ctx context.Context, id int64) (record, bool, error) {
	return r.FindDetail(ctx, id)
}
func (r Reader) Materialize(raw []byte) (record, error) { return decode(raw) }

// Both cardinality checks and both incarnation/revision pairs are evaluated in
// one SQLite statement. Neither a stale cache key nor an ambiguous join can
// authorize materializing a public row.
func (r Reader) proven() string {
	return "WITH selected AS MATERIALIZED (" + selected + ` LIMIT 2), only_video AS (SELECT * FROM selected WHERE (SELECT count(*) FROM selected)=1), proof_authors AS MATERIALIZED (
 SELECT p.doc_json,p.identity,p.revision FROM only_video v JOIN ` + r.DetailSource + ` p ON p.uuid IS v.author LIMIT 2)
 `
}

const proofFrom = ` FROM only_video v JOIN video_versions m USING(kvid) CROSS JOIN proof_authors p WHERE (SELECT count(*) FROM proof_authors)=1
 AND p.identity IS NOT NULL AND p.revision>0 AND EXISTS(SELECT 1 FROM json_each(m.typed_ids) WHERE value='$') AND json_type(v.doc_json,'$._publicDetailRevision')='integer' AND json_extract(v.doc_json,'$._publicDetailRevision')>0`

func (r Reader) Revision(ctx context.Context, id int64) (publicdetail.Version, bool, error) {
	db, err := r.DB.Runner(ctx)
	var v publicdetail.Version
	if err != nil {
		return v, false, err
	}
	err = db.QueryRowContext(ctx, r.proven()+"SELECT m.identity,m.revision,p.identity,p.revision"+proofFrom, id).Scan(&v.Video, &v.VideoRevision, &v.Author, &v.AuthorRevision)
	if err == sql.ErrNoRows {
		return v, false, nil
	}
	return v, err == nil, err
}
func (r Reader) Public(ctx context.Context, id int64, v publicdetail.Version) ([]byte, bool, error) {
	db, err := r.DB.Runner(ctx)
	if err != nil {
		return nil, false, err
	}
	var raw, bad, author []byte
	err = db.QueryRowContext(ctx, r.proven()+"SELECT v.doc_json,v.invalid_feed_fields,p.doc_json"+proofFrom+" AND m.identity=? AND m.revision=? AND p.identity=? AND p.revision=?", id, v.Video, v.VideoRevision, v.Author, v.AuthorRevision).Scan(&raw, &bad, &author)
	if err == sql.ErrNoRows {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	row, err := detailProjection(raw, bad, author)
	if err != nil {
		return nil, false, err
	}
	data, err := json.Marshal(row)
	return data, err == nil, err
}
