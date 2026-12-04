// Package sqlite binds the profiles owner's relational operations.
package sqlite

import (
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/identity"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/profile"
	store "github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/store/sqlite"
)

type Setup = struct {
	ID         string
	Version    int
	Statements []string
}
type SetupSink interface{ AddSetup(Setup) error }

func RegisterSetup(sink SetupSink) error {
	if err := sink.AddSetup(Setup{ID: "profiles", Version: 1, Statements: store.Schema()}); err != nil {
		return err
	}
	return sink.AddSetup(Setup{ID: "profiles-wire-aliases-v1", Version: 1, Statements: store.AliasSchema()})
}

type Database interface{ store.Database }
type SeedInputs struct {
	Database Database
	Boundary store.Joined
}

func BindSeed(in SeedInputs) (result api.Registration, err error) {
	if in.Database == nil || in.Boundary == nil {
		return nil, errors.New("missing profile registration transaction")
	}
	return store.Store{DB: in.Database, Boundary: in.Boundary}, nil
}
func RegisterNames(database Database) (result api.Names, err error) {
	return store.Store{DB: database}, nil
}
func RegisterRelationshipPrivacy(database Database) (result api.RelationshipPrivacy, err error) {
	return store.Store{DB: database}, nil
}

type OperationInputs struct {
	References   profile.References
	Transactions transaction.Transactor
	Database     Database
	Subjects     identity.Accounts
	Blocking     identity.Blocking
	Following    identity.Following
	Clock        clock.Source
	AccountFacts profile.AccountSource
}
type Operations interface{ profile.Operations }

func BindOperations(in OperationInputs) (result Operations, err error) {
	return store.Store{DB: in.Database, Transactions: in.Transactions, Clock: in.Clock, AccountFacts: in.AccountFacts, Subjects: in.Subjects, Blocking: in.Blocking, Following: in.Following, References: in.References}, nil
}

type CompositeInputs struct {
	Database     Database
	AccountFacts profile.AccountSource
	Invitations  profile.InvitationLinks
	Transactions transaction.Transactor
}

func BindComposite(in CompositeInputs) (result api.Composite, err error) {
	return store.Composite{DB: in.Database, PrivateViews: profile.PrivateViews{Accounts: in.AccountFacts, Invitations: in.Invitations, Tx: in.Transactions, Records: store.Store{DB: in.Database}}}, nil
}

type PublicOutputs struct {
	Sender       api.CommentSender
	Uploader     api.UploaderCheck
	RoleIdentity api.RoleIdentitySource
}

func BindPublic(database Database) (out PublicOutputs, err error) {
	s := store.Store{DB: database}
	return PublicOutputs{Sender: s, Uploader: s, RoleIdentity: s}, nil
}
func BindAssetInspection(db Database) (reader media.Reader, err error) {
	return store.Store{DB: db}, nil
}

type InspectionInputs struct {
	Database Database
	Out      maintenance.InspectionSink
}

func RegisterIndexInspections(in InspectionInputs) error {
	return in.Out.AddInspection((store.Store{DB: in.Database}).Inspection())
}

func RegisterCommunitySetup(sink SetupSink) error {
	return sink.AddSetup(Setup{ID: "profiles-community-v1", Version: 1, Statements: store.CommunitySchema()})
}

func BindCommunitySource(db Database) (result api.CommunitySource, err error) {
	return store.Store{DB: db}, nil
}

func RegisterPublicAuthorSetup(sink SetupSink) error {
	return sink.AddSetup(Setup{ID: "profiles-public-author-v1", Version: 1, Statements: store.PublicAuthorSchema()})
}

func BindPublicAuthorSource(db Database) (result api.PublicAuthorSource, err error) {
	return store.Store{DB: db}, nil
}

func RegisterVideoSetup(sink SetupSink) error {
	return sink.AddSetup(Setup{ID: "profiles-video-v1", Version: 1, Statements: store.VideoSchema()})
}

func BindVideoSource(db Database) (result api.VideoSource, err error) {
	return store.Store{DB: db}, nil
}
func RegisterVideoTagSetup(sink SetupSink) error {
	return sink.AddSetup(Setup{ID: "profiles-video-tag-v1", Version: 1, Statements: store.VideoTagPayloadSchema()})
}
func BindVideoTagPayload(db Database) (result api.VideoTagPayload, err error) {
	return store.Store{DB: db}, nil
}
