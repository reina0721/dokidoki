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
	return registerHTTP(out, p, nil)
}

func BindTimedHTTP(out transport.Routes, db Database, read Reader, accounts Accounts, videos Videos, blocked Blocking, validation Validator, guard Guard, cookies Cookies, json JSON, source clock.Source) error {
	return registerHTTP(out, Ports{db, read, accounts, videos, blocked, validation, guard, cookies, json}, source)
}

func registerHTTP(out transport.Routes, p Ports, source clock.Source) error {
	service := playback.Service{Store: persistence.Writer{Clock: source, DB: p.DB}, Read: p.Read, Accounts: p.Accounts, Videos: p.Videos, Blocking: p.Blocking}
	return httpapi.Register(out, service, p.Validation, p.Guard, p.Cookies, p.JSON)
}
