package feed

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/internal/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/internal/projection"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

type PageReader = content.Reader

type PageInputs struct{ Database dbconn.Connection }

func BindPage(in PageInputs) (result PageReader, err error) {
	return projection.New(in.Database), nil
}
