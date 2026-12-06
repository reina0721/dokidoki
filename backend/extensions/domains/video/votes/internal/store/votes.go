package store

import (
	"context"
	"errors"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

const (
	summaryCacheName       = "votes-summary"
	summaryCacheTTL        = 5 * time.Second
	summaryCacheMaxEntries = 8192
	summaryCacheMaxBytes   = 4 << 20
	maxVoteUpsertRetries   = 4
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

type BlockRelations interface {
	BlockRelations(context.Context, string, string, int64) (bool, bool, bool, error)
}

type VoteCounts struct {
	Upvotes   int64
	Downvotes int64
}

type VoteStore struct {
	DB           dbconn.Connection
	Resolver     VideoResolver
	Relations    BlockRelations
	summaryCache hotcache.Namespace
}

func NewVoteStore(conn dbconn.Connection, resolver VideoResolver, relations BlockRelations, factory hotcache.Factory) (*VoteStore, error) {
	var ns hotcache.Namespace
	if factory != nil {
		var err error
		ns, err = factory.Namespace(hotcache.Spec{
			Name:       summaryCacheName,
			MaxEntries: summaryCacheMaxEntries,
			MaxBytes:   summaryCacheMaxBytes,
			DefaultTTL: summaryCacheTTL,
		})
		if err != nil {
			return nil, err
		}
	}
	return &VoteStore{
		DB:           conn,
		Resolver:     resolver,
		Relations:    relations,
		summaryCache: ns,
	}, nil
}

func (s *VoteStore) database() (*mongo.Database, error) {
	db := dbconn.Database(s.DB)
	if db == nil {
		return nil, errors.New("votes database unavailable")
	}
	return db, nil
}

func (s *VoteStore) votesWrite() (*mongo.Collection, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	return db.Collection("video-votes", options.Collection().SetReadPreference(readpref.Primary())), nil
}

func (s *VoteStore) votesRead() (*mongo.Collection, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	return db.Collection("video-votes", options.Collection().SetReadPreference(readpref.SecondaryPreferred())), nil
}

func (s *VoteStore) countersWrite() (*mongo.Collection, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	return db.Collection("video-vote-counters", options.Collection().SetReadPreference(readpref.Primary())), nil
}

func (s *VoteStore) countersRead() (*mongo.Collection, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	return db.Collection("video-vote-counters", options.Collection().SetReadPreference(readpref.SecondaryPreferred())), nil
}

func (s *VoteStore) loadCounts(ctx context.Context, videoUUID string, primary bool) (VoteCounts, error) {
	var counters, votes *mongo.Collection
	var err error
	if primary {
		counters, err = s.countersWrite()
	} else {
		counters, err = s.countersRead()
	}
	if err != nil {
		return VoteCounts{}, err
	}
	var doc struct {
		Upvotes   int64 `bson:"upvotes"`
		Downvotes int64 `bson:"downvotes"`
	}
	err = counters.FindOne(ctx, bson.M{"_id": videoUUID}).Decode(&doc)
	if err == nil {
		if doc.Upvotes < 0 {
			doc.Upvotes = 0
		}
		if doc.Downvotes < 0 {
			doc.Downvotes = 0
		}
		return VoteCounts{Upvotes: doc.Upvotes, Downvotes: doc.Downvotes}, nil
	}
	if !errors.Is(err, mongo.ErrNoDocuments) {
		return VoteCounts{}, err
	}
	if primary {
		votes, err = s.votesWrite()
	} else {
		votes, err = s.votesRead()
	}
	if err != nil {
		return VoteCounts{}, err
	}
	up, err := votes.CountDocuments(ctx, bson.M{"videoUuid": videoUUID, "direction": api.DirectionUp})
	if err != nil {
		return VoteCounts{}, err
	}
	down, err := votes.CountDocuments(ctx, bson.M{"videoUuid": videoUUID, "direction": api.DirectionDown})
	if err != nil {
		return VoteCounts{}, err
	}
	return VoteCounts{Upvotes: up, Downvotes: down}, nil
}

func (s *VoteStore) Summary(ctx context.Context, videoUUID, viewerAccountID string) (upvotes, downvotes int64, viewerVote string, err error) {
	var counts VoteCounts
	if s.summaryCache != nil && videoUUID != "" {
		counts, err = hotcache.Load(ctx, s.summaryCache, videoUUID, func(loadCtx context.Context) (VoteCounts, int64, time.Duration, error) {
			c, loadErr := s.loadCounts(loadCtx, videoUUID, false)
			if loadErr != nil {
				return VoteCounts{}, 0, 0, loadErr
			}
			return c, 64, 0, nil
		})
	} else {
		counts, err = s.loadCounts(ctx, videoUUID, false)
	}
	if err != nil {
		return 0, 0, "", err
	}
	if viewerAccountID != "" {
		votes, vErr := s.votesRead()
		if vErr != nil {
			return 0, 0, "", vErr
		}
		var row struct {
			Direction string `bson:"direction"`
		}
		e := votes.FindOne(ctx, bson.M{"videoUuid": videoUUID, "accountId": viewerAccountID}, options.FindOne().SetProjection(bson.M{"direction": 1})).Decode(&row)
		if e == nil {
			viewerVote = row.Direction
		} else if !errors.Is(e, mongo.ErrNoDocuments) {
			return 0, 0, "", e
		}
	}
	return counts.Upvotes, counts.Downvotes, viewerVote, nil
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

func voteDelta(prevDir, nextDir string) (deltaUp, deltaDown int64) {
	if prevDir == nextDir {
		return 0, 0
	}
	switch prevDir {
	case api.DirectionUp:
		deltaUp--
	case api.DirectionDown:
		deltaDown--
	}
	switch nextDir {
	case api.DirectionUp:
		deltaUp++
	case api.DirectionDown:
		deltaDown++
	}
	return deltaUp, deltaDown
}

func (s *VoteStore) applyCounterDelta(ctx context.Context, videoUUID string, deltaUp, deltaDown, now int64, upsert bool) (VoteCounts, error) {
	counters, err := s.countersWrite()
	if err != nil {
		return VoteCounts{}, err
	}
	pipeline := bson.A{
		bson.M{"$set": bson.M{
			"upvotes":   bson.M{"$max": bson.A{int64(0), bson.M{"$add": bson.A{bson.M{"$ifNull": bson.A{"$upvotes", int64(0)}}, deltaUp}}}},
			"downvotes": bson.M{"$max": bson.A{int64(0), bson.M{"$add": bson.A{bson.M{"$ifNull": bson.A{"$downvotes", int64(0)}}, deltaDown}}}},
			"updatedAt": now,
		}},
	}
	var updated struct {
		Upvotes   int64 `bson:"upvotes"`
		Downvotes int64 `bson:"downvotes"`
	}
	err = counters.FindOneAndUpdate(
		ctx,
		bson.M{"_id": videoUUID},
		pipeline,
		options.FindOneAndUpdate().SetUpsert(upsert).SetReturnDocument(options.After),
	).Decode(&updated)
	if errors.Is(err, mongo.ErrNoDocuments) && !upsert {
		return VoteCounts{}, nil
	}
	if err != nil {
		return VoteCounts{}, err
	}
	if s.summaryCache != nil {
		s.summaryCache.Delete(videoUUID)
	}
	return VoteCounts{Upvotes: updated.Upvotes, Downvotes: updated.Downvotes}, nil
}

func (s *VoteStore) Vote(ctx context.Context, videoRef, accountID string, uid int64, direction string, now int64) (api.SummaryResult, error) {
	v, err := s.resolvePublished(ctx, videoRef)
	if err != nil {
		return api.SummaryResult{}, err
	}
	if s.Relations != nil && v.AuthorAccountID != "" && v.AuthorAccountID != accountID {
		blocked, byOther, _, bErr := s.Relations.BlockRelations(ctx, accountID, v.AuthorAccountID, v.AuthorUID)
		if bErr != nil {
			return api.SummaryResult{}, bErr
		}
		if blocked || byOther {
			return api.SummaryResult{}, api.ErrBlocked
		}
	}
	col, err := s.votesWrite()
	if err != nil {
		return api.SummaryResult{}, err
	}
	var prevDir string
	for attempt := 0; attempt < maxVoteUpsertRetries; attempt++ {
		var prev struct {
			Direction string `bson:"direction"`
		}
		err = col.FindOneAndUpdate(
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
			options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.Before).SetProjection(bson.M{"direction": 1}),
		).Decode(&prev)
		if mongo.IsDuplicateKeyError(err) {
			continue
		}
		if errors.Is(err, mongo.ErrNoDocuments) {
			prevDir = ""
			err = nil
			break
		}
		if err != nil {
			return api.SummaryResult{}, err
		}
		prevDir = prev.Direction
		break
	}
	if err != nil {
		return api.SummaryResult{}, err
	}
	deltaUp, deltaDown := voteDelta(prevDir, direction)
	var counts VoteCounts
	if deltaUp != 0 || deltaDown != 0 {
		counts, err = s.applyCounterDelta(ctx, v.VideoUUID, deltaUp, deltaDown, now, true)
	} else {
		counts, err = s.loadCounts(ctx, v.VideoUUID, true)
	}
	if err != nil {
		return api.SummaryResult{}, err
	}
	return api.SummaryResult{
		VideoUUID:  v.VideoUUID,
		VideoID:    v.VideoID,
		Upvotes:    counts.Upvotes,
		Downvotes:  counts.Downvotes,
		ViewerVote: direction,
	}, nil
}

func (s *VoteStore) RemoveVote(ctx context.Context, videoRef, accountID string) error {
	v, err := s.resolvePublished(ctx, videoRef)
	if err != nil {
		return err
	}
	col, err := s.votesWrite()
	if err != nil {
		return err
	}
	var deleted struct {
		Direction string `bson:"direction"`
	}
	err = col.FindOneAndDelete(
		ctx,
		bson.M{"videoUuid": v.VideoUUID, "accountId": accountID},
		options.FindOneAndDelete().SetProjection(bson.M{"direction": 1}),
	).Decode(&deleted)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil
	}
	if err != nil {
		return err
	}
	deltaUp, deltaDown := voteDelta(deleted.Direction, "")
	if deltaUp == 0 && deltaDown == 0 {
		return nil
	}
	_, err = s.applyCounterDelta(ctx, v.VideoUUID, deltaUp, deltaDown, time.Now().UnixMilli(), false)
	return err
}
