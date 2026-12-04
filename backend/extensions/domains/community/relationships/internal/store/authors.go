package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

// Consumer-owned unnamed struct aliases (zero cross-domain Go imports).
type AccountSummary = struct {
	AccountID string
	UID       int64
	Email     string
	Roles     []string
	CreatedAt int64
}

type AccountDirectory interface {
	ByAccountID(ctx context.Context, accountID string) (AccountSummary, bool, error)
	ByUID(ctx context.Context, uid int64) (AccountSummary, bool, error)
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]AccountSummary, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]AccountSummary, error)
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

type Privacy interface {
	RelationshipPrivacy(context.Context, string) ([]struct{ Key, Visibility string }, error)
}

type Store struct {
	DB       dbconn.Connection
	Accounts AccountDirectory
	Profiles ProfileCards
	Privacy  Privacy
}

func (s *Store) col() (*mongo.Collection, error) {
	db := dbconn.Database(s.DB)
	if db == nil {
		return nil, errors.New("relationships database unavailable")
	}
	return db.Collection("followings", options.Collection().SetReadPreference(readpref.Primary())), nil
}

func (s *Store) IsFollowing(ctx context.Context, actorAccountID, targetAccountID string) (bool, error) {
	if actorAccountID == "" || targetAccountID == "" || actorAccountID == targetAccountID {
		return false, nil
	}
	col, err := s.col()
	if err != nil {
		return false, err
	}
	n, err := col.CountDocuments(ctx, bson.M{"followerUuid": actorAccountID, "followingUuid": targetAccountID}, options.Count().SetLimit(1))
	return n > 0, err
}

func (s *Store) FollowingAuthors(ctx context.Context, owner string) ([]string, error) {
	col, err := s.col()
	if err != nil {
		return nil, err
	}
	cur, err := col.Find(ctx, bson.M{"followerUuid": owner}, options.Find().SetProjection(bson.M{"followingUuid": 1, "_id": 0}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var authors []string
	for cur.Next(ctx) {
		var row struct {
			UUID string `bson:"followingUuid"`
		}
		if err := cur.Decode(&row); err != nil {
			return nil, err
		}
		if row.UUID != "" {
			authors = append(authors, row.UUID)
		}
	}
	return authors, cur.Err()
}

func (s *Store) resolveTarget(ctx context.Context, uid int64) (AccountSummary, error) {
	if s.Accounts == nil {
		return AccountSummary{}, errors.New("account directory unavailable")
	}
	acc, found, err := s.Accounts.ByUID(ctx, uid)
	if err != nil {
		return AccountSummary{}, err
	}
	if !found || acc.AccountID == "" {
		return AccountSummary{}, api.ErrTargetNotFound
	}
	return acc, nil
}

// Follow is idempotent: following an already-followed user succeeds cleanly.
func (s *Store) Follow(ctx context.Context, actorAccountID string, targetUID int64, now int64) error {
	target, err := s.resolveTarget(ctx, targetUID)
	if err != nil {
		return err
	}
	if target.AccountID == actorAccountID {
		return api.ErrCannotFollowSelf
	}
	col, err := s.col()
	if err != nil {
		return err
	}
	_, err = col.UpdateOne(
		ctx,
		bson.M{"followerUuid": actorAccountID, "followingUuid": target.AccountID},
		bson.M{
			"$setOnInsert": bson.M{
				"followerUuid":          actorAccountID,
				"followingUuid":         target.AccountID,
				"followingType":         "normal",
				"followingCreateTime":   now,
				"followingEditDateTime": now,
			},
		},
		options.UpdateOne().SetUpsert(true),
	)
	if mongo.IsDuplicateKeyError(err) {
		return nil
	}
	return err
}

// Unfollow is idempotent: deleting a non-existent edge succeeds cleanly.
func (s *Store) Unfollow(ctx context.Context, actorAccountID string, targetUID int64) error {
	target, err := s.resolveTarget(ctx, targetUID)
	if err != nil {
		return err
	}
	if target.AccountID == actorAccountID {
		return nil
	}
	col, err := s.col()
	if err != nil {
		return err
	}
	_, err = col.DeleteOne(ctx, bson.M{"followerUuid": actorAccountID, "followingUuid": target.AccountID})
	return err
}

func (s *Store) Stats(ctx context.Context, targetUID int64, viewerAccountID string) (api.Stats, error) {
	target, err := s.resolveTarget(ctx, targetUID)
	if err != nil {
		return api.Stats{}, err
	}
	col, err := s.col()
	if err != nil {
		return api.Stats{}, err
	}
	followingCount, err := col.CountDocuments(ctx, bson.M{"followerUuid": target.AccountID})
	if err != nil {
		return api.Stats{}, err
	}
	followersCount, err := col.CountDocuments(ctx, bson.M{"followingUuid": target.AccountID})
	if err != nil {
		return api.Stats{}, err
	}
	out := api.Stats{
		UID:            target.UID,
		FollowingCount: followingCount,
		FollowersCount: followersCount,
	}
	if viewerAccountID != "" && viewerAccountID != target.AccountID {
		if ok, e := s.IsFollowing(ctx, viewerAccountID, target.AccountID); e == nil {
			out.IsFollowing = ok
		}
		if ok, e := s.IsFollowing(ctx, target.AccountID, viewerAccountID); e == nil {
			out.IsFollowedBy = ok
		}
	}
	return out, nil
}

func (s *Store) checkPrivacy(ctx context.Context, targetAccountID, viewerAccountID, key string) error {
	if targetAccountID == viewerAccountID || s.Privacy == nil {
		return nil
	}
	entries, err := s.Privacy.RelationshipPrivacy(ctx, targetAccountID)
	if err != nil {
		var absent interface{ PrivacySettingsAbsent() bool }
		if errors.As(err, &absent) && absent.PrivacySettingsAbsent() {
			return nil
		}
		return err
	}
	vis := "public"
	for _, e := range entries {
		if e.Key == key && e.Visibility != "" {
			vis = e.Visibility
			break
		}
	}
	switch vis {
	case "public", "":
		return nil
	case "private":
		return api.ErrPrivacyRestricted
	case "followers":
		if viewerAccountID == "" {
			return api.ErrPrivacyRestricted
		}
		ok, err := s.IsFollowing(ctx, viewerAccountID, targetAccountID)
		if err != nil {
			return err
		}
		if !ok {
			return api.ErrPrivacyRestricted
		}
		return nil
	default:
		return nil
	}
}

func (s *Store) ListFollowing(ctx context.Context, q api.PageQuery) ([]api.RelationUser, int64, error) {
	return s.listEdges(ctx, q, true)
}

func (s *Store) ListFollowers(ctx context.Context, q api.PageQuery) ([]api.RelationUser, int64, error) {
	return s.listEdges(ctx, q, false)
}

func (s *Store) listEdges(ctx context.Context, q api.PageQuery, following bool) ([]api.RelationUser, int64, error) {
	target, err := s.resolveTarget(ctx, q.TargetUID)
	if err != nil {
		return nil, 0, err
	}
	privacyKey := "followers"
	filter := bson.M{"followingUuid": target.AccountID}
	if following {
		privacyKey = "following"
		filter = bson.M{"followerUuid": target.AccountID}
	}
	if err := s.checkPrivacy(ctx, target.AccountID, q.ViewerAccountID, privacyKey); err != nil {
		return nil, 0, err
	}
	col, err := s.col()
	if err != nil {
		return nil, 0, err
	}
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.RelationUser{}, 0, nil
	}
	skip := int64((q.Page - 1) * q.PageSize)
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "followingCreateTime", Value: -1}, {Key: "_id", Value: -1}}).
		SetSkip(skip).
		SetLimit(int64(q.PageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)
	var docs []struct {
		FollowerUUID  string `bson:"followerUuid"`
		FollowingUUID string `bson:"followingUuid"`
		CreatedAt     int64  `bson:"followingCreateTime"`
	}
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	ids := make([]string, 0, len(docs))
	out := make([]api.RelationUser, 0, len(docs))
	for _, d := range docs {
		peerID := d.FollowerUUID
		if following {
			peerID = d.FollowingUUID
		}
		ids = append(ids, peerID)
		out = append(out, api.RelationUser{AccountID: peerID, FollowedAt: d.CreatedAt})
	}
	if s.Profiles != nil && len(ids) > 0 {
		if cards, pErr := s.Profiles.BatchByAccountIDs(ctx, ids); pErr == nil {
			for i := range out {
				if c, ok := cards[out[i].AccountID]; ok {
					out[i].UID = c.UID
					out[i].Username = c.Username
					out[i].Nickname = c.Nickname
					out[i].Avatar = c.Avatar
					out[i].Signature = c.Signature
				}
			}
		}
	}
	return out, total, nil
}
