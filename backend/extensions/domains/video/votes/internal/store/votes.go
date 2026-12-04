package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type ResolvedVideo = struct {
	VideoUUID       string
	VideoID         int64
	ShortCode       string
	AuthorAccountID string
	AuthorUID       int64
	Published       bool
}

type VideoResolver interface {
	Resolve(ctx context.Context, ref string) (ResolvedVideo, bool, error)
}

type VoteStore struct {
	DB       dbconn.Connection
	Resolver VideoResolver
}

func (s *VoteStore) col() (*mongo.Collection, error) {
	db := dbconn.Database(s.DB)
	if db == nil {
		return nil, errors.New("votes database unavailable")
	}
	return db.Collection("video-votes"), nil
}

func (s *VoteStore) Summary(ctx context.Context, videoUUID, viewerAccountID string) (upvotes, downvotes int64, viewerVote string, err error) {
	col, err := s.col()
	if err != nil {
		return 0, 0, "", err
	}
	upvotes, err = col.CountDocuments(ctx, bson.M{"videoUuid": videoUUID, "direction": api.DirectionUp})
	if err != nil {
		return 0, 0, "", err
	}
	downvotes, err = col.CountDocuments(ctx, bson.M{"videoUuid": videoUUID, "direction": api.DirectionDown})
	if err != nil {
		return 0, 0, "", err
	}
	if viewerAccountID != "" {
		var row struct {
			Direction string `bson:"direction"`
		}
		e := col.FindOne(ctx, bson.M{"videoUuid": videoUUID, "accountId": viewerAccountID}, options.FindOne().SetProjection(bson.M{"direction": 1})).Decode(&row)
		if e == nil {
			viewerVote = row.Direction
		} else if !errors.Is(e, mongo.ErrNoDocuments) {
			return 0, 0, "", e
		}
	}
	return upvotes, downvotes, viewerVote, nil
}

func (s *VoteStore) resolvePublished(ctx context.Context, ref string) (ResolvedVideo, error) {
	if s.Resolver == nil {
		return ResolvedVideo{}, errors.New("video resolver unavailable")
	}
	v, found, err := s.Resolver.Resolve(ctx, ref)
	if err != nil {
		return ResolvedVideo{}, err
	}
	if !found || !v.Published {
		return ResolvedVideo{}, api.ErrVideoNotFound
	}
	return v, nil
}

func (s *VoteStore) Vote(ctx context.Context, videoRef, accountID string, uid int64, direction string, now int64) (api.SummaryResult, error) {
	v, err := s.resolvePublished(ctx, videoRef)
	if err != nil {
		return api.SummaryResult{}, err
	}
	col, err := s.col()
	if err != nil {
		return api.SummaryResult{}, err
	}
	_, err = col.UpdateOne(
		ctx,
		bson.M{"videoUuid": v.VideoUUID, "accountId": accountID},
		bson.M{
			"$set": bson.M{
				"videoId":   v.VideoID,
				"uid":       uid,
				"direction": direction,
				"updatedAt": now,
			},
			"$setOnInsert": bson.M{
				"videoUuid": v.VideoUUID,
				"accountId": accountID,
				"createdAt": now,
			},
		},
		options.UpdateOne().SetUpsert(true),
	)
	if err != nil {
		return api.SummaryResult{}, err
	}
	up, down, mine, err := s.Summary(ctx, v.VideoUUID, accountID)
	if err != nil {
		return api.SummaryResult{}, err
	}
	return api.SummaryResult{VideoUUID: v.VideoUUID, VideoID: v.VideoID, Upvotes: up, Downvotes: down, ViewerVote: mine}, nil
}

func (s *VoteStore) RemoveVote(ctx context.Context, videoRef, accountID string) error {
	v, err := s.resolvePublished(ctx, videoRef)
	if err != nil {
		return err
	}
	col, err := s.col()
	if err != nil {
		return err
	}
	_, err = col.DeleteOne(ctx, bson.M{"videoUuid": v.VideoUUID, "accountId": accountID})
	return err
}
