package danmaku

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/internal/httpapi"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/internal/playback"
)

type Input = playback.Input
type PageReader = api.PageReader
type WriteStore = playback.Store
type RouteInputs struct {
	Clock         clock.Source
	Routes        transport.Routes
	Store         WriteStore
	Page          PageReader
	Accounts      playback.Accounts
	PostingAuthor playback.Videos
	Blocking      playback.Blocking
	Validation    httpapi.Validator
	Guard         httpapi.Guard
	Cookies       httpapi.Cookies
	JSON          httpapi.JSON
}

func RegisterStoreHTTP(in RouteInputs) error {
	svc := playback.Service{Clock: in.Clock, Store: in.Store, Read: in.Page, Accounts: in.Accounts, Videos: in.PostingAuthor, Blocking: in.Blocking}
	return httpapi.Register(in.Routes, svc, in.Validation, in.Guard, in.Cookies, in.JSON)
}
