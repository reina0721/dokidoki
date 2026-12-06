package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

const maxCommentVoteUpsertRetries = 4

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

type ProfileCard = struct {
	AccountID string
	UID       int64
	Username  string
	Nickname  string
	Avatar    string
	Signature string
	Gender    string
}

type ProfileCards interface {
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]ProfileCard, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]ProfileCard, error)
}

type RuleSet = struct {
	Viewer      string
	Authors     []*string
	Tags        []float64
	Keywords    []string
	Expressions []*string
}

type ContentPolicy interface {
	ForAccount(context.Context, string) (RuleSet, error)
	TextFilter(context.Context, string) (func(string) bool, error)
}

type BlockRelations interface {
	BlockRelations(context.Context, string, string, int64) (bool, bool, bool, error)
}

type CommentStore struct {
	DB        dbconn.Connection
	Tx        transaction.Transactor
	Resolver  VideoResolver
	Profiles  ProfileCards
	Blocking  ContentPolicy
	Relations BlockRelations
	Observer  telemetry.Observer
}

type commentDoc struct {
	CommentID       string `bson:"commentId"`
	VideoUUID       string `bson:"videoUuid"`
	VideoID         int64  `bson:"videoId"`
	Floor           int64  `bson:"floor"`
	AuthorAccountID string `bson:"accountId"`
	AuthorUID       int64  `bson:"uid"`
	Text            string `bson:"text"`
	Upvotes         int64  `bson:"upvotes"`
	Downvotes       int64  `bson:"downvotes"`
	CreatedAt       int64  `bson:"createdAt"`
	UpdatedAt       int64  `bson:"updatedAt"`
}

func toAPIComment(d commentDoc) api.Comment {
	return api.Comment{
		CommentID:       d.CommentID,
		VideoUUID:       d.VideoUUID,
		VideoID:         d.VideoID,
		Floor:           d.Floor,
		AuthorAccountID: d.AuthorAccountID,
		AuthorUID:       d.AuthorUID,
		Text:            d.Text,
		Upvotes:         d.Upvotes,
		Downvotes:       d.Downvotes,
		CreatedAt:       d.CreatedAt,
		UpdatedAt:       d.UpdatedAt,
	}
}

func (s *CommentStore) database() (*mongo.Database, error) {
	db := dbconn.Database(s.DB)
	if db == nil {
		return nil, errors.New("comments database unavailable")
	}
	return db, nil
}

func (s *CommentStore) withTx(ctx context.Context, fn func(context.Context) error) error {
	if s.Tx != nil {
		return s.Tx.Within(ctx, fn)
	}
	return fn(ctx)
}

func (s *CommentStore) resolveVideo(ctx context.Context, ref string) (ResolvedVideo, error) {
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

// Create allocates an immutable monotonic floor per videoUuid using a single-document
// atomic increment outside a multi-document transaction so hot videos avoid WriteConflict storms.
func (s *CommentStore) Create(ctx context.Context, in api.CreateInput) (api.Comment, error) {
	v, err := s.resolveVideo(ctx, in.VideoRef)
	if err != nil {
		return api.Comment{}, err
	}
	if s.Relations != nil && v.AuthorAccountID != "" && v.AuthorAccountID != in.AuthorAccountID {
		blocked, byOther, _, err := s.Relations.BlockRelations(ctx, in.AuthorAccountID, v.AuthorAccountID, v.AuthorUID)
		if err != nil {
			return api.Comment{}, err
		}
		if blocked || byOther {
			return api.Comment{}, api.ErrBlocked
		}
	}
	commentID, err := entropy.UUIDv7(nil)
	if err != nil {
		return api.Comment{}, err
	}
	db, err := s.database()
	if err != nil {
		return api.Comment{}, err
	}
	var seq struct {
		Val int64 `bson:"sequenceValue"`
	}
	err = db.Collection("sequence-values", options.Collection().SetReadPreference(readpref.Primary())).FindOneAndUpdate(
		ctx,
		bson.M{"_id": "video-comment:" + v.VideoUUID},
		bson.M{"$inc": bson.M{"sequenceValue": int64(1)}},
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
	).Decode(&seq)
	if err != nil {
		return api.Comment{}, err
	}
	saved := commentDoc{
		CommentID:       commentID,
		VideoUUID:       v.VideoUUID,
		VideoID:         v.VideoID,
		Floor:           seq.Val,
		AuthorAccountID: in.AuthorAccountID,
		AuthorUID:       in.AuthorUID,
		Text:            in.Text,
		CreatedAt:       in.Now,
		UpdatedAt:       in.Now,
	}
	if _, err := db.Collection("video-comments", options.Collection().SetReadPreference(readpref.Primary())).InsertOne(ctx, saved); err != nil {
		return api.Comment{}, err
	}
	out := toAPIComment(saved)
	if s.Profiles != nil {
		if cards, e := s.Profiles.BatchByAccountIDs(ctx, []string{in.AuthorAccountID}); e == nil {
			if c, ok := cards[in.AuthorAccountID]; ok {
				out.AuthorUsername = c.Username
				out.AuthorNickname = c.Nickname
				out.AuthorAvatar = c.Avatar
			}
		}
	}
	return out, nil
}

func (s *CommentStore) List(ctx context.Context, q api.ListQuery) ([]api.Comment, int64, error) {
	v, err := s.resolveVideo(ctx, q.VideoRef)
	if err != nil {
		return nil, 0, err
	}
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	filter := bson.M{"videoUuid": v.VideoUUID}
	var textMatch func(string) bool
	if q.ViewerAccountID != "" && s.Blocking != nil {
		if rules, e := s.Blocking.ForAccount(ctx, q.ViewerAccountID); e == nil {
			var blockedAuthors []string
			for _, a := range rules.Authors {
				if a != nil && *a != "" {
					blockedAuthors = append(blockedAuthors, *a)
				}
			}
			if len(blockedAuthors) > 0 {
				filter["accountId"] = bson.M{"$nin": blockedAuthors}
			}
		}
		textMatch, _ = s.Blocking.TextFilter(ctx, q.ViewerAccountID)
	}
	col := db.Collection("video-comments", options.Collection().SetReadPreference(readpref.SecondaryPreferred()))
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Comment{}, 0, nil
	}
	dir := int32(1)
	if q.SortOrder == "desc" {
		dir = -1
	}
	sortSpec := bson.D{{Key: "floor", Value: dir}}
	if q.SortBy == "createdAt" {
		sortSpec = bson.D{{Key: "createdAt", Value: dir}, {Key: "floor", Value: dir}}
	}
	fetch := func(skip int64) ([]commentDoc, error) {
		cur, err := col.Find(ctx, filter, options.Find().
			SetSort(sortSpec).
			SetSkip(skip).
			SetLimit(int64(q.PageSize)))
		if err != nil {
			return nil, err
		}
		defer cur.Close(ctx)
		var docs []commentDoc
		if err := cur.All(ctx, &docs); err != nil {
			return nil, err
		}
		return docs, nil
	}
	skip := int64((q.Page - 1) * q.PageSize)
	docs, err := fetch(skip)
	if err != nil {
		return nil, 0, err
	}
	kept := make([]commentDoc, 0, len(docs))
	for _, d := range docs {
		if textMatch != nil && textMatch(d.Text) {
			continue
		}
		kept = append(kept, d)
	}
	// Backfill at most 1 extra page when post-query text filtering removes items.
	if textMatch != nil && len(kept) < q.PageSize && skip+int64(q.PageSize) < total {
		if extra, extraErr := fetch(skip + int64(q.PageSize)); extraErr == nil {
			for _, d := range extra {
				if textMatch(d.Text) {
					continue
				}
				kept = append(kept, d)
				if len(kept) >= q.PageSize {
					break
				}
			}
		}
	}
	out := make([]api.Comment, 0, len(kept))
	seenAuthors := make(map[string]struct{}, len(kept))
	authorIDs := make([]string, 0, len(kept))
	commentIDs := make([]string, 0, len(kept))
	for _, d := range kept {
		out = append(out, toAPIComment(d))
		if d.AuthorAccountID != "" {
			if _, ok := seenAuthors[d.AuthorAccountID]; !ok {
				seenAuthors[d.AuthorAccountID] = struct{}{}
				authorIDs = append(authorIDs, d.AuthorAccountID)
			}
		}
		commentIDs = append(commentIDs, d.CommentID)
	}
	// Hydrate authors after pagination via profiles.cards@1.
	if s.Profiles != nil && len(authorIDs) > 0 {
		if cards, e := s.Profiles.BatchByAccountIDs(ctx, authorIDs); e == nil {
			for i := range out {
				if c, ok := cards[out[i].AuthorAccountID]; ok {
					out[i].AuthorUsername = c.Username
					out[i].AuthorNickname = c.Nickname
					out[i].AuthorAvatar = c.Avatar
				}
			}
		}
	}
	if q.ViewerAccountID != "" && len(commentIDs) > 0 {
		vcur, vErr := db.Collection("video-comment-votes", options.Collection().SetReadPreference(readpref.SecondaryPreferred())).Find(ctx, bson.M{
			"commentId": bson.M{"$in": commentIDs},
			"accountId": q.ViewerAccountID,
		})
		if vErr == nil {
			defer vcur.Close(ctx)
			votes := map[string]string{}
			for vcur.Next(ctx) {
				var row struct {
					CommentID string `bson:"commentId"`
					Direction string `bson:"direction"`
				}
				if vcur.Decode(&row) == nil {
					votes[row.CommentID] = row.Direction
				}
			}
			for i := range out {
				out[i].ViewerVote = votes[out[i].CommentID]
			}
		}
	}
	return out, total, nil
}

// Delete archives the comment, deletes it from video-comments, and purges associated votes atomically.
// Both the comment author and the owning video's uploader may delete non-admin comments.
func (s *CommentStore) Delete(ctx context.Context, commentID, actorAccountID string, isAdmin bool, now int64) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	col := db.Collection("video-comments", options.Collection().SetReadPreference(readpref.Primary()))
	var cur commentDoc
	if err := col.FindOne(ctx, bson.M{"commentId": commentID}).Decode(&cur); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.ErrNotFound
		}
		return err
	}
	if !isAdmin && cur.AuthorAccountID != actorAccountID {
		allowed := false
		if s.Resolver != nil && cur.VideoUUID != "" {
			if v, found, rErr := s.Resolver.Resolve(ctx, cur.VideoUUID); rErr == nil && found && v.AuthorAccountID == actorAccountID {
				allowed = true
			}
		}
		if !allowed {
			return api.ErrForbidden
		}
	}
	return s.withTx(ctx, func(tx context.Context) error {
		var latest commentDoc
		if err := col.FindOne(tx, bson.M{"commentId": commentID}).Decode(&latest); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrNotFound
			}
			return err
		}
		latest.UpdatedAt = now
		if _, err := db.Collection("removed-video-comments").InsertOne(tx, latest); err != nil && !mongo.IsDuplicateKeyError(err) {
			return err
		}
		if _, err := col.DeleteOne(tx, bson.M{"commentId": commentID}); err != nil {
			return err
		}
		_, err := db.Collection("video-comment-votes").DeleteMany(tx, bson.M{"commentId": commentID})
		return err
	})
}

func commentVoteDelta(prevDir, nextDir string) (deltaUp, deltaDown int64) {
	if prevDir == nextDir {
		return 0, 0
	}
	switch prevDir {
	case api.VoteUp:
		deltaUp--
	case api.VoteDown:
		deltaDown--
	}
	switch nextDir {
	case api.VoteUp:
		deltaUp++
	case api.VoteDown:
		deltaDown++
	}
	return deltaUp, deltaDown
}

func (s *CommentStore) applyVoteDelta(ctx context.Context, comments *mongo.Collection, commentID string, deltaUp, deltaDown int64) (int64, int64, error) {
	pipeline := bson.A{
		bson.M{"$set": bson.M{
			"upvotes":   bson.M{"$max": bson.A{int64(0), bson.M{"$add": bson.A{bson.M{"$ifNull": bson.A{"$upvotes", int64(0)}}, deltaUp}}}},
			"downvotes": bson.M{"$max": bson.A{int64(0), bson.M{"$add": bson.A{bson.M{"$ifNull": bson.A{"$downvotes", int64(0)}}, deltaDown}}}},
		}},
	}
	var updated struct {
		Upvotes   int64 `bson:"upvotes"`
		Downvotes int64 `bson:"downvotes"`
	}
	err := comments.FindOneAndUpdate(
		ctx,
		bson.M{"commentId": commentID},
		pipeline,
		options.FindOneAndUpdate().SetReturnDocument(options.After).SetProjection(bson.M{"upvotes": 1, "downvotes": 1}),
	).Decode(&updated)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return 0, 0, api.ErrNotFound
	}
	return updated.Upvotes, updated.Downvotes, err
}

func (s *CommentStore) Vote(ctx context.Context, commentID, accountID, direction string, now int64) (api.VoteSummary, error) {
	db, err := s.database()
	if err != nil {
		return api.VoteSummary{}, err
	}
	comments := db.Collection("video-comments", options.Collection().SetReadPreference(readpref.Primary()))
	votes := db.Collection("video-comment-votes", options.Collection().SetReadPreference(readpref.Primary()))

	var target struct {
		AuthorAccountID string `bson:"accountId"`
		AuthorUID       int64  `bson:"uid"`
		Upvotes         int64  `bson:"upvotes"`
		Downvotes       int64  `bson:"downvotes"`
	}
	if err := comments.FindOne(ctx, bson.M{"commentId": commentID}, options.FindOne().SetProjection(bson.M{
		"accountId": 1, "uid": 1, "upvotes": 1, "downvotes": 1,
	})).Decode(&target); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.VoteSummary{}, api.ErrNotFound
		}
		return api.VoteSummary{}, err
	}
	if s.Relations != nil && target.AuthorAccountID != "" && target.AuthorAccountID != accountID {
		blocked, byOther, _, bErr := s.Relations.BlockRelations(ctx, accountID, target.AuthorAccountID, target.AuthorUID)
		if bErr != nil {
			return api.VoteSummary{}, bErr
		}
		if blocked || byOther {
			return api.VoteSummary{}, api.ErrBlocked
		}
	}

	var prevDir string
	for attempt := 0; attempt < maxCommentVoteUpsertRetries; attempt++ {
		var prev struct {
			Direction string `bson:"direction"`
		}
		err = votes.FindOneAndUpdate(
			ctx,
			bson.M{"commentId": commentID, "accountId": accountID},
			bson.M{
				"$set":         bson.M{"direction": direction, "updatedAt": now},
				"$setOnInsert": bson.M{"commentId": commentID, "accountId": accountID, "createdAt": now},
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
			return api.VoteSummary{}, err
		}
		prevDir = prev.Direction
		break
	}
	if err != nil {
		return api.VoteSummary{}, err
	}
	deltaUp, deltaDown := commentVoteDelta(prevDir, direction)
	if deltaUp == 0 && deltaDown == 0 {
		return api.VoteSummary{CommentID: commentID, Upvotes: target.Upvotes, Downvotes: target.Downvotes, ViewerVote: direction}, nil
	}
	up, down, err := s.applyVoteDelta(ctx, comments, commentID, deltaUp, deltaDown)
	if err != nil {
		return api.VoteSummary{}, err
	}
	return api.VoteSummary{CommentID: commentID, Upvotes: up, Downvotes: down, ViewerVote: direction}, nil
}

func (s *CommentStore) RemoveVote(ctx context.Context, commentID, accountID string) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	comments := db.Collection("video-comments", options.Collection().SetReadPreference(readpref.Primary()))
	votes := db.Collection("video-comment-votes", options.Collection().SetReadPreference(readpref.Primary()))
	n, err := comments.CountDocuments(ctx, bson.M{"commentId": commentID}, options.Count().SetLimit(1))
	if err != nil {
		return err
	}
	if n == 0 {
		return api.ErrNotFound
	}
	var deleted struct {
		Direction string `bson:"direction"`
	}
	err = votes.FindOneAndDelete(
		ctx,
		bson.M{"commentId": commentID, "accountId": accountID},
		options.FindOneAndDelete().SetProjection(bson.M{"direction": 1}),
	).Decode(&deleted)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil
	}
	if err != nil {
		return err
	}
	deltaUp, deltaDown := commentVoteDelta(deleted.Direction, "")
	if deltaUp == 0 && deltaDown == 0 {
		return nil
	}
	_, _, err = s.applyVoteDelta(ctx, comments, commentID, deltaUp, deltaDown)
	if errors.Is(err, api.ErrNotFound) {
		return nil
	}
	return err
}
