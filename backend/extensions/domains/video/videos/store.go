package videos

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/httpapi"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publicdetail"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/read"
	persistence "github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

func RegisterSubject(connection dbconn.Connection) (result api.PostingAuthor, bindErr error) {
	return persistence.Authors{DB: connection}, nil
}

type DetailSettings = publicdetail.Settings

func LoadDetail(ctx context.Context, cfg config.Section) (DetailSettings, error) {
	return publicdetail.Load(ctx, cfg)
}

type ReadInputs struct {
	Units      spi.UnitSink
	Settings   DetailSettings
	Observer   telemetry.Observer
	Connection dbconn.Connection
	Rules      persistence.ContentRules
}

func RegisterRead(in ReadInputs) (result api.Views, err error) {
	strict := persistence.NewReader(in.Connection, in.Rules)
	if !in.Settings.Enabled() {
		if in.Units != nil {
			return strict, in.Units.Add(host.Unit{ID: "domains.videos.read"})
		}
		return strict, nil
	}
	if in.Units == nil {
		return nil, errors.New("shared video detail requires a task owner")
	}
	shared := publicdetail.New(strict, persistence.PublicDetails{Reader: strict}, in.Settings, in.Observer)
	return shared, in.Units.Add(shared.Unit())
}

type Subjects = persistence.Accounts
type Following = read.Following
type BlockRelations = read.BlockRelations
type History = read.History
type Votes = read.Votes
type Cookies = httpapi.VideoCookies
type Codec = httpapi.VideoCodec
type ReadHTTPInputs struct {
	Routes    transport.Routes
	Videos    api.Reader
	Accounts  Subjects
	Following Following
	Blocking  BlockRelations
	History   History
	Votes     Votes
	Search    read.SearchIndex
	Cookies   Cookies
	JSON      Codec
	Admission admission.Policy
	Clock     clock.Source
}

func BindTimedRead(in ReadHTTPInputs) error {
	service := read.Service{Clock: in.Clock, Store: in.Videos, Accounts: persistence.AccountLookup{Accounts: in.Accounts}, Following: in.Following, Blocking: in.Blocking, History: in.History, Votes: in.Votes, SearchIndex: in.Search, Admission: in.Admission}
	return (httpapi.ReadHandlers{Service: service, Cookies: in.Cookies, JSON: in.JSON}).Register(in.Routes)
}

type QueryDeps struct {
	Rows      api.Reader
	Accounts  Subjects
	Following Following
	Blocking  BlockRelations
	History   History
	Votes     Votes
	Search    SearchIndex
	Cookies   Cookies
	Codec     Codec
}

func RegisterReadHTTP(routes transport.Routes, d QueryDeps) error {
	return BindTimedRead(ReadHTTPInputs{
		Routes:    routes,
		Videos:    d.Rows,
		Accounts:  d.Accounts,
		Following: d.Following,
		Blocking:  d.Blocking,
		History:   d.History,
		Votes:     d.Votes,
		Search:    legacySearch(d.Search),
		Cookies:   d.Cookies,
		JSON:      d.Codec,
	})
}

func BindReadHTTP(routes transport.Routes, rows api.Reader, accounts Subjects, following Following, blocking BlockRelations, history History, votes Votes, search SearchIndex, cookies Cookies, codec Codec, policy admission.Policy) error {
	return BindTimedRead(ReadHTTPInputs{
		Routes:    routes,
		Videos:    rows,
		Accounts:  accounts,
		Following: following,
		Blocking:  blocking,
		History:   history,
		Votes:     votes,
		Search:    legacySearch(search),
		Cookies:   cookies,
		JSON:      codec,
		Admission: policy,
	})
}

type WriterInputs struct {
	References   persistence.AssetReferences
	Connection   dbconn.Connection
	Transactions transaction.Transactor
	Accounts     Subjects
	Profiles     interface {
		HasUploader(context.Context, string) (bool, error)
	}
	Clock clock.Source
}

func BindWriter(in WriterInputs) (result api.Publication, err error) {
	w := persistence.NewWriter(in.Connection, in.Transactions, in.References, in.Accounts, uploaderPresence{in.Profiles}, in.Clock)
	return struct{ api.Publication }{w}, nil
}

type uploaderPresence struct {
	source interface {
		HasUploader(context.Context, string) (bool, error)
	}
}

func (p uploaderPresence) CheckUploader(ctx context.Context, uuid string) error {
	found, err := p.source.HasUploader(ctx, uuid)
	if err != nil {
		return err
	}
	if !found {
		return api.ErrNotFound
	}
	return nil
}
