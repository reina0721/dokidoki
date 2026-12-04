package danmaku

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	persistence "github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

type PageInputs struct {
	Connection dbconn.Connection
	Blocking   persistence.Policy
}

func BindPage(in PageInputs) (result PageReader, err error) {
	return persistence.NewPage(in.Connection, in.Blocking), nil
}

type StoreInputs struct {
	Connection dbconn.Connection
	Clock      clock.Source
}

func BindStore(in StoreInputs) (store WriteStore, err error) {
	return persistence.Writer{DB: in.Connection, Clock: in.Clock}, nil
}
