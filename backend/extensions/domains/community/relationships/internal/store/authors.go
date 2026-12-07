package store

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

const (
	defaultSpecialFollowersLimit = 500
	maxSpecialFollowersLimit     = 2000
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

type BlockRelations interface {
	BlockRelations(context.Context, string, string, int64) (bool, bool, bool, error)
}

// BlockRuleSet structurally matches blocking.content-policy@1.0.0.
type BlockRuleSet = struct {
	Viewer      string
	Authors     []*string
	Tags        []float64
	Keywords    []string
	Expressions []*string
}

// ContentPolicy structurally matches blocking.content-policy@1.0.0.
type ContentPolicy interface {
	ForAccount(context.Context, string) (BlockRuleSet, error)
}

type Store struct {
	DB            docconn.Connection
	Accounts      AccountDirectory
	Profiles      ProfileCards
	Privacy       Privacy
	Blocking      BlockRelations
	ContentPolicy ContentPolicy
	RuntimeCfg    runtimecfg.Reader
	PeerRecCache  hotcache.Namespace
	Clock         clock.Source
	MaxFollowing  int
}

type counterDoc struct {
	AccountID      string `bson:"_id"`
	FollowingCount int64  `bson:"followingCount"`
	FollowersCount int64  `bson:"followersCount"`
	UpdatedAt      int64  `bson:"updatedAt"`
}

type edgeMetaDoc struct {
	RelationType  string `bson:"relationType"`
	FollowingType string `bson:"followingType"`
	CreatedAt     int64  `bson:"followingCreateTime"`
}

func publicEdgeFilter(base bson.M) bson.M {
	base["relationType"] = bson.M{"$ne": api.RelationWhisper}
	base["followingType"] = bson.M{"$ne": api.RelationWhisper}
	return base
}

func specialEdgeFilter(base bson.M) bson.M {
	base["$or"] = bson.A{
		bson.M{"relationType": api.RelationSpecial},
		bson.M{"followingType": api.RelationSpecial},
	}
	return base
}

func whisperEdgeFilter(base bson.M) bson.M {
	base["$or"] = bson.A{
		bson.M{"relationType": api.RelationWhisper},
		bson.M{"followingType": api.RelationWhisper},
	}
	return base
}

func normalEdgeFilter(base bson.M) bson.M {
	base["relationType"] = bson.M{"$nin": bson.A{api.RelationSpecial, api.RelationWhisper}}
	base["followingType"] = bson.M{"$nin": bson.A{api.RelationSpecial, api.RelationWhisper}}
	return base
}

func (s *Store) nowMillis() int64 {
	return clock.Now(s.Clock).UnixMilli()
}

func (s *Store) colWrite() (*mongo.Collection, error) {
	db := docconn.Database(s.DB)
	if db == nil {
		return nil, errors.New("relationships database unavailable")
	}
	return db.Collection("followings", options.Collection().SetReadPreference(readpref.Primary())), nil
}

func (s *Store) colRead() (*mongo.Collection, error) {
	db := docconn.Database(s.DB)
	if db == nil {
		return nil, errors.New("relationships database unavailable")
	}
	return db.Collection("followings", options.Collection().SetReadPreference(readpref.SecondaryPreferred())), nil
}

func (s *Store) countersWrite() (*mongo.Collection, error) {
	db := docconn.Database(s.DB)
	if db == nil {
		return nil, errors.New("relationships database unavailable")
	}
	return db.Collection("relationship-counters", options.Collection().SetReadPreference(readpref.Primary())), nil
}

func (s *Store) countersRead() (*mongo.Collection, error) {
	db := docconn.Database(s.DB)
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

func (s *Store) isPubliclyFollowing(ctx context.Context, actorAccountID, targetAccountID string) (bool, error) {
	if actorAccountID == "" || targetAccountID == "" || actorAccountID == targetAccountID {
		return false, nil
	}
	col, err := s.colRead()
	if err != nil {
		return false, err
	}
	n, err := col.CountDocuments(
		ctx,
		publicEdgeFilter(bson.M{"followerUuid": actorAccountID, "followingUuid": targetAccountID}),
		options.Count().SetLimit(1),
	)
	return n > 0, err
}

func (s *Store) outgoingRelation(ctx context.Context, actorAccountID, targetAccountID string) (string, bool, error) {
	if actorAccountID == "" || targetAccountID == "" || actorAccountID == targetAccountID {
		return "", false, nil
	}
	col, err := s.colRead()
	if err != nil {
		return "", false, err
	}
	var doc edgeMetaDoc
	err = col.FindOne(
		ctx,
		bson.M{"followerUuid": actorAccountID, "followingUuid": targetAccountID},
		options.FindOne().SetProjection(bson.M{"_id": 0, "relationType": 1, "followingType": 1}),
	).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return NormalizeRelationType(doc.RelationType, doc.FollowingType), true, nil
}

// IsMutual returns true only when both directional follow edges exist and NEITHER edge is a whisper follow.
func (s *Store) IsMutual(ctx context.Context, accountA, accountB string) (bool, error) {
	if accountA == "" || accountB == "" || accountA == accountB {
		return false, nil
	}
	ab, err := s.isPubliclyFollowing(ctx, accountA, accountB)
	if err != nil || !ab {
		return false, err
	}
	return s.isPubliclyFollowing(ctx, accountB, accountA)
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

// ListSpecialFollowerIDs implements relationships.special-followers@1 using keyset
// pagination over followerUuid so notification fan-out can stream all special followers safely.
func (s *Store) ListSpecialFollowerIDs(ctx context.Context, targetAccountID string, afterFollowerID string, limit int) ([]string, error) {
	if targetAccountID == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = defaultSpecialFollowersLimit
	}
	if limit > maxSpecialFollowersLimit {
		limit = maxSpecialFollowersLimit
	}
	col, err := s.colRead()
	if err != nil {
		return nil, err
	}
	filter := specialEdgeFilter(bson.M{"followingUuid": targetAccountID})
	if afterFollowerID != "" {
		filter["followerUuid"] = bson.M{"$gt": afterFollowerID}
	}
	cur, err := col.Find(ctx, filter, options.Find().
		SetProjection(bson.M{"_id": 0, "followerUuid": 1}).
		SetSort(bson.D{{Key: "followerUuid", Value: 1}}).
		SetLimit(int64(limit)))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var out []string
	for cur.Next(ctx) {
		var row struct {
			FollowerUUID string `bson:"followerUuid"`
		}
		if err := cur.Decode(&row); err != nil {
			return nil, err
		}
		if row.FollowerUUID != "" {
			out = append(out, row.FollowerUUID)
		}
	}
	return out, cur.Err()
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
	policy := LoadRuntimePolicy(ctx, s.RuntimeCfg, s.MaxFollowing)
	limit := int64(policy.MaxFollowing)
	col, err := s.colWrite()
	if err != nil {
		return 0, err
	}
	var currentCount int64
	if limit > 0 {
		currentCount, err = col.CountDocuments(ctx, bson.M{"followerUuid": actorAccountID})
		if err != nil {
			return 0, err
		}
	}
	now := s.nowMillis()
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
					"relationType":          api.RelationNormal,
					"followingType":         api.RelationNormal,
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
	if added > 0 {
		s.invalidatePeerRec(actorAccountID)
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
	rows := make([]map[string]any, 0)
	for cur.Next(ctx) {
		var doc struct {
			FollowingUUID string `bson:"followingUuid"`
			RelationType  string `bson:"relationType"`
			FollowingType string `bson:"followingType"`
			CreatedAt     int64  `bson:"followingCreateTime"`
		}
		if err := cur.Decode(&doc); err != nil {
			return nil, err
		}
		relType := NormalizeRelationType(doc.RelationType, doc.FollowingType)
		rows = append(rows, map[string]any{
			"followingAccountId": doc.FollowingUUID,
			"followingType":      relType,
			"relationType":       relType,
			"followedAt":         doc.CreatedAt,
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

func (s *Store) findEdgePrimary(ctx context.Context, actorAccountID, targetAccountID string) (edgeMetaDoc, bool, error) {
	col, err := s.colWrite()
	if err != nil {
		return edgeMetaDoc{}, false, err
	}
	var doc edgeMetaDoc
	err = col.FindOne(
		ctx,
		bson.M{"followerUuid": actorAccountID, "followingUuid": targetAccountID},
		options.FindOne().SetProjection(bson.M{"_id": 0, "relationType": 1, "followingType": 1, "followingCreateTime": 1}),
	).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return edgeMetaDoc{}, false, nil
	}
	if err != nil {
		return edgeMetaDoc{}, false, err
	}
	return doc, true, nil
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
	// Public counters strictly exclude whisper edges.
	followingCount, err = edges.CountDocuments(ctx, publicEdgeFilter(bson.M{"followerUuid": accountID}))
	if err != nil {
		return 0, 0, err
	}
	followersCount, err = edges.CountDocuments(ctx, publicEdgeFilter(bson.M{"followingUuid": accountID}))
	if err != nil {
		return 0, 0, err
	}
	return followingCount, followersCount, nil
}

func (s *Store) checkTierQuota(ctx context.Context, actorAccountID, relationType string, policy RuntimePolicy) error {
	col, err := s.colWrite()
	if err != nil {
		return err
	}
	switch relationType {
	case api.RelationSpecial:
		if policy.MaxSpecialFollowing > 0 {
			n, err := col.CountDocuments(ctx, specialEdgeFilter(bson.M{"followerUuid": actorAccountID}))
			if err != nil {
				return err
			}
			if n >= int64(policy.MaxSpecialFollowing) {
				return api.ErrSpecialLimitExceeded
			}
		}
	case api.RelationWhisper:
		if policy.MaxWhisperFollowing > 0 {
			n, err := col.CountDocuments(ctx, whisperEdgeFilter(bson.M{"followerUuid": actorAccountID}))
			if err != nil {
				return err
			}
			if n >= int64(policy.MaxWhisperFollowing) {
				return api.ErrWhisperLimitExceeded
			}
		}
	}
	return nil
}

// Follow is backward-compatible and idempotent: following an already-followed user succeeds cleanly.
func (s *Store) Follow(ctx context.Context, actorAccountID string, targetUID int64, now int64) error {
	_, err := s.FollowRelation(ctx, actorAccountID, targetUID, "", now)
	return err
}

// FollowRelation idempotently follows targetUID with an optional relationType ("normal", "special", "whisper").
// An empty relationType defaults to "normal" for a new edge and preserves the existing type when already following.
// Whisper follows never increment public counters and always return NotifyTarget=false.
func (s *Store) FollowRelation(ctx context.Context, actorAccountID string, targetUID int64, relationType string, now int64) (api.FollowResult, error) {
	explicit := relationType != ""
	desired := api.RelationNormal
	if explicit {
		v, ok := ValidateRelationType(relationType)
		if !ok {
			return api.FollowResult{}, api.ErrInvalidRelationType
		}
		desired = v
	}

	target, err := s.resolveTarget(ctx, targetUID)
	if err != nil {
		return api.FollowResult{}, err
	}
	if target.AccountID == actorAccountID {
		return api.FollowResult{}, api.ErrCannotFollowSelf
	}
	if s.Blocking != nil {
		blocked, byOther, _, bErr := s.Blocking.BlockRelations(ctx, actorAccountID, target.AccountID, target.UID)
		if bErr != nil {
			return api.FollowResult{}, bErr
		}
		if blocked || byOther {
			return api.FollowResult{}, api.ErrBlocked
		}
	}

	policy := LoadRuntimePolicy(ctx, s.RuntimeCfg, s.MaxFollowing)
	existing, found, err := s.findEdgePrimary(ctx, actorAccountID, target.AccountID)
	if err != nil {
		return api.FollowResult{}, err
	}
	if found {
		curType := NormalizeRelationType(existing.RelationType, existing.FollowingType)
		if !explicit || curType == desired {
			return api.FollowResult{
				TargetAccountID: target.AccountID,
				TargetUID:       target.UID,
				RelationType:    curType,
				Created:         false,
				NotifyTarget:    false,
			}, nil
		}
		return s.switchRelationTypeResolved(ctx, actorAccountID, target, desired, policy, now)
	}

	col, err := s.colWrite()
	if err != nil {
		return api.FollowResult{}, err
	}
	if policy.MaxFollowing > 0 {
		totalCount, cErr := col.CountDocuments(ctx, bson.M{"followerUuid": actorAccountID})
		if cErr != nil {
			return api.FollowResult{}, cErr
		}
		if totalCount >= int64(policy.MaxFollowing) {
			return api.FollowResult{}, api.ErrFollowingLimitExceeded
		}
	}
	if err := s.checkTierQuota(ctx, actorAccountID, desired, policy); err != nil {
		return api.FollowResult{}, err
	}

	res, err := col.UpdateOne(
		ctx,
		bson.M{"followerUuid": actorAccountID, "followingUuid": target.AccountID},
		bson.M{
			"$setOnInsert": bson.M{
				"followerUuid":          actorAccountID,
				"followingUuid":         target.AccountID,
				"relationType":          desired,
				"followingType":         desired,
				"followingCreateTime":   now,
				"followingEditDateTime": now,
			},
		},
		options.UpdateOne().SetUpsert(true),
	)
	if mongo.IsDuplicateKeyError(err) || (err == nil && res.UpsertedCount == 0) {
		if explicit {
			return s.switchRelationTypeResolved(ctx, actorAccountID, target, desired, policy, now)
		}
		curDoc, ok, fErr := s.findEdgePrimary(ctx, actorAccountID, target.AccountID)
		if fErr != nil {
			return api.FollowResult{}, fErr
		}
		curType := desired
		if ok {
			curType = NormalizeRelationType(curDoc.RelationType, curDoc.FollowingType)
		}
		return api.FollowResult{
			TargetAccountID: target.AccountID,
			TargetUID:       target.UID,
			RelationType:    curType,
			Created:         false,
			NotifyTarget:    false,
		}, nil
	}
	if err != nil {
		return api.FollowResult{}, err
	}

	notify := desired != api.RelationWhisper
	if notify {
		if err := s.incCountersOnFollow(ctx, actorAccountID, target.AccountID, now); err != nil {
			return api.FollowResult{}, err
		}
	}
	s.invalidatePeerRec(actorAccountID)
	return api.FollowResult{
		TargetAccountID: target.AccountID,
		TargetUID:       target.UID,
		RelationType:    desired,
		Created:         true,
		NotifyTarget:    notify,
	}, nil
}

// SwitchRelationType atomically switches an existing follow edge between normal, special, and whisper,
// maintaining strict public counter invariants across the whisper visibility boundary.
func (s *Store) SwitchRelationType(ctx context.Context, actorAccountID string, targetUID int64, relationType string, now int64) (api.FollowResult, error) {
	desired, ok := ValidateRelationType(relationType)
	if !ok {
		return api.FollowResult{}, api.ErrInvalidRelationType
	}
	target, err := s.resolveTarget(ctx, targetUID)
	if err != nil {
		return api.FollowResult{}, err
	}
	if target.AccountID == actorAccountID {
		return api.FollowResult{}, api.ErrCannotFollowSelf
	}
	policy := LoadRuntimePolicy(ctx, s.RuntimeCfg, s.MaxFollowing)
	return s.switchRelationTypeResolved(ctx, actorAccountID, target, desired, policy, now)
}

func (s *Store) switchRelationTypeResolved(
	ctx context.Context,
	actorAccountID string,
	target AccountSummary,
	desired string,
	policy RuntimePolicy,
	now int64,
) (api.FollowResult, error) {
	existing, found, err := s.findEdgePrimary(ctx, actorAccountID, target.AccountID)
	if err != nil {
		return api.FollowResult{}, err
	}
	if !found {
		return api.FollowResult{}, api.ErrNotFollowing
	}
	curType := NormalizeRelationType(existing.RelationType, existing.FollowingType)
	if curType == desired {
		return api.FollowResult{
			TargetAccountID: target.AccountID,
			TargetUID:       target.UID,
			RelationType:    desired,
			Created:         false,
			NotifyTarget:    false,
		}, nil
	}
	if err := s.checkTierQuota(ctx, actorAccountID, desired, policy); err != nil {
		return api.FollowResult{}, err
	}

	col, err := s.colWrite()
	if err != nil {
		return api.FollowResult{}, err
	}
	var prev edgeMetaDoc
	err = col.FindOneAndUpdate(
		ctx,
		bson.M{"followerUuid": actorAccountID, "followingUuid": target.AccountID},
		bson.M{
			"$set": bson.M{
				"relationType":          desired,
				"followingType":         desired,
				"followingEditDateTime": now,
			},
		},
		options.FindOneAndUpdate().SetReturnDocument(options.Before),
	).Decode(&prev)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.FollowResult{}, api.ErrNotFollowing
	}
	if err != nil {
		return api.FollowResult{}, err
	}

	prevType := NormalizeRelationType(prev.RelationType, prev.FollowingType)
	prevPublic := prevType != api.RelationWhisper
	nextPublic := desired != api.RelationWhisper
	if prevPublic && !nextPublic {
		if err := s.decCountersOnUnfollow(ctx, actorAccountID, target.AccountID, now); err != nil {
			return api.FollowResult{}, err
		}
	} else if !prevPublic && nextPublic {
		if err := s.incCountersOnFollow(ctx, actorAccountID, target.AccountID, now); err != nil {
			return api.FollowResult{}, err
		}
	}
	s.invalidatePeerRec(actorAccountID)
	return api.FollowResult{
		TargetAccountID: target.AccountID,
		TargetUID:       target.UID,
		RelationType:    desired,
		Created:         false,
		NotifyTarget:    false,
	}, nil
}

// Unfollow is idempotent: deleting a non-existent edge succeeds cleanly.
// Public counters are only decremented when the deleted edge was not a whisper follow.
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
	var deleted edgeMetaDoc
	err = col.FindOneAndDelete(ctx, bson.M{"followerUuid": actorAccountID, "followingUuid": target.AccountID}).Decode(&deleted)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil
	}
	if err != nil {
		return err
	}
	if NormalizeRelationType(deleted.RelationType, deleted.FollowingType) != api.RelationWhisper {
		if err := s.decCountersOnUnfollow(ctx, actorAccountID, target.AccountID, s.nowMillis()); err != nil {
			return err
		}
	}
	if err := s.deleteAliasPair(ctx, actorAccountID, target.AccountID); err != nil {
		return err
	}
	s.invalidatePeerRec(actorAccountID)
	return nil
}

// RemoveFollower atomically removes a public (non-whisper) follower edge where followerUID follows actorAccountID.
// Whisper followers are strictly untouched and never revealed (idempotent no-op).
func (s *Store) RemoveFollower(ctx context.Context, actorAccountID string, followerUID int64) error {
	follower, err := s.resolveTarget(ctx, followerUID)
	if err != nil {
		return err
	}
	if follower.AccountID == actorAccountID {
		return nil
	}
	col, err := s.colWrite()
	if err != nil {
		return err
	}
	var deleted edgeMetaDoc
	err = col.FindOneAndDelete(
		ctx,
		publicEdgeFilter(bson.M{"followerUuid": follower.AccountID, "followingUuid": actorAccountID}),
	).Decode(&deleted)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := s.decCountersOnUnfollow(ctx, follower.AccountID, actorAccountID, s.nowMillis()); err != nil {
		return err
	}
	if err := s.deleteAliasPair(ctx, follower.AccountID, actorAccountID); err != nil {
		return err
	}
	s.invalidatePeerRec(follower.AccountID)
	return nil
}

// RemoveMutual removes both directional follow edges between two accounts and
// reconciles their pre-aggregated public counters without creating a blocking cycle.
func (s *Store) RemoveMutual(ctx context.Context, aAccountID, bAccountID string) error {
	if aAccountID == "" || bAccountID == "" || aAccountID == bAccountID {
		return nil
	}
	col, err := s.colWrite()
	if err != nil {
		return err
	}
	now := s.nowMillis()
	var delAB edgeMetaDoc
	err = col.FindOneAndDelete(ctx, bson.M{"followerUuid": aAccountID, "followingUuid": bAccountID}).Decode(&delAB)
	if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
		return err
	}
	if err == nil {
		if NormalizeRelationType(delAB.RelationType, delAB.FollowingType) != api.RelationWhisper {
			if cErr := s.decCountersOnUnfollow(ctx, aAccountID, bAccountID, now); cErr != nil {
				return cErr
			}
		}
		if aErr := s.deleteAliasPair(ctx, aAccountID, bAccountID); aErr != nil {
			return aErr
		}
		s.invalidatePeerRec(aAccountID)
	}

	var delBA edgeMetaDoc
	err = col.FindOneAndDelete(ctx, bson.M{"followerUuid": bAccountID, "followingUuid": aAccountID}).Decode(&delBA)
	if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
		return err
	}
	if err == nil {
		if NormalizeRelationType(delBA.RelationType, delBA.FollowingType) != api.RelationWhisper {
			if cErr := s.decCountersOnUnfollow(ctx, bAccountID, aAccountID, now); cErr != nil {
				return cErr
			}
		}
		if aErr := s.deleteAliasPair(ctx, bAccountID, aAccountID); aErr != nil {
			return aErr
		}
		s.invalidatePeerRec(bAccountID)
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
		if relType, ok, e := s.outgoingRelation(ctx, viewerAccountID, target.AccountID); e == nil && ok {
			out.IsFollowing = true
			out.RelationType = relType
		}
		// Never reveal whisper follows from target -> viewer in IsFollowedBy or IsMutual.
		if ok, e := s.isPubliclyFollowing(ctx, target.AccountID, viewerAccountID); e == nil {
			out.IsFollowedBy = ok
		}
		out.IsMutual = out.IsFollowing && out.RelationType != api.RelationWhisper && out.IsFollowedBy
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
		ok, err := s.isPubliclyFollowing(ctx, viewerAccountID, targetAccountID)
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
	if q.RelationType != "" {
		if _, ok := ValidateRelationType(q.RelationType); !ok {
			return nil, 0, api.ErrInvalidRelationType
		}
	}
	privacyKey := "followers"
	if following {
		privacyKey = "following"
	}
	if err := s.checkPrivacy(ctx, target.AccountID, q.ViewerAccountID, privacyKey); err != nil {
		return nil, 0, err
	}

	col, err := s.colRead()
	if err != nil {
		return nil, 0, err
	}

	isSelf := q.ViewerAccountID != "" && q.ViewerAccountID == target.AccountID
	var filter bson.M
	var total int64

	if !following {
		// Followers list ALWAYS hides whisper edges (even from target self!).
		filter = publicEdgeFilter(bson.M{"followingUuid": target.AccountID})
		_, followersCount, err := s.readCounters(ctx, target.AccountID, false)
		if err != nil {
			return nil, 0, err
		}
		total = followersCount
	} else {
		if !isSelf {
			// Whisper edges are COMPLETELY hidden from non-self viewers.
			if q.RelationType == api.RelationWhisper {
				return []api.RelationUser{}, 0, nil
			}
			filter = publicEdgeFilter(bson.M{"followerUuid": target.AccountID})
			followingCount, _, err := s.readCounters(ctx, target.AccountID, false)
			if err != nil {
				return nil, 0, err
			}
			total = followingCount
		} else {
			switch {
			case q.RelationType == api.RelationWhisper:
				filter = whisperEdgeFilter(bson.M{"followerUuid": target.AccountID})
				total, err = col.CountDocuments(ctx, filter)
				if err != nil {
					return nil, 0, err
				}
			case q.RelationType == api.RelationSpecial:
				filter = specialEdgeFilter(bson.M{"followerUuid": target.AccountID})
				total, err = col.CountDocuments(ctx, filter)
				if err != nil {
					return nil, 0, err
				}
			case q.RelationType == api.RelationNormal:
				filter = normalEdgeFilter(bson.M{"followerUuid": target.AccountID})
				total, err = col.CountDocuments(ctx, filter)
				if err != nil {
					return nil, 0, err
				}
			case q.IncludeWhisper:
				filter = bson.M{"followerUuid": target.AccountID}
				total, err = col.CountDocuments(ctx, filter)
				if err != nil {
					return nil, 0, err
				}
			default:
				filter = publicEdgeFilter(bson.M{"followerUuid": target.AccountID})
				followingCount, _, err := s.readCounters(ctx, target.AccountID, false)
				if err != nil {
					return nil, 0, err
				}
				total = followingCount
			}
		}
	}

	if total == 0 {
		return []api.RelationUser{}, 0, nil
	}
	page := q.Page
	if page < 1 {
		page = 1
	}
	pageSize := q.PageSize
	if pageSize < 1 {
		pageSize = 20
	}
	skip := int64((page - 1) * pageSize)
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "followingCreateTime", Value: -1}, {Key: "_id", Value: -1}}).
		SetSkip(skip).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)
	var docs []struct {
		FollowerUUID  string `bson:"followerUuid"`
		FollowingUUID string `bson:"followingUuid"`
		RelationType  string `bson:"relationType"`
		FollowingType string `bson:"followingType"`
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
		row := api.RelationUser{AccountID: peerID, FollowedAt: d.CreatedAt}
		if following && isSelf {
			row.RelationType = NormalizeRelationType(d.RelationType, d.FollowingType)
		}
		out = append(out, row)
	}
	s.hydrateRelationUsers(ctx, q.ViewerAccountID, out, ids)
	return out, total, nil
}
