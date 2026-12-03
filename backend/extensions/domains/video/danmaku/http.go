package danmaku

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/internal/httpapi"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/internal/persistence"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/internal/playback"
)

type Accounts = playback.Accounts
type Videos = playback.Videos
type Blocking = playback.Blocking
type Validator = httpapi.Validator
type Guard = httpapi.Guard
type Cookies = httpapi.Cookies
type JSON = httpapi.JSON

type HTTPInputs struct {
	Routes        transport.Routes
	Database      Database
	Danmaku       Reader
	Accounts      Accounts
	PostingAuthor Videos
	Blocking      Blocking
	Validation    Validator
	Guard         Guard
	Cookies       Cookies
	JSON          JSON
	Clock         clock.Source
}

func BindTimedHTTP(in HTTPInputs) error {
	service := playback.Service{Store: persistence.Writer{Clock: in.Clock, DB: in.Database}, Read: in.Danmaku, Accounts: in.Accounts, Videos: in.PostingAuthor, Blocking: in.Blocking}
	return httpapi.Register(in.Routes, service, in.Validation, in.Guard, in.Cookies, in.JSON)
}

// These registration signatures are used by applications built before clock and entropy injection.
type Ports struct {
	DB         Database
	Read       Reader
	Accounts   Accounts
	Videos     Videos
	Blocking   Blocking
	Validation Validator
	Guard      Guard
	Cookies    Cookies
	JSON       JSON
}

func RegisterHTTP(out transport.Routes, p Ports) error {
	return BindTimedHTTP(HTTPInputs{
		Routes:        out,
		Database:      p.DB,
		Danmaku:       p.Read,
		Accounts:      p.Accounts,
		PostingAuthor: p.Videos,
		Blocking:      p.Blocking,
		Validation:    p.Validation,
		Guard:         p.Guard,
		Cookies:       p.Cookies,
		JSON:          p.JSON,
	})
}
