package profiles

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/identity"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/profile"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/review"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/settings"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/store"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Setup = struct {
	ID       string
	Order    int
	Suborder int
	Ensure   func(context.Context, *mongo.Database) error
}
type SetupSink interface{ AddSetup(Setup) error }
type Indexes = store.Indexes
type Database = store.Source

type SetupInputs struct {
	Setups  SetupSink
	Indexes Indexes
}

func RegisterSetups(in SetupInputs) error {
	return in.Setups.AddSetup(Setup{ID: "profiles", Order: 20, Suborder: 1, Ensure: store.Ensure(in.Indexes)})
}

func RegisterSeed(database Database) (result api.Registration, err error) {
	return store.Registration{Database: database}, nil
}

func RegisterNames(database Database) (result api.Names, err error) {
	return store.Names{Database: database}, nil
}

type ReadInputs struct {
	Database  Database
	Documents Documents
}

func BindRead(in ReadInputs) (result api.Projection, err error) {
	return store.Projection{Database: in.Database, Adapter: in.Documents}, nil
}

func RegisterRead(database Database, adapter Documents) (api.Projection, error) {
	return BindRead(ReadInputs{
		Database:  database,
		Documents: adapter,
	})
}

func RegisterRelationshipPrivacy(database Database) (result api.RelationshipPrivacy, err error) {
	return store.RelationshipPrivacy{Database: database}, nil
}

type Documents = store.Documents
type Accounts = identity.Accounts
type Bootstrap = identity.Bootstrap
type Blocking = identity.Blocking
type Following = identity.Following
type AccountProjection = store.AccountProjection
type InvitationProjection = store.InvitationProjection
type Decisions = httpapi.Decisions
type Cookies = httpapi.Cookies
type JSON = httpapi.JSON

func RegisterHTTP(out transport.Routes, database Database, documents Documents, subjects Accounts, hints Bootstrap, blocking Blocking, following Following, accounts AccountProjection, invitations InvitationProjection, decisions Decisions, cookies Cookies, codec JSON, names api.Names) error {
	return BindSources(HTTPInputs{Routes: out, Database: database, Documents: documents, Subjects: subjects, Bootstrap: hints, Blocking: blocking, Following: following, AccountProjection: accounts, InvitationProjection: invitations, Decisions: decisions, Cookies: cookies, JSON: codec, Names: names})
}

type HTTPInputs struct {
	Routes               transport.Routes
	Database             Database
	Documents            Documents
	Subjects             Accounts
	Bootstrap            Bootstrap
	Blocking             Blocking
	Following            Following
	AccountProjection    AccountProjection
	InvitationProjection InvitationProjection
	Decisions            Decisions
	Cookies              Cookies
	JSON                 JSON
	Names                api.Names
	Audit                audit.Recorder
	Admission            admission.Policy
	Clock                clock.Source
	Random               entropy.Generator
}

func BindSources(in HTTPInputs) error {
	records := &store.Profiles{Clock: in.Clock, Database: in.Database, Adapter: in.Documents, Accounts: in.Subjects, Blocking: in.Blocking, Following: in.Following, AuthFields: in.AccountProjection, Invitations: in.InvitationProjection}
	profiles := profile.Service{Clock: in.Clock, Store: records, Accounts: in.Subjects, Names: in.Names}
	h := httpapi.Handlers{
		Audit: in.Audit, Policy: in.Admission,
		Profile: profiles, Settings: settings.Service{Clock: in.Clock, Policy: in.Admission, Store: records, Accounts: in.Subjects},
		Review:    review.Service{Clock: in.Clock, Random: in.Random, Store: records, Accounts: in.Subjects, Names: profiles, Bootstrap: in.Bootstrap},
		Decisions: in.Decisions, Cookies: in.Cookies, JSON: in.JSON,
	}
	return h.Register(in.Routes)
}
