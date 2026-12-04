package store

import (
	"context"
	"errors"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

type document struct {
	UUID            string   `bson:"UUID" json:"-"`
	UID             *int64   `bson:"uid" json:"-"`
	Email           string   `bson:"email" json:"-"`
	EmailLower      string   `bson:"emailLowerCase" json:"-"`
	Password        string   `bson:"passwordHashHash" json:"-"`
	PasswordHint    *string  `bson:"passwordHint,omitempty" json:"-"`
	Token           string   `bson:"token" json:"-"`
	Hint            string   `bson:"userDataBootstrapHint" json:"-"`
	Roles           []string `bson:"roles" json:"-"`
	Factor          string   `bson:"authenticatorType" json:"-"`
	Created         int64    `bson:"userCreateDateTime" json:"-"`
	PasswordUpdated int64    `bson:"passwordUpdateDateTime" json:"-"`
	Edited          int64    `bson:"editDateTime" json:"-"`
	Version         int      `bson:"__v" json:"-"`
}

type Database = dbconn.Connection

type Store struct {
	db Database
	tx transaction.Transactor
}

func New(db Database, tx transaction.Transactor) *Store {
	return &Store{db: db, tx: tx}
}
func (s *Store) accounts() *mongo.Collection {
	return dbconn.Database(s.db).Collection("user-auths", options.Collection().SetReadPreference(readpref.Primary()))
}

func (s *Store) EmailExists(ctx context.Context, email string) (bool, error) {
	err := s.accounts().FindOne(ctx, bson.M{"emailLowerCase": strings.ToLower(email)}, options.FindOne().SetProjection(bson.M{"_id": 1})).Err()
	if errors.Is(err, mongo.ErrNoDocuments) {
		return false, nil
	}
	return err == nil, err
}

func (s *Store) ByEmail(ctx context.Context, email string) (api.Credentials, error) {
	var account document
	err := s.accounts().FindOne(ctx, bson.M{"emailLowerCase": strings.ToLower(email)}).Decode(&account)
	return api.Credentials(account), normalizeMissing(err)
}

func (s *Store) BySession(ctx context.Context, uuid, token string) (api.Credentials, error) {
	if uuid == "" || token == "" {
		return api.Credentials{}, absentAccount{mongo.ErrNoDocuments}
	}
	var account document
	err := s.accounts().FindOne(ctx, bson.M{"UUID": uuid, "token": token}).Decode(&account)
	return api.Credentials(account), normalizeMissing(err)
}

func (s *Store) NextUID(ctx context.Context) (int64, error) {
	if err := s.requireTransaction(ctx); err != nil {
		return 0, err
	}
	var next struct {
		UID int64 `bson:"sequenceValue"`
	}
	opts := options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After)
	err := dbconn.Database(s.db).Collection("sequence-values").FindOneAndUpdate(ctx,
		bson.M{"_id": "user"}, bson.M{"$inc": bson.M{"sequenceValue": 1}}, opts).Decode(&next)
	return next.UID, err
}
func (s *Store) InsertAccount(ctx context.Context, a api.Credentials) error {
	if err := s.requireTransaction(ctx); err != nil {
		return err
	}
	_, err := s.accounts().InsertOne(ctx, document(a))
	return err
}
