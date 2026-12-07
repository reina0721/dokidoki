package store

import (
	"context"
	"encoding/hex"
	"errors"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// AssetReferences structurally matches assets.references@1 without cross-leaf Go imports.
type AssetReferences interface {
	Attach(ctx context.Context, owner, purpose, entity, slot, name string) error
	Mark(ctx context.Context, entity, stage string) error
	Detach(ctx context.Context, owner, purpose, entity, slot string) error
}

// CircleStore implements api.Store over the ten MongoDB collections owned by domains.circles.
type CircleStore struct {
	DB         docconn.Connection
	Tx         transaction.Transactor
	Clock      clock.Source
	Random     io.Reader
	References AssetReferences
}

func (s *CircleStore) database() (*mongo.Database, error) {
	if s == nil || s.DB == nil {
		return nil, errors.New("circles database unavailable")
	}
	db := docconn.Database(s.DB)
	if db == nil {
		return nil, errors.New("circles database unavailable")
	}
	return db, nil
}

func (s *CircleStore) withTx(ctx context.Context, fn func(context.Context) error) error {
	if s.Tx != nil {
		return s.Tx.Within(ctx, fn)
	}
	return fn(ctx)
}

func (s *CircleStore) nowMillis(explicit int64) int64 {
	if explicit > 0 {
		return explicit
	}
	return clock.Now(s.Clock).UnixMilli()
}

func (s *CircleStore) newUUID(nowMillis int64) (string, error) {
	return entropy.UUIDv7At(entropy.Reader(s.Random), time.UnixMilli(nowMillis))
}

func (s *CircleStore) newInviteCode() (string, error) {
	buf := make([]byte, 6)
	if _, err := io.ReadFull(entropy.Reader(s.Random), buf); err != nil {
		return "", err
	}
	return strings.ToUpper(hex.EncodeToString(buf)), nil
}

func mapAssetRefError(err error) error {
	if err == nil {
		return nil
	}
	if strings.Contains(strings.ToLower(err.Error()), "ownership mismatch") {
		return api.ErrAssetOwnershipMismatch
	}
	return err
}

func (s *CircleStore) syncCircleAssets(ctx context.Context, owner, circleID, oldIcon, newIcon, oldBanner, newBanner string) error {
	if s.References == nil {
		return nil
	}
	entity := "circle/" + circleID
	if newIcon != oldIcon {
		if newIcon != "" {
			if err := s.References.Attach(ctx, owner, api.PurposeCircleIcon, entity, "icon", newIcon); err != nil {
				return mapAssetRefError(err)
			}
		} else if oldIcon != "" {
			if err := s.References.Detach(ctx, owner, api.PurposeCircleIcon, entity, "icon"); err != nil {
				return mapAssetRefError(err)
			}
		}
	}
	if newBanner != oldBanner {
		if newBanner != "" {
			if err := s.References.Attach(ctx, owner, api.PurposeCircleBanner, entity, "banner", newBanner); err != nil {
				return mapAssetRefError(err)
			}
		} else if oldBanner != "" {
			if err := s.References.Detach(ctx, owner, api.PurposeCircleBanner, entity, "banner"); err != nil {
				return mapAssetRefError(err)
			}
		}
	}
	return nil
}

func (s *CircleStore) syncPostAssets(ctx context.Context, owner, postID string, oldKeys, newKeys []string) error {
	if s.References == nil {
		return nil
	}
	entity := "circle-post/" + postID
	for i, key := range newKeys {
		if key == "" {
			continue
		}
		if err := s.References.Attach(ctx, owner, api.PurposeCirclePostImage, entity, "media/"+strconv.Itoa(i), key); err != nil {
			return mapAssetRefError(err)
		}
	}
	for i := len(newKeys); i < len(oldKeys); i++ {
		if err := s.References.Detach(ctx, owner, api.PurposeCirclePostImage, entity, "media/"+strconv.Itoa(i)); err != nil {
			return mapAssetRefError(err)
		}
	}
	return nil
}

func (s *CircleStore) appendModLog(ctx context.Context, db *mongo.Database, in api.ModLogInput) error {
	now := s.nowMillis(in.Now)
	logID, err := s.newUUID(now)
	if err != nil {
		return err
	}
	_, err = db.Collection(circleModLogsCollection).InsertOne(ctx, modLogDoc{
		LogID:          logID,
		CircleID:       in.CircleID,
		ActorAccountID: in.ActorAccountID,
		ActorUID:       in.ActorUID,
		Action:         in.Action,
		TargetType:     in.TargetType,
		TargetID:       in.TargetID,
		TargetUID:      in.TargetUID,
		Reason:         in.Reason,
		Detail:         in.Detail,
		CreatedAt:      now,
	})
	return err
}

// CreateCircle inserts a circle and its founding owner membership atomically.
func (s *CircleStore) CreateCircle(ctx context.Context, in api.CreateCircleInput) (api.Circle, api.Member, error) {
	db, err := s.database()
	if err != nil {
		return api.Circle{}, api.Member{}, err
	}
	now := s.nowMillis(in.Now)
	circleID, err := s.newUUID(now)
	if err != nil {
		return api.Circle{}, api.Member{}, err
	}

	ladder := config.EffectiveLadder(in.RankLadder, nil)
	rankLevel, rankTitle := config.ResolveRank(0, ladder)

	circle := api.Circle{
		CircleID:          circleID,
		Slug:              in.Slug,
		Name:              in.Name,
		Description:       in.Description,
		Category:          in.Category,
		Icon:              in.Icon,
		Banner:            in.Banner,
		Rules:             in.Rules,
		JoinMode:          in.JoinMode,
		QuizQuestions:     in.QuizQuestions,
		QuizPassScore:     in.QuizPassScore,
		ApplicationPrompt: in.ApplicationPrompt,
		RankLadder:        ladder,
		Status:            in.Status,
		OwnerAccountID:    in.OwnerAccountID,
		OwnerUID:          in.OwnerUID,
		MemberCount:       1,
		PostCount:         0,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	ownerMember := api.Member{
		CircleID:  circleID,
		AccountID: in.OwnerAccountID,
		UID:       in.OwnerUID,
		Role:      api.RoleOwner,
		Exp:       0,
		RankLevel: rankLevel,
		RankTitle: rankTitle,
		JoinedAt:  now,
		UpdatedAt: now,
	}

	err = s.withTx(ctx, func(txCtx context.Context) error {
		if in.MaxCirclesPerUser > 0 {
			ownedCount, countErr := db.Collection(circlesCollection).CountDocuments(txCtx, bson.M{
				"ownerAccountId": in.OwnerAccountID,
				"status":         bson.M{"$in": []string{api.CircleStatusPending, api.CircleStatusActive}},
			})
			if countErr != nil {
				return countErr
			}
			if ownedCount >= int64(in.MaxCirclesPerUser) {
				return api.ErrCircleLimitReached
			}
		}
		if _, insErr := db.Collection(circlesCollection).InsertOne(txCtx, toCircleDoc(circle)); insErr != nil {
			if mongo.IsDuplicateKeyError(insErr) {
				return api.ErrCircleSlugTaken
			}
			return insErr
		}
		if _, memErr := db.Collection(circleMembersCollection).InsertOne(txCtx, toMemberDoc(ownerMember)); memErr != nil {
			return memErr
		}
		return s.syncCircleAssets(txCtx, in.OwnerAccountID, circleID, "", in.Icon, "", in.Banner)
	})
	if err != nil {
		return api.Circle{}, api.Member{}, err
	}
	return circle, ownerMember, nil
}

// GetCircle retrieves a circle by circleId or slug.
func (s *CircleStore) GetCircle(ctx context.Context, circleID string) (api.Circle, error) {
	db, err := s.database()
	if err != nil {
		return api.Circle{}, err
	}
	var doc circleDoc
	err = db.Collection(circlesCollection).FindOne(ctx, bson.M{
		"$or": []bson.M{
			{"circleId": circleID},
			{"slug": circleID},
		},
	}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.Circle{}, api.ErrCircleNotFound
	}
	if err != nil {
		return api.Circle{}, err
	}
	return fromCircleDoc(doc), nil
}

// BatchGetCircles fetches multiple circles by circleId.
func (s *CircleStore) BatchGetCircles(ctx context.Context, circleIDs []string) (map[string]api.Circle, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	if len(circleIDs) == 0 {
		return map[string]api.Circle{}, nil
	}
	cursor, err := db.Collection(circlesCollection).Find(ctx, bson.M{"circleId": bson.M{"$in": circleIDs}})
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor close errors on read completion do not invalidate decoded circle records.
		_ = cursor.Close(ctx)
	}()
	out := make(map[string]api.Circle, len(circleIDs))
	for cursor.Next(ctx) {
		var doc circleDoc
		if err := cursor.Decode(&doc); err != nil {
			return nil, err
		}
		c := fromCircleDoc(doc)
		out[c.CircleID] = c
	}
	return out, cursor.Err()
}

// ListCircles returns paginated active public (non-invite_private) circles for directory browsing.
func (s *CircleStore) ListCircles(ctx context.Context, q api.ListCirclesQuery) ([]api.Circle, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizePage(q.Page, q.PageSize)
	filter := bson.M{
		"status":   api.CircleStatusActive,
		"joinMode": bson.M{"$ne": api.JoinModeInvitePrivate},
	}
	if q.Category != "" {
		filter["category"] = q.Category
	}
	if q.Query != "" {
		rx := bson.M{"$regex": regexp.QuoteMeta(q.Query), "$options": "i"}
		filter["$or"] = []bson.M{
			{"name": rx},
			{"description": rx},
			{"slug": rx},
		}
	}

	sortSpec := bson.D{{Key: "memberCount", Value: -1}, {Key: "createdAt", Value: -1}, {Key: "circleId", Value: -1}}
	if q.Sort == api.CircleSortLatest {
		sortSpec = bson.D{{Key: "createdAt", Value: -1}, {Key: "circleId", Value: -1}}
	}

	col := db.Collection(circlesCollection)
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	cursor, err := col.Find(ctx, filter, options.Find().
		SetSort(sortSpec).
		SetSkip(int64((page-1)*pageSize)).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		// Cursor close errors on read completion do not invalidate decoded directory rows.
		_ = cursor.Close(ctx)
	}()

	rows := make([]api.Circle, 0, pageSize)
	for cursor.Next(ctx) {
		var doc circleDoc
		if err := cursor.Decode(&doc); err != nil {
			return nil, 0, err
		}
		rows = append(rows, fromCircleDoc(doc))
	}
	return rows, total, cursor.Err()
}

// UpdateCircle updates mutable profile, rules, and admission settings for a circle.
func (s *CircleStore) UpdateCircle(ctx context.Context, in api.UpdateCircleInput) (api.Circle, error) {
	db, err := s.database()
	if err != nil {
		return api.Circle{}, err
	}
	now := s.nowMillis(in.Now)
	var updated api.Circle
	err = s.withTx(ctx, func(txCtx context.Context) error {
		var cur circleDoc
		if err := db.Collection(circlesCollection).FindOne(txCtx, bson.M{"circleId": in.CircleID}).Decode(&cur); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrCircleNotFound
			}
			return err
		}
		set := bson.M{"updatedAt": now}
		newIcon := cur.Icon
		newBanner := cur.Banner
		if in.Name != nil {
			set["name"] = *in.Name
			cur.Name = *in.Name
		}
		if in.Description != nil {
			set["description"] = *in.Description
			cur.Description = *in.Description
		}
		if in.Category != nil {
			set["category"] = *in.Category
			cur.Category = *in.Category
		}
		if in.Icon != nil {
			set["icon"] = *in.Icon
			newIcon = *in.Icon
		}
		if in.Banner != nil {
			set["banner"] = *in.Banner
			newBanner = *in.Banner
		}
		if in.Rules != nil {
			set["rules"] = *in.Rules
			cur.Rules = *in.Rules
		}
		if in.JoinMode != nil {
			set["joinMode"] = *in.JoinMode
			cur.JoinMode = *in.JoinMode
		}
		if in.QuizQuestionsSet {
			qDocs := toQuizQuestionDocs(in.QuizQuestions)
			set["quizQuestions"] = qDocs
			cur.QuizQuestions = qDocs
		}
		if in.QuizPassScore != nil {
			set["quizPassScore"] = *in.QuizPassScore
			cur.QuizPassScore = *in.QuizPassScore
		}
		if in.ApplicationPrompt != nil {
			set["applicationPrompt"] = *in.ApplicationPrompt
			cur.ApplicationPrompt = *in.ApplicationPrompt
		}
		if err := s.syncCircleAssets(txCtx, in.ActorAccountID, cur.CircleID, cur.Icon, newIcon, cur.Banner, newBanner); err != nil {
			return err
		}
		cur.Icon = newIcon
		cur.Banner = newBanner
		cur.UpdatedAt = now
		if _, err := db.Collection(circlesCollection).UpdateOne(txCtx, bson.M{"circleId": in.CircleID}, bson.M{"$set": set}); err != nil {
			return err
		}
		updated = fromCircleDoc(cur)
		return nil
	})
	return updated, err
}

// ListPendingCircles returns circles awaiting site administrator review.
func (s *CircleStore) ListPendingCircles(ctx context.Context, page, pageSize int) ([]api.Circle, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePage(page, pageSize)
	filter := bson.M{"status": api.CircleStatusPending}
	col := db.Collection(circlesCollection)
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	cursor, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "createdAt", Value: 1}, {Key: "circleId", Value: 1}}).
		SetSkip(int64((page-1)*pageSize)).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		// Cursor close errors on read completion do not invalidate decoded pending circles.
		_ = cursor.Close(ctx)
	}()
	rows := make([]api.Circle, 0, pageSize)
	for cursor.Next(ctx) {
		var doc circleDoc
		if err := cursor.Decode(&doc); err != nil {
			return nil, 0, err
		}
		rows = append(rows, fromCircleDoc(doc))
	}
	return rows, total, cursor.Err()
}

// ApproveCircle activates a pending or rejected circle.
func (s *CircleStore) ApproveCircle(ctx context.Context, circleID string, now int64) (api.Circle, error) {
	db, err := s.database()
	if err != nil {
		return api.Circle{}, err
	}
	ts := s.nowMillis(now)
	var cur circleDoc
	err = db.Collection(circlesCollection).FindOne(ctx, bson.M{"circleId": circleID}).Decode(&cur)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.Circle{}, api.ErrCircleNotFound
	}
	if err != nil {
		return api.Circle{}, err
	}
	if cur.Status == api.CircleStatusActive {
		return api.Circle{}, api.ErrAlreadyReviewed
	}
	res, err := db.Collection(circlesCollection).UpdateOne(ctx,
		bson.M{"circleId": circleID, "status": bson.M{"$in": []string{api.CircleStatusPending, api.CircleStatusRejected}}},
		bson.M{"$set": bson.M{"status": api.CircleStatusActive, "rejectReason": "", "updatedAt": ts}},
	)
	if err != nil {
		return api.Circle{}, err
	}
	if res.MatchedCount == 0 {
		return api.Circle{}, api.ErrAlreadyReviewed
	}
	cur.Status = api.CircleStatusActive
	cur.RejectReason = ""
	cur.UpdatedAt = ts
	return fromCircleDoc(cur), nil
}

// RejectCircle rejects a pending circle with an optional reason.
func (s *CircleStore) RejectCircle(ctx context.Context, circleID, reason string, now int64) (api.Circle, error) {
	db, err := s.database()
	if err != nil {
		return api.Circle{}, err
	}
	ts := s.nowMillis(now)
	var cur circleDoc
	err = db.Collection(circlesCollection).FindOne(ctx, bson.M{"circleId": circleID}).Decode(&cur)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.Circle{}, api.ErrCircleNotFound
	}
	if err != nil {
		return api.Circle{}, err
	}
	if cur.Status != api.CircleStatusPending {
		return api.Circle{}, api.ErrAlreadyReviewed
	}
	res, err := db.Collection(circlesCollection).UpdateOne(ctx,
		bson.M{"circleId": circleID, "status": api.CircleStatusPending},
		bson.M{"$set": bson.M{"status": api.CircleStatusRejected, "rejectReason": reason, "updatedAt": ts}},
	)
	if err != nil {
		return api.Circle{}, err
	}
	if res.MatchedCount == 0 {
		return api.Circle{}, api.ErrAlreadyReviewed
	}
	cur.Status = api.CircleStatusRejected
	cur.RejectReason = reason
	cur.UpdatedAt = ts
	return fromCircleDoc(cur), nil
}

// GetMember returns one account's membership in circleID.
func (s *CircleStore) GetMember(ctx context.Context, circleID, accountID string) (api.Member, bool, error) {
	db, err := s.database()
	if err != nil {
		return api.Member{}, false, err
	}
	var doc memberDoc
	err = db.Collection(circleMembersCollection).FindOne(ctx, bson.M{"circleId": circleID, "accountId": accountID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.Member{}, false, nil
	}
	if err != nil {
		return api.Member{}, false, err
	}
	return fromMemberDoc(doc), true, nil
}

// GetMemberByUID returns one UID's membership in circleID.
func (s *CircleStore) GetMemberByUID(ctx context.Context, circleID string, uid int64) (api.Member, bool, error) {
	db, err := s.database()
	if err != nil {
		return api.Member{}, false, err
	}
	var doc memberDoc
	err = db.Collection(circleMembersCollection).FindOne(ctx, bson.M{"circleId": circleID, "uid": uid}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.Member{}, false, nil
	}
	if err != nil {
		return api.Member{}, false, err
	}
	return fromMemberDoc(doc), true, nil
}

// ListMyCircles returns paginated circles joined by accountID.
func (s *CircleStore) ListMyCircles(ctx context.Context, accountID string, page, pageSize int) ([]api.MyCircleItem, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePage(page, pageSize)
	col := db.Collection(circleMembersCollection)
	filter := bson.M{"accountId": accountID}
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	cursor, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "joinedAt", Value: -1}}).
		SetSkip(int64((page-1)*pageSize)).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		// Cursor close errors on read completion do not invalidate decoded membership rows.
		_ = cursor.Close(ctx)
	}()

	var members []api.Member
	circleIDs := make([]string, 0, pageSize)
	for cursor.Next(ctx) {
		var doc memberDoc
		if err := cursor.Decode(&doc); err != nil {
			return nil, 0, err
		}
		m := fromMemberDoc(doc)
		members = append(members, m)
		circleIDs = append(circleIDs, m.CircleID)
	}
	if err := cursor.Err(); err != nil {
		return nil, 0, err
	}
	circlesMap, err := s.BatchGetCircles(ctx, circleIDs)
	if err != nil {
		return nil, 0, err
	}
	items := make([]api.MyCircleItem, 0, len(members))
	for _, m := range members {
		c, ok := circlesMap[m.CircleID]
		if !ok {
			continue
		}
		items = append(items, api.MyCircleItem{Circle: c, Membership: m})
	}
	return items, total, nil
}

// JoinDirect adds a user directly to an active circle (used by open and quiz join modes).
func (s *CircleStore) JoinDirect(ctx context.Context, circleID, accountID string, uid int64, ladder []api.RankTier, now int64) (api.Member, error) {
	db, err := s.database()
	if err != nil {
		return api.Member{}, err
	}
	ts := s.nowMillis(now)
	rankLevel, rankTitle := config.ResolveRank(0, ladder)
	member := api.Member{
		CircleID:  circleID,
		AccountID: accountID,
		UID:       uid,
		Role:      api.RoleMember,
		Exp:       0,
		RankLevel: rankLevel,
		RankTitle: rankTitle,
		JoinedAt:  ts,
		UpdatedAt: ts,
	}
	err = s.withTx(ctx, func(txCtx context.Context) error {
		if _, err := db.Collection(circleMembersCollection).InsertOne(txCtx, toMemberDoc(member)); err != nil {
			if mongo.IsDuplicateKeyError(err) {
				return api.ErrAlreadyMember
			}
			return err
		}
		_, err := db.Collection(circlesCollection).UpdateOne(txCtx,
			bson.M{"circleId": circleID},
			bson.M{"$inc": bson.M{"memberCount": 1}, "$set": bson.M{"updatedAt": ts}},
		)
		return err
	})
	return member, err
}

// RedeemInviteAndJoin atomically consumes an invite use and inserts membership.
func (s *CircleStore) RedeemInviteAndJoin(ctx context.Context, circleID, code, accountID string, uid int64, ladder []api.RankTier, now int64) (api.Member, error) {
	db, err := s.database()
	if err != nil {
		return api.Member{}, err
	}
	ts := s.nowMillis(now)
	rankLevel, rankTitle := config.ResolveRank(0, ladder)
	member := api.Member{
		CircleID:  circleID,
		AccountID: accountID,
		UID:       uid,
		Role:      api.RoleMember,
		Exp:       0,
		RankLevel: rankLevel,
		RankTitle: rankTitle,
		JoinedAt:  ts,
		UpdatedAt: ts,
	}
	err = s.withTx(ctx, func(txCtx context.Context) error {
		filter := bson.M{
			"circleId": circleID,
			"code":     code,
			"revoked":  false,
			"$and": []bson.M{
				{"$or": []bson.M{{"expiresAt": int64(0)}, {"expiresAt": bson.M{"$gt": ts}}}},
				{"$or": []bson.M{
					{"maxUses": 0},
					{"$expr": bson.M{"$lt": []string{"$usedCount", "$maxUses"}}},
				}},
			},
		}
		res, updErr := db.Collection(circleInvitesCollection).UpdateOne(txCtx, filter, bson.M{"$inc": bson.M{"usedCount": 1}})
		if updErr != nil {
			return updErr
		}
		if res.MatchedCount == 0 {
			return api.ErrInvalidInvite
		}
		if _, insErr := db.Collection(circleMembersCollection).InsertOne(txCtx, toMemberDoc(member)); insErr != nil {
			if mongo.IsDuplicateKeyError(insErr) {
				return api.ErrAlreadyMember
			}
			return insErr
		}
		_, updCircleErr := db.Collection(circlesCollection).UpdateOne(txCtx,
			bson.M{"circleId": circleID},
			bson.M{"$inc": bson.M{"memberCount": 1}, "$set": bson.M{"updatedAt": ts}},
		)
		return updCircleErr
	})
	return member, err
}

// LeaveCircle removes a non-owner member and decrements memberCount.
func (s *CircleStore) LeaveCircle(ctx context.Context, circleID, accountID string, now int64) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	ts := s.nowMillis(now)
	return s.withTx(ctx, func(txCtx context.Context) error {
		var mem memberDoc
		err := db.Collection(circleMembersCollection).FindOne(txCtx, bson.M{"circleId": circleID, "accountId": accountID}).Decode(&mem)
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.ErrNotMember
		}
		if err != nil {
			return err
		}
		if mem.Role == api.RoleOwner {
			return api.ErrOwnerCannotLeave
		}
		res, err := db.Collection(circleMembersCollection).DeleteOne(txCtx, bson.M{"circleId": circleID, "accountId": accountID})
		if err != nil {
			return err
		}
		if res.DeletedCount == 0 {
			return api.ErrNotMember
		}
		_, err = db.Collection(circlesCollection).UpdateOne(txCtx,
			bson.M{"circleId": circleID, "memberCount": bson.M{"$gt": 0}},
			bson.M{"$inc": bson.M{"memberCount": -1}, "$set": bson.M{"updatedAt": ts}},
		)
		return err
	})
}

// CreateJoinRequest records a pending application for an application-mode circle.
func (s *CircleStore) CreateJoinRequest(ctx context.Context, in api.CreateJoinRequestInput) (api.JoinRequest, error) {
	db, err := s.database()
	if err != nil {
		return api.JoinRequest{}, err
	}
	ts := s.nowMillis(in.Now)
	reqID, err := s.newUUID(ts)
	if err != nil {
		return api.JoinRequest{}, err
	}
	doc := joinRequestDoc{
		RequestID: reqID,
		CircleID:  in.CircleID,
		AccountID: in.AccountID,
		UID:       in.UID,
		Message:   in.Message,
		Status:    api.JoinRequestPending,
		CreatedAt: ts,
	}
	err = s.withTx(ctx, func(txCtx context.Context) error {
		existing, countErr := db.Collection(circleJoinRequestCollection).CountDocuments(txCtx, bson.M{
			"circleId":  in.CircleID,
			"accountId": in.AccountID,
			"status":    api.JoinRequestPending,
		})
		if countErr != nil {
			return countErr
		}
		if existing > 0 {
			return api.ErrJoinRequestPending
		}
		_, insErr := db.Collection(circleJoinRequestCollection).InsertOne(txCtx, doc)
		return insErr
	})
	return fromJoinRequestDoc(doc), err
}

// ListJoinRequests returns paginated join requests for circleID, optionally filtered by status.
func (s *CircleStore) ListJoinRequests(ctx context.Context, circleID, status string, page, pageSize int) ([]api.JoinRequest, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePage(page, pageSize)
	filter := bson.M{"circleId": circleID}
	if status != "" && status != "all" {
		filter["status"] = status
	}
	col := db.Collection(circleJoinRequestCollection)
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	cursor, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "createdAt", Value: -1}, {Key: "requestId", Value: -1}}).
		SetSkip(int64((page-1)*pageSize)).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		// Cursor close errors on read completion do not invalidate decoded join requests.
		_ = cursor.Close(ctx)
	}()
	rows := make([]api.JoinRequest, 0, pageSize)
	for cursor.Next(ctx) {
		var doc joinRequestDoc
		if err := cursor.Decode(&doc); err != nil {
			return nil, 0, err
		}
		rows = append(rows, fromJoinRequestDoc(doc))
	}
	return rows, total, cursor.Err()
}

// ApproveJoinRequest marks a pending request approved, adds the applicant as a member, and logs the action.
func (s *CircleStore) ApproveJoinRequest(ctx context.Context, circleID, requestID, reviewerAccountID string, reviewerUID int64, note string, ladder []api.RankTier, now int64) (api.JoinRequest, api.Member, error) {
	db, err := s.database()
	if err != nil {
		return api.JoinRequest{}, api.Member{}, err
	}
	ts := s.nowMillis(now)
	var outReq api.JoinRequest
	var outMem api.Member
	err = s.withTx(ctx, func(txCtx context.Context) error {
		var req joinRequestDoc
		if err := db.Collection(circleJoinRequestCollection).FindOne(txCtx, bson.M{"circleId": circleID, "requestId": requestID}).Decode(&req); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrJoinRequestNotFound
			}
			return err
		}
		if req.Status != api.JoinRequestPending {
			return api.ErrJoinRequestReviewed
		}
		res, err := db.Collection(circleJoinRequestCollection).UpdateOne(txCtx,
			bson.M{"circleId": circleID, "requestId": requestID, "status": api.JoinRequestPending},
			bson.M{"$set": bson.M{
				"status":            api.JoinRequestApproved,
				"reviewNote":        note,
				"reviewerAccountId": reviewerAccountID,
				"reviewedAt":        ts,
			}},
		)
		if err != nil {
			return err
		}
		if res.MatchedCount == 0 {
			return api.ErrJoinRequestReviewed
		}
		req.Status = api.JoinRequestApproved
		req.ReviewNote = note
		req.ReviewerAccountID = reviewerAccountID
		req.ReviewedAt = ts
		outReq = fromJoinRequestDoc(req)

		rankLevel, rankTitle := config.ResolveRank(0, ladder)
		mem := api.Member{
			CircleID:  circleID,
			AccountID: req.AccountID,
			UID:       req.UID,
			Role:      api.RoleMember,
			RankLevel: rankLevel,
			RankTitle: rankTitle,
			JoinedAt:  ts,
			UpdatedAt: ts,
		}
		_, insErr := db.Collection(circleMembersCollection).InsertOne(txCtx, toMemberDoc(mem))
		if insErr != nil {
			if !mongo.IsDuplicateKeyError(insErr) {
				return insErr
			}
			var existing memberDoc
			if err := db.Collection(circleMembersCollection).FindOne(txCtx, bson.M{"circleId": circleID, "accountId": req.AccountID}).Decode(&existing); err != nil {
				return err
			}
			outMem = fromMemberDoc(existing)
		} else {
			outMem = mem
			if _, err := db.Collection(circlesCollection).UpdateOne(txCtx,
				bson.M{"circleId": circleID},
				bson.M{"$inc": bson.M{"memberCount": 1}, "$set": bson.M{"updatedAt": ts}},
			); err != nil {
				return err
			}
		}
		return s.appendModLog(txCtx, db, api.ModLogInput{
			CircleID:       circleID,
			ActorAccountID: reviewerAccountID,
			ActorUID:       reviewerUID,
			Action:         api.ModActionJoinApprove,
			TargetType:     "join_request",
			TargetID:       requestID,
			TargetUID:      req.UID,
			Reason:         note,
			Now:            ts,
		})
	})
	return outReq, outMem, err
}

// RejectJoinRequest marks a pending request rejected and logs the moderation action.
func (s *CircleStore) RejectJoinRequest(ctx context.Context, circleID, requestID, reviewerAccountID string, reviewerUID int64, note string, now int64) (api.JoinRequest, error) {
	db, err := s.database()
	if err != nil {
		return api.JoinRequest{}, err
	}
	ts := s.nowMillis(now)
	var outReq api.JoinRequest
	err = s.withTx(ctx, func(txCtx context.Context) error {
		var req joinRequestDoc
		if err := db.Collection(circleJoinRequestCollection).FindOne(txCtx, bson.M{"circleId": circleID, "requestId": requestID}).Decode(&req); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrJoinRequestNotFound
			}
			return err
		}
		if req.Status != api.JoinRequestPending {
			return api.ErrJoinRequestReviewed
		}
		res, err := db.Collection(circleJoinRequestCollection).UpdateOne(txCtx,
			bson.M{"circleId": circleID, "requestId": requestID, "status": api.JoinRequestPending},
			bson.M{"$set": bson.M{
				"status":            api.JoinRequestRejected,
				"reviewNote":        note,
				"reviewerAccountId": reviewerAccountID,
				"reviewedAt":        ts,
			}},
		)
		if err != nil {
			return err
		}
		if res.MatchedCount == 0 {
			return api.ErrJoinRequestReviewed
		}
		req.Status = api.JoinRequestRejected
		req.ReviewNote = note
		req.ReviewerAccountID = reviewerAccountID
		req.ReviewedAt = ts
		outReq = fromJoinRequestDoc(req)
		return s.appendModLog(txCtx, db, api.ModLogInput{
			CircleID:       circleID,
			ActorAccountID: reviewerAccountID,
			ActorUID:       reviewerUID,
			Action:         api.ModActionJoinReject,
			TargetType:     "join_request",
			TargetID:       requestID,
			TargetUID:      req.UID,
			Reason:         note,
			Now:            ts,
		})
	})
	return outReq, err
}

// CreateInvite creates a bounded-use / bounded-expiry private invite code for circleID.
func (s *CircleStore) CreateInvite(ctx context.Context, in api.CreateInviteInput) (api.Invite, error) {
	db, err := s.database()
	if err != nil {
		return api.Invite{}, err
	}
	ts := s.nowMillis(in.Now)
	inviteID, err := s.newUUID(ts)
	if err != nil {
		return api.Invite{}, err
	}
	code, err := s.newInviteCode()
	if err != nil {
		return api.Invite{}, err
	}
	doc := inviteDoc{
		InviteID:         inviteID,
		CircleID:         in.CircleID,
		Code:             code,
		CreatorAccountID: in.CreatorAccountID,
		CreatorUID:       in.CreatorUID,
		Note:             in.Note,
		MaxUses:          in.MaxUses,
		UsedCount:        0,
		ExpiresAt:        in.ExpiresAt,
		Revoked:          false,
		CreatedAt:        ts,
	}
	if _, err := db.Collection(circleInvitesCollection).InsertOne(ctx, doc); err != nil {
		return api.Invite{}, err
	}
	return fromInviteDoc(doc), nil
}

// UpdateMemberRole updates a member's autonomous governance role and writes an immutable mod log.
// When newRole == "owner", ownership transfers atomically and the prior owner becomes "admin".
func (s *CircleStore) UpdateMemberRole(ctx context.Context, circleID string, targetUID int64, newRole, actorAccountID string, actorUID int64, reason string, now int64) (api.Member, error) {
	db, err := s.database()
	if err != nil {
		return api.Member{}, err
	}
	ts := s.nowMillis(now)
	var updated api.Member
	err = s.withTx(ctx, func(txCtx context.Context) error {
		var target memberDoc
		if err := db.Collection(circleMembersCollection).FindOne(txCtx, bson.M{"circleId": circleID, "uid": targetUID}).Decode(&target); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrNotMember
			}
			return err
		}
		oldRole := target.Role
		if newRole == api.RoleOwner {
			if _, err := db.Collection(circleMembersCollection).UpdateOne(txCtx,
				bson.M{"circleId": circleID, "accountId": actorAccountID},
				bson.M{"$set": bson.M{"role": api.RoleAdmin, "updatedAt": ts}},
			); err != nil {
				return err
			}
			if _, err := db.Collection(circlesCollection).UpdateOne(txCtx,
				bson.M{"circleId": circleID},
				bson.M{"$set": bson.M{"ownerAccountId": target.AccountID, "ownerUid": target.UID, "updatedAt": ts}},
			); err != nil {
				return err
			}
		}
		if _, err := db.Collection(circleMembersCollection).UpdateOne(txCtx,
			bson.M{"circleId": circleID, "uid": targetUID},
			bson.M{"$set": bson.M{"role": newRole, "updatedAt": ts}},
		); err != nil {
			return err
		}
		target.Role = newRole
		target.UpdatedAt = ts
		updated = fromMemberDoc(target)
		return s.appendModLog(txCtx, db, api.ModLogInput{
			CircleID:       circleID,
			ActorAccountID: actorAccountID,
			ActorUID:       actorUID,
			Action:         api.ModActionRoleChange,
			TargetType:     "member",
			TargetID:       target.AccountID,
			TargetUID:      target.UID,
			Reason:         reason,
			Detail:         oldRole + " -> " + newRole,
			Now:            ts,
		})
	})
	return updated, err
}

func normalizePage(page, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	return page, pageSize
}
