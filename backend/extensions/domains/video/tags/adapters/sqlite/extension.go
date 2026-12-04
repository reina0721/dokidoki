package sqlite

import (
	"context"
	"encoding/json"
	store "github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/internal/store/sqlite"
)

type Documents interface {
	UnkeyedBlockTagDocuments(context.Context) ([]json.RawMessage, error)
	BlockTagDocuments(context.Context, []int32) (map[int32][]json.RawMessage, error)
}
type Database interface{ store.Database }

func Bind(db Database) (result Documents, err error) { return store.BlockDocuments{DB: db}, nil }

type Setup = struct {
	ID         string
	Version    int
	Statements []string
}
type SetupSink interface{ AddSetup(Setup) error }

func RegisterSetup(sink SetupSink) error {
	return sink.AddSetup(Setup{ID: "tags", Version: 1, Statements: store.Schema()})
}
