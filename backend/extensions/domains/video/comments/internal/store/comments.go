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

// Create allocates an immutable monotonic floor per videoUuid inside a transaction
// (Decision D4: deleted comments never shift subsequent floor numbers).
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
	var saved commentDoc
	err = s.withTx(ctx, func(tx context.Context) error {
		var seq struct {
			Val int64 `bson:"sequenceValue"`
		}
		err := db.Collection("sequence-values").FindOneAndUpdate(
			tx,
			bson.M{"_id": "video-comment:" + v.VideoUUID},
			bson.M{"$inc": bson.M{"sequenceValue": int64(1)}},
			options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
		).Decode(&seq)
		if err != nil {
			return err
		}
		saved = commentDoc{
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
		_, err = db.Collection("video-comments").InsertOne(tx, saved)
		return err
	})
	if err != nil {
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
	}
	col := db.Collection("video-comments")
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
	sortField := "floor"
	if q.SortBy == "createdAt" {
		sortField = "createdAt"
	}
	skip := int64((q.Page - 1) * q.PageSize)
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: sortField, Value: dir}, {Key: "floor", Value: dir}}).
		SetSkip(skip).
		SetLimit(int64(q.PageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)
	var docs []commentDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Comment, 0, len(docs))
	authorIDs := make([]string, 0, len(docs))
	commentIDs := make([]string, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIComment(d))
		authorIDs = append(authorIDs, d.AuthorAccountID)
		commentIDs = append(commentIDs, d.CommentID)
	}
	// Hydrate authors AFTER pagination via profiles.cards@1 (zero pre-pagination $lookup!).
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
		vcur, vErr := db.Collection("video-comment-votes").Find(ctx, bson.M{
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
func (s *CommentStore) Delete(ctx context.Context, commentID, actorAccountID string, isAdmin bool, now int64) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	return s.withTx(ctx, func(tx context.Context) error {
		col := db.Collection("video-comments", options.Collection().SetReadPreference(readpref.Primary()))
		var cur commentDoc
		if err := col.FindOne(tx, bson.M{"commentId": commentID}).Decode(&cur); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrNotFound
			}
			return err
		}
		if !isAdmin && cur.AuthorAccountID != actorAccountID {
			return api.ErrForbidden
		}
		cur.UpdatedAt = now
		if _, err := db.Collection("removed-video-comments").InsertOne(tx, cur); err != nil {
			return err
		}
		if _, err := col.DeleteOne(tx, bson.M{"commentId": commentID}); err != nil {
			return err
		}
		_, err := db.Collection("video-comment-votes").DeleteMany(tx, bson.M{"commentId": commentID})
		return err
	})
}

func (s *CommentStore) Vote(ctx context.Context, commentID, accountID, direction string, now int64) (api.VoteSummary, error) {
	db, err := s.database()
	if err != nil {
		return api.VoteSummary{}, err
	}
	var out api.VoteSummary
	err = s.withTx(ctx, func(tx context.Context) error {
		comments := db.Collection("video-comments", options.Collection().SetReadPreference(readpref.Primary()))
		votes := db.Collection("video-comment-votes", options.Collection().SetReadPreference(readpref.Primary()))
		n, err := comments.CountDocuments(tx, bson.M{"commentId": commentID}, options.Count().SetLimit(1))
		if err != nil {
			return err
		}
		if n == 0 {
			return api.ErrNotFound
		}
		_, err = votes.UpdateOne(
			tx,
			bson.M{"commentId": commentID, "accountId": accountID},
			bson.M{
				"$set":         bson.M{"direction": direction, "updatedAt": now},
				"$setOnInsert": bson.M{"commentId": commentID, "accountId": accountID, "createdAt": now},
			},
			options.UpdateOne().SetUpsert(true),
		)
		if err != nil {
			return err
		}
		up, err := votes.CountDocuments(tx, bson.M{"commentId": commentID, "direction": api.VoteUp})
		if err != nil {
			return err
		}
		down, err := votes.CountDocuments(tx, bson.M{"commentId": commentID, "direction": api.VoteDown})
		if err != nil {
			return err
		}
		if _, err := comments.UpdateOne(tx, bson.M{"commentId": commentID}, bson.M{"$set": bson.M{"upvotes": up, "downvotes": down}}); err != nil {
			return err
		}
		out = api.VoteSummary{CommentID: commentID, Upvotes: up, Downvotes: down, ViewerVote: direction}
		return nil
	})
	return out, err
}

func (s *CommentStore) RemoveVote(ctx context.Context, commentID, accountID string) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	return s.withTx(ctx, func(tx context.Context) error {
		comments := db.Collection("video-comments", options.Collection().SetReadPreference(readpref.Primary()))
		votes := db.Collection("video-comment-votes", options.Collection().SetReadPreference(readpref.Primary()))
		n, err := comments.CountDocuments(tx, bson.M{"commentId": commentID}, options.Count().SetLimit(1))
		if err != nil {
			return err
		}
		if n == 0 {
			return api.ErrNotFound
		}
		if _, err := votes.DeleteOne(tx, bson.M{"commentId": commentID, "accountId": accountID}); err != nil {
			return err
		}
		up, err := votes.CountDocuments(tx, bson.M{"commentId": commentID, "direction": api.VoteUp})
		if err != nil {
			return err
		}
		down, err := votes.CountDocuments(tx, bson.M{"commentId": commentID, "direction": api.VoteDown})
		if err != nil {
			return err
		}
		_, err = comments.UpdateOne(tx, bson.M{"commentId": commentID}, bson.M{"$set": bson.M{"upvotes": up, "downvotes": down}})
		return err
	})
}
