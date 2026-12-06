package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

const DefaultMaxFollowing = 2000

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

type BlockRelations interface {
	BlockRelations(context.Context, string, string, int64) (bool, bool, bool, error)
}

type Store struct {
	DB           dbconn.Connection
	Accounts     AccountDirectory
	Profiles     ProfileCards
	Privacy      Privacy
	Blocking     BlockRelations
	Clock        clock.Source
	MaxFollowing int
}

type counterDoc struct {
	AccountID      string `bson:"_id"`
	FollowingCount int64  `bson:"followingCount"`
	FollowersCount int64  `bson:"followersCount"`
	UpdatedAt      int64  `bson:"updatedAt"`
}

func (s *Store) maxFollowing() int {
	if s.MaxFollowing > 0 {
		return s.MaxFollowing
	}
	return DefaultMaxFollowing
}

func (s *Store) colWrite() (*mongo.Collection, error) {
	db := dbconn.Database(s.DB)
	if db == nil {
		return nil, errors.New("relationships database unavailable")
	}
	return db.Collection("followings", options.Collection().SetReadPreference(readpref.Primary())), nil
}

func (s *Store) colRead() (*mongo.Collection, error) {
	db := dbconn.Database(s.DB)
	if db == nil {
		return nil, errors.New("relationships database unavailable")
	}
	return db.Collection("followings", options.Collection().SetReadPreference(readpref.SecondaryPreferred())), nil
}

func (s *Store) countersWrite() (*mongo.Collection, error) {
	db := dbconn.Database(s.DB)
	if db == nil {
		return nil, errors.New("relationships database unavailable")
	}
	return db.Collection("relationship-counters", options.Collection().SetReadPreference(readpref.Primary())), nil
}

func (s *Store) countersRead() (*mongo.Collection, error) {
	db := dbconn.Database(s.DB)
	if db == nil {
		return nil, errors.New("relationships database unavailable")
	}
	return db.Collection("relationship-counters", options.Collection().SetReadPreference(readpref.SecondaryPreferred())), nil
}

func (s *Store) IsFollowing(ctx context.Context, actorAccountID, targetAccountID string) (bool, error) {
	if actorAccountID == "" || targetAccountID == "" || actorAccountID == targetAccountID {
		return false, nil
	}
	col, err := s.colRead()
	if err != nil {
		return false, err
	}
	n, err := col.CountDocuments(ctx, bson.M{"followerUuid": actorAccountID, "followingUuid": targetAccountID}, options.Count().SetLimit(1))
	return n > 0, err
}

func (s *Store) IsMutual(ctx context.Context, accountA, accountB string) (bool, error) {
	if accountA == "" || accountB == "" || accountA == accountB {
		return false, nil
	}
	ab, err := s.IsFollowing(ctx, accountA, accountB)
	if err != nil || !ab {
		return false, err
	}
	return s.IsFollowing(ctx, accountB, accountA)
}

func (s *Store) FollowedSince(ctx context.Context, followerAccountID, targetAccountID string) (int64, bool, error) {
	if followerAccountID == "" || targetAccountID == "" || followerAccountID == targetAccountID {
		return 0, false, nil
	}
	col, err := s.colRead()
	if err != nil {
		return 0, false, err
	}
	var row struct {
		CreatedAt int64 `bson:"followingCreateTime"`
	}
	err = col.FindOne(
		ctx,
		bson.M{"followerUuid": followerAccountID, "followingUuid": targetAccountID},
		options.FindOne().SetProjection(bson.M{"followingCreateTime": 1}),
	).Decode(&row)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return row.CreatedAt, true, nil
}

// BatchFollow idempotently follows multiple target accounts (used by cold-start onboarding),
// skipping self, blocked, or missing accounts and respecting MaxFollowing.
func (s *Store) BatchFollow(ctx context.Context, actorAccountID string, _ int64, targetAccountIDs []string) (int, error) {
	if actorAccountID == "" || len(targetAccountIDs) == 0 {
		return 0, nil
	}
	targets := make([]string, 0, len(targetAccountIDs))
	seen := make(map[string]struct{}, len(targetAccountIDs))
	for _, id := range targetAccountIDs {
		if id == "" || id == actorAccountID {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		targets = append(targets, id)
	}
	if len(targets) == 0 {
		return 0, nil
	}
	var resolved map[string]AccountSummary
	if s.Accounts != nil {
		var err error
		resolved, err = s.Accounts.BatchByAccountIDs(ctx, targets)
		if err != nil {
			return 0, err
		}
	}
	limit := int64(s.maxFollowing())
	var currentCount int64
	if limit > 0 {
		var err error
		currentCount, _, err = s.readCounters(ctx, actorAccountID, true)
		if err != nil {
			return 0, err
		}
	}
	col, err := s.colWrite()
	if err != nil {
		return 0, err
	}
	now := clock.Now(s.Clock).UnixMilli()
	added := 0
	for _, targetID := range targets {
		if limit > 0 && currentCount >= limit {
			break
		}
		var targetUID int64
		if resolved != nil {
			acc, ok := resolved[targetID]
			if !ok || acc.AccountID == "" {
				continue
			}
			targetUID = acc.UID
		}
		if s.Blocking != nil {
			blocked, byOther, _, bErr := s.Blocking.BlockRelations(ctx, actorAccountID, targetID, targetUID)
			if bErr != nil {
				return added, bErr
			}
			if blocked || byOther {
				continue
			}
		}
		res, err := col.UpdateOne(
			ctx,
			bson.M{"followerUuid": actorAccountID, "followingUuid": targetID},
			bson.M{
				"$setOnInsert": bson.M{
					"followerUuid":          actorAccountID,
					"followingUuid":         targetID,
					"followingType":         "normal",
					"followingCreateTime":   now,
					"followingEditDateTime": now,
				},
			},
			options.UpdateOne().SetUpsert(true),
		)
		if mongo.IsDuplicateKeyError(err) {
			continue
		}
		if err != nil {
			return added, err
		}
		if res.UpsertedCount == 1 {
			if err := s.incCountersOnFollow(ctx, actorAccountID, targetID, now); err != nil {
				return added, err
			}
			added++
			currentCount++
		}
	}
	return added, nil
}

// ExportFollowing serializes the account's following edges for personal data export.
func (s *Store) ExportFollowing(ctx context.Context, accountID string) ([]byte, error) {
	if accountID == "" {
		return []byte("[]"), nil
	}
	col, err := s.colRead()
	if err != nil {
		return nil, err
	}
	cur, err := col.Find(ctx, bson.M{"followerUuid": accountID}, options.Find().
		SetSort(bson.D{{Key: "followingCreateTime", Value: -1}, {Key: "_id", Value: -1}}).
		SetLimit(10000))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	type exportRow struct {
		FollowingAccountID string `json:"followingAccountId"`
		FollowingType      string `json:"followingType"`
		FollowedAt         int64  `json:"followedAt"`
	}
	rows := []exportRow{}
	for cur.Next(ctx) {
		var doc struct {
			FollowingUUID string `bson:"followingUuid"`
			FollowingType string `bson:"followingType"`
			CreatedAt     int64  `bson:"followingCreateTime"`
		}
		if err := cur.Decode(&doc); err != nil {
			return nil, err
		}
		rows = append(rows, exportRow{
			FollowingAccountID: doc.FollowingUUID,
			FollowingType:      doc.FollowingType,
			FollowedAt:         doc.CreatedAt,
		})
	}
	if err := cur.Err(); err != nil {
		return nil, err
	}
	return json.Marshal(rows)
}

func (s *Store) isFollowingPrimary(ctx context.Context, actorAccountID, targetAccountID string) (bool, error) {
	col, err := s.colWrite()
	if err != nil {
		return false, err
	}
	n, err := col.CountDocuments(ctx, bson.M{"followerUuid": actorAccountID, "followingUuid": targetAccountID}, options.Count().SetLimit(1))
	return n > 0, err
}

func (s *Store) FollowingAuthors(ctx context.Context, owner string) ([]string, error) {
	col, err := s.colRead()
	if err != nil {
		return nil, err
	}
	readLimit := int64(s.MaxFollowing)
	if readLimit <= 0 {
		readLimit = 10000
	}
	cur, err := col.Find(ctx, bson.M{"followerUuid": owner}, options.Find().
		SetProjection(bson.M{"followingUuid": 1, "_id": 0}).
		SetLimit(readLimit))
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

func (s *Store) incCountersOnFollow(ctx context.Context, followerID, followingID string, now int64) error {
	counters, err := s.countersWrite()
	if err != nil {
		return err
	}
	if _, err := counters.UpdateOne(
		ctx,
		bson.M{"_id": followerID},
		bson.M{
			"$inc":         bson.M{"followingCount": int64(1)},
			"$set":         bson.M{"updatedAt": now},
			"$setOnInsert": bson.M{"followersCount": int64(0)},
		},
		options.UpdateOne().SetUpsert(true),
	); err != nil {
		return err
	}
	_, err = counters.UpdateOne(
		ctx,
		bson.M{"_id": followingID},
		bson.M{
			"$inc":         bson.M{"followersCount": int64(1)},
			"$set":         bson.M{"updatedAt": now},
			"$setOnInsert": bson.M{"followingCount": int64(0)},
		},
		options.UpdateOne().SetUpsert(true),
	)
	return err
}

func (s *Store) decCountersOnUnfollow(ctx context.Context, followerID, followingID string, now int64) error {
	counters, err := s.countersWrite()
	if err != nil {
		return err
	}
	if _, err := counters.UpdateOne(
		ctx,
		bson.M{"_id": followerID, "followingCount": bson.M{"$gt": int64(0)}},
		bson.M{"$inc": bson.M{"followingCount": int64(-1)}, "$set": bson.M{"updatedAt": now}},
	); err != nil {
		return err
	}
	_, err = counters.UpdateOne(
		ctx,
		bson.M{"_id": followingID, "followersCount": bson.M{"$gt": int64(0)}},
		bson.M{"$inc": bson.M{"followersCount": int64(-1)}, "$set": bson.M{"updatedAt": now}},
	)
	return err
}

func (s *Store) readCounters(ctx context.Context, accountID string, primary bool) (followingCount, followersCount int64, err error) {
	var counters, edges *mongo.Collection
	if primary {
		counters, err = s.countersWrite()
	} else {
		counters, err = s.countersRead()
	}
	if err != nil {
		return 0, 0, err
	}
	var doc counterDoc
	err = counters.FindOne(ctx, bson.M{"_id": accountID}).Decode(&doc)
	if err == nil {
		if doc.FollowingCount < 0 {
			doc.FollowingCount = 0
		}
		if doc.FollowersCount < 0 {
			doc.FollowersCount = 0
		}
		return doc.FollowingCount, doc.FollowersCount, nil
	}
	if !errors.Is(err, mongo.ErrNoDocuments) {
		return 0, 0, err
	}
	if primary {
		edges, err = s.colWrite()
	} else {
		edges, err = s.colRead()
	}
	if err != nil {
		return 0, 0, err
	}
	followingCount, err = edges.CountDocuments(ctx, bson.M{"followerUuid": accountID})
	if err != nil {
		return 0, 0, err
	}
	followersCount, err = edges.CountDocuments(ctx, bson.M{"followingUuid": accountID})
	if err != nil {
		return 0, 0, err
	}
	return followingCount, followersCount, nil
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
	if s.Blocking != nil {
		blocked, byOther, _, bErr := s.Blocking.BlockRelations(ctx, actorAccountID, target.AccountID, target.UID)
		if bErr != nil {
			return bErr
		}
		if blocked || byOther {
			return api.ErrBlocked
		}
	}
	limit := int64(s.maxFollowing())
	if limit > 0 {
		followingCount, _, cErr := s.readCounters(ctx, actorAccountID, true)
		if cErr != nil {
			return cErr
		}
		if followingCount >= limit {
			already, aErr := s.isFollowingPrimary(ctx, actorAccountID, target.AccountID)
			if aErr != nil {
				return aErr
			}
			if already {
				return nil
			}
			return api.ErrFollowingLimitExceeded
		}
	}
	col, err := s.colWrite()
	if err != nil {
		return err
	}
	res, err := col.UpdateOne(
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
	if err != nil {
		return err
	}
	if res.UpsertedCount == 1 {
		return s.incCountersOnFollow(ctx, actorAccountID, target.AccountID, now)
	}
	return nil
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
	col, err := s.colWrite()
	if err != nil {
		return err
	}
	res, err := col.DeleteOne(ctx, bson.M{"followerUuid": actorAccountID, "followingUuid": target.AccountID})
	if err != nil {
		return err
	}
	if res.DeletedCount == 1 {
		return s.decCountersOnUnfollow(ctx, actorAccountID, target.AccountID, time.Now().UnixMilli())
	}
	return nil
}

// RemoveMutual removes both directional follow edges between two accounts and
// reconciles their pre-aggregated counters without creating a blocking cycle.
func (s *Store) RemoveMutual(ctx context.Context, aAccountID, bAccountID string) error {
	if aAccountID == "" || bAccountID == "" || aAccountID == bAccountID {
		return nil
	}
	col, err := s.colWrite()
	if err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	if res, err := col.DeleteOne(ctx, bson.M{"followerUuid": aAccountID, "followingUuid": bAccountID}); err != nil {
		return err
	} else if res.DeletedCount == 1 {
		if err := s.decCountersOnUnfollow(ctx, aAccountID, bAccountID, now); err != nil {
			return err
		}
	}
	if res, err := col.DeleteOne(ctx, bson.M{"followerUuid": bAccountID, "followingUuid": aAccountID}); err != nil {
		return err
	} else if res.DeletedCount == 1 {
		if err := s.decCountersOnUnfollow(ctx, bAccountID, aAccountID, now); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) Stats(ctx context.Context, targetUID int64, viewerAccountID string) (api.Stats, error) {
	target, err := s.resolveTarget(ctx, targetUID)
	if err != nil {
		return api.Stats{}, err
	}
	followingCount, followersCount, err := s.readCounters(ctx, target.AccountID, false)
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
	followingCount, followersCount, err := s.readCounters(ctx, target.AccountID, false)
	if err != nil {
		return nil, 0, err
	}
	total := followersCount
	if following {
		total = followingCount
	}
	if total == 0 {
		return []api.RelationUser{}, 0, nil
	}
	col, err := s.colRead()
	if err != nil {
		return nil, 0, err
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
