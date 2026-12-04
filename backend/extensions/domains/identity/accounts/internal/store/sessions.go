package store

import (
	"context"
	"errors"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/credentials"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/identifier"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

type sessionDoc struct {
	SessionID  string `bson:"sessionId"`
	AccountID  string `bson:"accountId"`
	UID        int64  `bson:"uid"`
	TokenHash  string `bson:"tokenHash"`
	UserAgent  string `bson:"userAgent,omitempty"`
	CreatedAt  int64  `bson:"createdAt"`
	LastSeenAt int64  `bson:"lastSeenAt"`
	ExpiresAt  int64  `bson:"expiresAt"`
	RevokedAt  *int64 `bson:"revokedAt,omitempty"`
}

func (s *Store) sessions() *mongo.Collection {
	return dbconn.Database(s.db).Collection("user_sessions", options.Collection().SetReadPreference(readpref.Primary()))
}

// CreateSession stores a hashed multi-device session row and returns its UUIDv7 sessionId.
func (s *Store) CreateSession(ctx context.Context, accountID string, uid int64, rawToken, userAgent string, now, expiresAt int64) (string, error) {
	sessionID, err := identifier.NewAccountID()
	if err != nil {
		return "", err
	}
	doc := sessionDoc{
		SessionID:  sessionID,
		AccountID:  accountID,
		UID:        uid,
		TokenHash:  credentials.HashSessionToken(rawToken),
		UserAgent:  userAgent,
		CreatedAt:  now,
		LastSeenAt: now,
		ExpiresAt:  expiresAt,
	}
	if _, err := s.sessions().InsertOne(ctx, doc); err != nil {
		return "", err
	}
	return sessionID, nil
}

// ResolveSession verifies a raw opaque session token against user_sessions.
func (s *Store) ResolveSession(ctx context.Context, rawToken string) (access.Principal, bool, error) {
	if rawToken == "" {
		return access.Principal{}, false, nil
	}
	tokenHash := credentials.HashSessionToken(rawToken)
	now := time.Now().UnixMilli()
	var doc sessionDoc
	err := s.sessions().FindOne(ctx, bson.M{
		"tokenHash": tokenHash,
		"revokedAt": nil,
		"expiresAt": bson.M{"$gt": now},
	}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return access.Principal{}, false, nil
	}
	if err != nil {
		return access.Principal{}, false, err
	}
	return access.Principal{
		AccountID: doc.AccountID,
		UID:       doc.UID,
		SessionID: doc.SessionID,
	}, true, nil
}

// RevokeSession marks one device session revoked.
func (s *Store) RevokeSession(ctx context.Context, sessionID string, now int64) error {
	if sessionID == "" {
		return nil
	}
	_, err := s.sessions().UpdateOne(ctx,
		bson.M{"sessionId": sessionID, "revokedAt": nil},
		bson.M{"$set": bson.M{"revokedAt": now}},
	)
	return err
}

// RevokeAllSessions revokes every active session for accountID except optional exceptSessionID.
func (s *Store) RevokeAllSessions(ctx context.Context, accountID, exceptSessionID string, now int64) error {
	if accountID == "" {
		return nil
	}
	filter := bson.M{"accountId": accountID, "revokedAt": nil}
	if exceptSessionID != "" {
		filter["sessionId"] = bson.M{"$ne": exceptSessionID}
	}
	_, err := s.sessions().UpdateMany(ctx, filter, bson.M{"$set": bson.M{"revokedAt": now}})
	return err
}
