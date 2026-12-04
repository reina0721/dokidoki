package mongo

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/internal/playback"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/internal/store/mongo"
)

type Database = persistence.Database
type Documents = persistence.Documents

type PageInputs struct {
	Incoming persistence.Incoming

	Database  Database
	Documents Documents
	Blocking  persistence.Policy
}

func BindPage(in PageInputs) (result api.PageReader, err error) {
	return persistence.Page{Legacy: persistence.List{DB: in.Database, Adapter: in.Documents, Incoming: in.Incoming, Policy: in.Blocking}}, nil
}

type StoreInputs struct {
	Database Database
}

type WriteStore interface{ playback.Store }

func BindStore(in StoreInputs) (store WriteStore, err error) {
	return persistence.Writer{DB: in.Database}, nil
}
