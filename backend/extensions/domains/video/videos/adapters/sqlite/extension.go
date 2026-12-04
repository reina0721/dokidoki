package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store/sqlite/feed"
)

type FeedSource interface{ FeedVideoSourceV1() string }

type Runner = interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}
type Database interface {
	Runner(context.Context) (Runner, error)
}

func BindFeedSource(db Database) (result FeedSource, err error) {
	if db == nil {
		return nil, errors.New("missing video projection source")
	}
	return feed.Source{}, nil
}

type Setup = struct {
	ID         string
	Version    int
	Statements []string
}
type SetupSink interface{ AddSetup(Setup) error }

func RegisterFeedSetup(sink SetupSink) error {
	return sink.AddSetup(Setup{ID: "videos-feed-v1", Version: 1, Statements: feed.Schema()})
}
