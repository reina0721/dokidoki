package posting

import (
	"context"
	"database/sql"
	"errors"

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
type Authors struct{ DB Database }

const numericID = "json_type(doc_json,'$.videoId') IN ('integer','real')"

func Schema() []string {
	return []string{"CREATE INDEX videos_posting_numeric_id ON videos(json_extract(doc_json,'$.videoId'),compat_ordinal) WHERE " + numericID}
}
func (s Authors) PostingAuthor(ctx context.Context, videoID float64) (string, error) {
	db, err := s.DB.Runner(ctx)
	if err != nil {
		return "", err
	}
	var author string
	err = db.QueryRowContext(ctx, "SELECT uploader_uuid FROM videos WHERE "+numericID+" AND json_extract(doc_json,'$.videoId')=? ORDER BY compat_ordinal LIMIT 1", videoID).Scan(&author)
	if errors.Is(err, sql.ErrNoRows) {
		return "", api.ErrNotFound
	}
	return author, err
}
