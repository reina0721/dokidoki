package mongo

import (
	"context"
	"encoding/json"
	store "github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/internal/store/mongo"
)

type Documents interface {
	UnkeyedBlockTagDocuments(context.Context) ([]json.RawMessage, error)
	BlockTagDocuments(context.Context, []int32) (map[int32][]json.RawMessage, error)
}
type Inputs struct {
	Database  store.Database
	Documents store.Documents
}

func Bind(in Inputs) (result Documents, err error) {
	return store.BlockDocuments{DB: in.Database, Documents: in.Documents}, nil
}
