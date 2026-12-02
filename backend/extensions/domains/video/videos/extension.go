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

func RegisterSetup(out SetupSink, indexes Indexes) error {
	return out.AddSetup(Setup{ID: "video-management", Order: 50, Ensure: func(ctx context.Context, db *mongo.Database) error {
		return persistence.EnsureIndexes(ctx, db, indexes)
	}})
}

type Database = persistence.Database
type Documents = persistence.Documents
type Profiles = persistence.Profiles
type Blocking = persistence.Blocking

func RegisterProjections() (api.FeedSource, api.HistorySource, error) {
	p := persistence.Projections{}
	return p, p, nil
}

func RegisterSubject(database Database) (api.PostingAuthor, error) {
	return read.Authors{DB: database}, nil
}

func RegisterRead(database Database, docs Documents, profiles Profiles, blocking Blocking) (api.Reader, error) {
	return persistence.Reader{DB: database, Docs: docs, Profiles: profiles, Blocking: blocking}, nil
}

type Subjects = persistence.Accounts
type UploaderProfiles = persistence.UploaderProfiles
type Following = read.Following
type BlockRelations = read.BlockRelations
type History = read.History
type Votes = read.Votes
type SearchIndex = read.SearchIndex
type Cookies = httpapi.VideoCookies
type Codec = httpapi.VideoCodec
type Queue = publication.Queue
type TagSnapshots = publication.Snapshots
type IndexWriter = publication.Index
type IndexIntents = publication.Intents
type Validator = publication.Validator
type ManagementGuard = httpapi.ManagementGuard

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
	return registerReadHTTP(routes, d, nil, nil)
}

func BindReadHTTP(routes transport.Routes, rows api.Reader, accounts Subjects, following Following, blocking BlockRelations, history History, votes Votes, search SearchIndex, cookies Cookies, codec Codec, policy admission.Policy) error {
	return BindTimedRead(routes, rows, accounts, following, blocking, history, votes, search, cookies, codec, policy, nil)
}

func BindTimedRead(routes transport.Routes, rows api.Reader, accounts Subjects, following Following, blocking BlockRelations, history History, votes Votes, search SearchIndex, cookies Cookies, codec Codec, policy admission.Policy, source clock.Source) error {
	return registerReadHTTP(routes, QueryDeps{rows, accounts, following, blocking, history, votes, search, cookies, codec}, policy, source)
}

func registerReadHTTP(routes transport.Routes, d QueryDeps, policy admission.Policy, source clock.Source) error {
	service := read.Service{Clock: source, Store: d.Rows, Accounts: persistence.AccountLookup{Accounts: d.Accounts}, Following: d.Following, Blocking: d.Blocking, History: d.History, Votes: d.Votes, SearchIndex: d.Search, Admission: policy}
	return (httpapi.ReadHandlers{Service: service, Cookies: d.Cookies, JSON: d.Codec}).Register(routes)
}

type Sequence = persistence.Sequence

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
	return registerManagement(routes, d, nil, nil, nil, nil)
}

func BindManagementHTTP(routes transport.Routes, db Database, docs Documents, tx transaction.Transactor,
	accounts Subjects, profiles UploaderProfiles, queue Queue, tags TagSnapshots, index IndexWriter, validator Validator,
	log *slog.Logger, guard ManagementGuard, cookies Cookies, codec Codec, recorder audit.Recorder) error {
	return BindManagementSources(routes, db, docs, tx, accounts, profiles, queue, tags, index, validator, log, guard, cookies, codec, recorder, nil, nil)
}

func BindManagementSources(routes transport.Routes, db Database, docs Documents, tx transaction.Transactor,
	accounts Subjects, profiles UploaderProfiles, queue Queue, tags TagSnapshots, index IndexWriter, validator Validator,
	log *slog.Logger, guard ManagementGuard, cookies Cookies, codec Codec, recorder audit.Recorder, sequence Sequence, source clock.Source) error {
	return BindReliableManagement(routes, db, docs, tx, accounts, profiles, queue, tags, index, validator, log, guard, cookies, codec, recorder, sequence, source, nil)
}

func BindReliableManagement(routes transport.Routes, db Database, docs Documents, tx transaction.Transactor,
	accounts Subjects, profiles UploaderProfiles, queue Queue, tags TagSnapshots, index IndexWriter, validator Validator,
	log *slog.Logger, guard ManagementGuard, cookies Cookies, codec Codec, recorder audit.Recorder, sequence Sequence, source clock.Source, intents IndexIntents) error {
	return registerManagement(routes, ManagementDeps{DB: db, Docs: docs, Tx: tx, Accounts: accounts, Profiles: profiles,
		Queue: queue, Tags: tags, Index: index, Validator: validator, Log: log, Guard: guard, Cookies: cookies, Codec: codec}, recorder, sequence, source, intents)
}

func registerManagement(routes transport.Routes, d ManagementDeps, recorder audit.Recorder, sequence Sequence, source clock.Source, intents IndexIntents) error {
	writes := persistence.Writer{Clock: source, Sequence: persistence.SequenceFor(sequence), DB: d.DB, Docs: d.Docs, Tx: d.Tx, Accounts: d.Accounts, Profiles: d.Profiles}
	service := publication.Service{Intents: intents, Clock: source, Writes: writes, Queue: d.Queue, Index: d.Index, Validation: d.Validator, Tags: d.Tags, NewPartID: persistence.NewPartID, Log: d.Log}
	return (httpapi.ManagementHandlers{Service: service, Guard: d.Guard, Cookies: d.Cookies, JSON: d.Codec, Audit: recorder}).Register(routes)
}
