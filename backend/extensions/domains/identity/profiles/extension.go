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

func RegisterSetups(out SetupSink, indexes Indexes) error {
	return out.AddSetup(Setup{ID: "profiles", Order: 20, Suborder: 1, Ensure: store.Ensure(indexes)})
}

func RegisterSeed(database Database) (api.Registration, error) {
	return store.Registration{Database: database}, nil
}

func RegisterNames(database Database) (api.Names, error) {
	return store.Names{Database: database}, nil
}

func RegisterRead(database Database, adapter Documents) (api.Projection, error) {
	return store.Projection{Database: database, Adapter: adapter}, nil
}

func RegisterRelationshipPrivacy(database Database) (api.RelationshipPrivacy, error) {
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
	return BindHTTP(out, database, documents, subjects, hints, blocking, following, accounts, invitations, decisions, cookies, codec, names, nil)
}

func BindHTTP(out transport.Routes, database Database, documents Documents, subjects Accounts, hints Bootstrap, blocking Blocking, following Following, accounts AccountProjection, invitations InvitationProjection, decisions Decisions, cookies Cookies, codec JSON, names api.Names, recorder audit.Recorder) error {
	return BindPolicyHTTP(out, database, documents, subjects, hints, blocking, following, accounts, invitations, decisions, cookies, codec, names, recorder, nil)
}

func BindPolicyHTTP(out transport.Routes, database Database, documents Documents, subjects Accounts, hints Bootstrap, blocking Blocking, following Following, accounts AccountProjection, invitations InvitationProjection, decisions Decisions, cookies Cookies, codec JSON, names api.Names, recorder audit.Recorder, policy admission.Policy) error {
	return BindSources(out, database, documents, subjects, hints, blocking, following, accounts, invitations, decisions, cookies, codec, names, recorder, policy, nil, nil)
}

func BindSources(out transport.Routes, database Database, documents Documents, subjects Accounts, hints Bootstrap, blocking Blocking, following Following, accounts AccountProjection, invitations InvitationProjection, decisions Decisions, cookies Cookies, codec JSON, names api.Names, recorder audit.Recorder, policy admission.Policy, wall clock.Source, random entropy.Generator) error {
	records := &store.Profiles{Clock: wall, Database: database, Adapter: documents, Accounts: subjects, Blocking: blocking, Following: following, AuthFields: accounts, Invitations: invitations}
	profiles := profile.Service{Clock: wall, Store: records, Accounts: subjects, Names: names}
	h := httpapi.Handlers{
		Audit: recorder, Policy: policy,
		Profile: profiles, Settings: settings.Service{Clock: wall, Policy: policy, Store: records, Accounts: subjects},
		Review:    review.Service{Clock: wall, Random: random, Store: records, Accounts: subjects, Names: profiles, Bootstrap: hints},
		Decisions: decisions, Cookies: cookies, JSON: codec,
	}
	return h.Register(out)
}
