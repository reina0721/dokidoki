//go:build !dokidoki_independent_store

package videos

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/httpapi"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/persistence"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publication"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/read"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"log/slog"
)

type Indexes = persistence.Indexes
type Setup = struct {
	ID       string
	Order    int
	Suborder int
	Ensure   func(context.Context, *mongo.Database) error
}
type SetupSink interface{ AddSetup(Setup) error }

type SetupInputs struct {
	Setups  SetupSink
	Indexes Indexes
}

func RegisterSetup(in SetupInputs) error {
	indexes := in.Indexes

	return in.Setups.AddSetup(Setup{ID: "video-management", Order: 50, Ensure: func(ctx context.Context, db *mongo.Database) error {
		return persistence.EnsureIndexes(ctx, db, indexes)
	}})
}

type Database = persistence.Database
type Documents = persistence.Documents
type Profiles = persistence.Profiles
type Blocking = persistence.Blocking

type ProjectionOutputs struct {
	Feed    api.FeedSource
	History api.HistorySource
}

func BindProjections() (result ProjectionOutputs, bindErr error) {
	p := persistence.Projections{}
	return ProjectionOutputs{Feed: p, History: p}, nil
}

func RegisterProjections() (api.FeedSource, api.HistorySource, error) {
	out, err := BindProjections()
	return out.Feed, out.History, err
}

func RegisterSubject(database Database) (result api.PostingAuthor, bindErr error) {
	return persistence.Authors{DB: database}, nil
}

type ReadInputs struct {
	Database  Database
	Documents Documents
	Rules     persistence.ContentRules
}

func RegisterRead(in ReadInputs) (result api.Views, err error) {
	return persistence.Reader{DB: in.Database, Docs: in.Documents, Profiles: persistence.ProfileJoins{}, Blocking: persistence.HomePolicy{Rules: in.Rules}}, nil
}

type Subjects = persistence.Accounts
type UploaderProfiles = persistence.UploaderProfiles
type Following = read.Following
type BlockRelations = read.BlockRelations
type History = read.History
type Votes = read.Votes
type Cookies = httpapi.VideoCookies
type Codec = httpapi.VideoCodec
type Queue = publication.Queue
type TagSnapshots = publication.Snapshots
type IndexIntents = publication.Intents
type Validator = publication.Validator
type ManagementGuard = httpapi.ManagementGuard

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

// Sequence allocates a supported KVID in the caller's transaction.
type Sequence interface {
	AllocateVideoID(context.Context) (int64, error)
}

type ManagementHTTPInputs struct {
	Routes       transport.Routes
	Database     Database
	Documents    Documents
	Transactions transaction.Transactor
	Accounts     Subjects
	Profiles     UploaderProfiles
	ReviewQueue  Queue
	Tags         TagSnapshots
	Index        publication.Index
	Validation   Validator
	Logger       *slog.Logger
	Guard        ManagementGuard
	Cookies      Cookies
	JSON         Codec
	Audit        audit.Recorder
	Clock        clock.Source
	IndexIntents IndexIntents
}

func BindReliableManagement(in ManagementHTTPInputs) error {
	writes := persistence.Writer{Clock: in.Clock, IDs: persistence.VideoIDs{DB: in.Database}, DB: in.Database, Docs: in.Documents, Tx: in.Transactions, Accounts: in.Accounts, Profiles: in.Profiles}
	return BindManagementRoutes(ManagementInputs{Writes: writes, Routes: in.Routes, ReviewQueue: in.ReviewQueue, Tags: in.Tags, Index: in.Index, Validation: in.Validation, Logger: in.Logger, Guard: in.Guard, Cookies: in.Cookies, JSON: in.JSON, Audit: in.Audit, Clock: in.Clock, IndexIntents: in.IndexIntents})
}

// These registration signatures are used by applications built before clock and entropy injection.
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

type ManagementDeps struct {
	DB        Database
	Docs      Documents
	Tx        transaction.Transactor
	Accounts  Subjects
	Profiles  UploaderProfiles
	Queue     Queue
	Tags      TagSnapshots
	Index     IndexWriter
	Validator Validator
	Log       *slog.Logger
	Guard     ManagementGuard
	Cookies   Cookies
	Codec     Codec
}

func RegisterManagementHTTP(routes transport.Routes, d ManagementDeps) error {
	return BindReliableManagement(ManagementHTTPInputs{
		Routes:       routes,
		Database:     d.DB,
		Documents:    d.Docs,
		Transactions: d.Tx,
		Accounts:     d.Accounts,
		Profiles:     d.Profiles,
		ReviewQueue:  d.Queue,
		Tags:         d.Tags,
		Index:        legacyProjection(d.Index),
		Validation:   d.Validator,
		Logger:       d.Log,
		Guard:        d.Guard,
		Cookies:      d.Cookies,
		JSON:         d.Codec,
	})
}

func BindManagementHTTP(routes transport.Routes, db Database, docs Documents, tx transaction.Transactor,
	accounts Subjects, profiles UploaderProfiles, queue Queue, tags TagSnapshots, index IndexWriter, validator Validator,
	log *slog.Logger, guard ManagementGuard, cookies Cookies, codec Codec, recorder audit.Recorder) error {
	return BindManagementSources(routes, db, docs, tx, accounts, profiles, queue, tags, index, validator, log, guard, cookies, codec, recorder, nil, nil)
}

func BindManagementSources(routes transport.Routes, db Database, docs Documents, tx transaction.Transactor,
	accounts Subjects, profiles UploaderProfiles, queue Queue, tags TagSnapshots, index IndexWriter, validator Validator,
	log *slog.Logger, guard ManagementGuard, cookies Cookies, codec Codec, recorder audit.Recorder, sequence Sequence, source clock.Source) error {
	if sequence == nil {
		sequence = persistence.VideoIDs{DB: db}
	}
	writes := persistence.Writer{Clock: source, IDs: sequence, DB: db, Docs: docs, Tx: tx, Accounts: accounts, Profiles: profiles}
	service := publication.Service{Clock: source, Writes: writes, Queue: queue, Index: legacyProjection(index), Validation: validator, Tags: tags, NewPartID: persistence.NewPartID, Log: log, Audit: recorder}
	return (httpapi.ManagementHandlers{Service: service, Guard: guard, Cookies: cookies, JSON: codec}).Register(routes)
}

type WriterInputs struct {
	Database     Database
	Documents    Documents
	Transactions transaction.Transactor
	Accounts     Subjects
	Profiles     interface {
		HasUploader(context.Context, string) (bool, error)
	}
	Clock clock.Source
}

func BindWriter(in WriterInputs) (result api.Publication, err error) {
	w := persistence.Writer{Clock: in.Clock, IDs: persistence.VideoIDs{DB: in.Database}, DB: in.Database, Docs: in.Documents, Tx: in.Transactions, Accounts: in.Accounts, Profiles: uploaderPresence{in.Profiles}}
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
