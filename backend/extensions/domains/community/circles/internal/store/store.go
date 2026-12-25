package store

import (
	"context"
	"encoding/hex"
	"errors"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/internal/config"
)

// AssetReferences structurally matches assets.references@1 without cross-leaf Go imports.
type AssetReferences interface {
	Attach(ctx context.Context, owner, purpose, entity, slot, name string) error
	Mark(ctx context.Context, entity, stage string) error
	Detach(ctx context.Context, owner, purpose, entity, slot string) error
}

// CircleStore implements api.Store over the ten datastore collections owned by domains.circles.
type CircleStore struct {
	Store      datastore.Store
	Clock      clock.Source
	Random     io.Reader
	References AssetReferences
}

func (s *CircleStore) ds() (datastore.Store, error) {
	if s == nil || s.Store == nil {
		return nil, errors.New("circles datastore unavailable")
	}
	return s.Store, nil
}

func (s *CircleStore) withTx(ctx context.Context, fn func(context.Context) error) error {
	if s != nil && s.Store != nil {
		return s.Store.WithinTx(ctx, fn)
	}
	return fn(ctx)
}

func (s *CircleStore) detachTx(ctx context.Context) context.Context {
	if s != nil && s.Store != nil {
		return s.Store.DetachTx(ctx)
	}
	return ctx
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
	extCtx := s.detachTx(ctx)
	entity := "circle/" + circleID
	if newIcon != oldIcon {
		if newIcon != "" {
			if err := s.References.Attach(extCtx, owner, api.PurposeCircleIcon, entity, "icon", newIcon); err != nil {
				return mapAssetRefError(err)
			}
		} else if oldIcon != "" {
			if err := s.References.Detach(extCtx, owner, api.PurposeCircleIcon, entity, "icon"); err != nil {
				return mapAssetRefError(err)
			}
		}
	}
	if newBanner != oldBanner {
		if newBanner != "" {
			if err := s.References.Attach(extCtx, owner, api.PurposeCircleBanner, entity, "banner", newBanner); err != nil {
				return mapAssetRefError(err)
			}
		} else if oldBanner != "" {
			if err := s.References.Detach(extCtx, owner, api.PurposeCircleBanner, entity, "banner"); err != nil {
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
	extCtx := s.detachTx(ctx)
	entity := "circle-post/" + postID
	for i, key := range newKeys {
		if key == "" {
			continue
		}
		if err := s.References.Attach(extCtx, owner, api.PurposeCirclePostImage, entity, "media/"+strconv.Itoa(i), key); err != nil {
			return mapAssetRefError(err)
		}
	}
	for i := len(newKeys); i < len(oldKeys); i++ {
		if err := s.References.Detach(extCtx, owner, api.PurposeCirclePostImage, entity, "media/"+strconv.Itoa(i)); err != nil {
			return mapAssetRefError(err)
		}
	}
	return nil
}

func (s *CircleStore) appendModLog(ctx context.Context, ds datastore.Store, in api.ModLogInput) error {
	now := s.nowMillis(in.Now)
	logID, err := s.newUUID(now)
	if err != nil {
		return err
	}
	return ds.Collection(circleModLogsCollection).InsertOne(ctx, modLogDoc{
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
}

// CreateCircle inserts a circle and its founding owner membership atomically.
func (s *CircleStore) CreateCircle(ctx context.Context, in api.CreateCircleInput) (api.Circle, api.Member, error) {
	ds, err := s.ds()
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
			ownedCount, countErr := ds.Collection(circlesCollection).Count(txCtx, datastore.And(
				datastore.Eq("ownerAccountId", in.OwnerAccountID),
				datastore.In("status", []string{api.CircleStatusPending, api.CircleStatusActive}),
			))
			if countErr != nil {
				return countErr
			}
			if ownedCount >= int64(in.MaxCirclesPerUser) {
				return api.ErrCircleLimitReached
			}
		}
		if insErr := ds.Collection(circlesCollection).InsertOne(txCtx, toCircleDoc(circle)); insErr != nil {
			if errors.Is(insErr, datastore.ErrDuplicateKey) {
				return api.ErrCircleSlugTaken
			}
			return insErr
		}
		return ds.Collection(circleMembersCollection).InsertOne(txCtx, toMemberDoc(ownerMember))
	})
	if err != nil {
		return api.Circle{}, api.Member{}, err
	}
	if err := s.syncCircleAssets(ctx, in.OwnerAccountID, circleID, "", in.Icon, "", in.Banner); err != nil {
		cleanupCtx := s.detachTx(context.WithoutCancel(ctx))
		_ = s.withTx(cleanupCtx, func(txCtx context.Context) error {
			_, _ = ds.Collection(circleMembersCollection).DeleteOne(txCtx, datastore.And(
				datastore.Eq("circleId", circleID),
				datastore.Eq("accountId", in.OwnerAccountID),
			))
			_, _ = ds.Collection(circlesCollection).DeleteOne(txCtx, datastore.Eq("circleId", circleID))
			return nil
		})
		return api.Circle{}, api.Member{}, err
	}
	return circle, ownerMember, nil
}

// GetCircle retrieves a circle by circleId or slug.
func (s *CircleStore) GetCircle(ctx context.Context, circleID string) (api.Circle, error) {
	ds, err := s.ds()
	if err != nil {
		return api.Circle{}, err
	}
	var doc circleDoc
	err = ds.Collection(circlesCollection).FindOne(ctx, datastore.Or(
		datastore.Eq("circleId", circleID),
		datastore.Eq("slug", circleID),
	), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Circle{}, api.ErrCircleNotFound
	}
	if err != nil {
		return api.Circle{}, err
	}
	return fromCircleDoc(doc), nil
}

// BatchGetCircles fetches multiple circles by circleId.
func (s *CircleStore) BatchGetCircles(ctx context.Context, circleIDs []string) (map[string]api.Circle, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, err
	}
	if len(circleIDs) == 0 {
		return map[string]api.Circle{}, nil
	}
	var docs []circleDoc
	if err := ds.Collection(circlesCollection).Find(ctx, datastore.In("circleId", circleIDs), datastore.FindOptions{}, &docs); err != nil {
		return nil, err
	}
	out := make(map[string]api.Circle, len(docs))
	for _, doc := range docs {
		c := fromCircleDoc(doc)
		out[c.CircleID] = c
	}
	return out, nil
}

// ListCircles returns paginated active public (non-invite_private) circles for directory browsing.
func (s *CircleStore) ListCircles(ctx context.Context, q api.ListCirclesQuery) ([]api.Circle, int64, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizePage(q.Page, q.PageSize)
	clauses := []datastore.Filter{
		datastore.Eq("status", api.CircleStatusActive),
		datastore.Ne("joinMode", api.JoinModeInvitePrivate),
	}
	if q.Category != "" {
		clauses = append(clauses, datastore.Eq("category", q.Category))
	}
	if q.Query != "" {
		clauses = append(clauses, datastore.Or(
			datastore.Contains("name", q.Query, true),
			datastore.Contains("description", q.Query, true),
			datastore.Contains("slug", q.Query, true),
		))
	}
	filter := datastore.And(clauses...)

	sortSpec := []datastore.SortField{
		datastore.Desc("memberCount"),
		datastore.Desc("createdAt"),
		datastore.Desc("circleId"),
	}
	if q.Sort == api.CircleSortLatest {
		sortSpec = []datastore.SortField{
			datastore.Desc("createdAt"),
			datastore.Desc("circleId"),
		}
	}

	col := ds.Collection(circlesCollection)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	var docs []circleDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  sortSpec,
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}

	rows := make([]api.Circle, 0, len(docs))
	for _, doc := range docs {
		rows = append(rows, fromCircleDoc(doc))
	}
	return rows, total, nil
}

// UpdateCircle updates mutable profile, rules, and admission settings for a circle.
func (s *CircleStore) UpdateCircle(ctx context.Context, in api.UpdateCircleInput) (api.Circle, error) {
	ds, err := s.ds()
	if err != nil {
		return api.Circle{}, err
	}
	now := s.nowMillis(in.Now)

	var cur circleDoc
	if err := ds.Collection(circlesCollection).FindOne(ctx, datastore.Eq("circleId", in.CircleID), datastore.FindOneOptions{}, &cur); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.Circle{}, api.ErrCircleNotFound
		}
		return api.Circle{}, err
	}

	mut := datastore.NewMutation().Set("updatedAt", now)
	newIcon := cur.Icon
	newBanner := cur.Banner
	if in.Name != nil {
		mut = mut.Set("name", *in.Name)
		cur.Name = *in.Name
	}
	if in.Description != nil {
		mut = mut.Set("description", *in.Description)
		cur.Description = *in.Description
	}
	if in.Category != nil {
		mut = mut.Set("category", *in.Category)
		cur.Category = *in.Category
	}
	if in.Icon != nil {
		mut = mut.Set("icon", *in.Icon)
		newIcon = *in.Icon
	}
	if in.Banner != nil {
		mut = mut.Set("banner", *in.Banner)
		newBanner = *in.Banner
	}
	if in.Rules != nil {
		mut = mut.Set("rules", *in.Rules)
		cur.Rules = *in.Rules
	}
	if in.JoinMode != nil {
		mut = mut.Set("joinMode", *in.JoinMode)
		cur.JoinMode = *in.JoinMode
	}
	if in.QuizQuestionsSet {
		qDocs := toQuizQuestionDocs(in.QuizQuestions)
		mut = mut.Set("quizQuestions", qDocs)
		cur.QuizQuestions = qDocs
	}
	if in.QuizPassScore != nil {
		mut = mut.Set("quizPassScore", *in.QuizPassScore)
		cur.QuizPassScore = *in.QuizPassScore
	}
	if in.ApplicationPrompt != nil {
		mut = mut.Set("applicationPrompt", *in.ApplicationPrompt)
		cur.ApplicationPrompt = *in.ApplicationPrompt
	}

	if err := s.syncCircleAssets(ctx, in.ActorAccountID, cur.CircleID, cur.Icon, newIcon, cur.Banner, newBanner); err != nil {
		return api.Circle{}, err
	}
	cur.Icon = newIcon
	cur.Banner = newBanner
	cur.UpdatedAt = now
	if _, err := ds.Collection(circlesCollection).UpdateOne(ctx, datastore.Eq("circleId", in.CircleID), mut, false); err != nil {
		return api.Circle{}, err
	}
	return fromCircleDoc(cur), nil
}

// ListPendingCircles returns circles awaiting site administrator review.
func (s *CircleStore) ListPendingCircles(ctx context.Context, page, pageSize int) ([]api.Circle, int64, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePage(page, pageSize)
	filter := datastore.Eq("status", api.CircleStatusPending)
	col := ds.Collection(circlesCollection)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	var docs []circleDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Asc("createdAt"), datastore.Asc("circleId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	rows := make([]api.Circle, 0, len(docs))
	for _, doc := range docs {
		rows = append(rows, fromCircleDoc(doc))
	}
	return rows, total, nil
}

// ListAdminCircles returns circles across all statuses for site administrator governance.
func (s *CircleStore) ListAdminCircles(ctx context.Context, q api.AdminListCirclesQuery) ([]api.Circle, int64, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizePage(q.Page, q.PageSize)
	var clauses []datastore.Filter
	if q.Status != "" && q.Status != "all" {
		clauses = append(clauses, datastore.Eq("status", q.Status))
	}
	if q.Category != "" {
		clauses = append(clauses, datastore.Eq("category", q.Category))
	}
	if q.Query != "" {
		clauses = append(clauses, datastore.Or(
			datastore.Contains("name", q.Query, true),
			datastore.Contains("description", q.Query, true),
			datastore.Contains("slug", q.Query, true),
		))
	}
	filter := datastore.All()
	if len(clauses) > 0 {
		filter = datastore.And(clauses...)
	}
	col := ds.Collection(circlesCollection)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	var docs []circleDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("circleId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	rows := make([]api.Circle, 0, len(docs))
	for _, doc := range docs {
		rows = append(rows, fromCircleDoc(doc))
	}
	return rows, total, nil
}

// AdminUpdateCircle updates a circle's status (such as freeze/unfreeze) and/or transfers ownership.
func (s *CircleStore) AdminUpdateCircle(ctx context.Context, in api.AdminUpdateCircleInput) (api.Circle, error) {
	ds, err := s.ds()
	if err != nil {
		return api.Circle{}, err
	}
	ts := s.nowMillis(in.Now)
	var updated api.Circle
	err = s.withTx(ctx, func(txCtx context.Context) error {
		var cur circleDoc
		findErr := ds.Collection(circlesCollection).FindOne(txCtx, datastore.Or(
			datastore.Eq("circleId", in.CircleID),
			datastore.Eq("slug", in.CircleID),
		), datastore.FindOneOptions{}, &cur)
		if errors.Is(findErr, datastore.ErrNotFound) {
			return api.ErrCircleNotFound
		}
		if findErr != nil {
			return findErr
		}
		mut := datastore.NewMutation().Set("updatedAt", ts)
		var details []string
		if in.Status != nil && *in.Status != cur.Status {
			details = append(details, "status:"+cur.Status+"->"+*in.Status)
			mut = mut.Set("status", *in.Status)
			cur.Status = *in.Status
			if *in.Status == api.CircleStatusActive && in.RejectReason == nil {
				mut = mut.Set("rejectReason", "")
				cur.RejectReason = ""
			}
		}
		if in.RejectReason != nil {
			mut = mut.Set("rejectReason", *in.RejectReason)
			cur.RejectReason = *in.RejectReason
		}
		var targetUID int64
		if in.OwnerAccountID != nil && *in.OwnerAccountID != "" && *in.OwnerAccountID != cur.OwnerAccountID {
			newOwnerAcc := *in.OwnerAccountID
			var newOwnerUID int64
			if in.OwnerUID != nil {
				newOwnerUID = *in.OwnerUID
			}
			targetUID = newOwnerUID
			details = append(details, "owner:"+strconv.FormatInt(cur.OwnerUID, 10)+"->"+strconv.FormatInt(newOwnerUID, 10))
			if _, demErr := ds.Collection(circleMembersCollection).UpdateOne(txCtx,
				datastore.And(
					datastore.Eq("circleId", cur.CircleID),
					datastore.Eq("accountId", cur.OwnerAccountID),
				),
				datastore.NewMutation().Set("role", api.RoleAdmin).Set("updatedAt", ts),
				false,
			); demErr != nil {
				return demErr
			}
			var existingMem memberDoc
			memErr := ds.Collection(circleMembersCollection).FindOne(txCtx, datastore.And(
				datastore.Eq("circleId", cur.CircleID),
				datastore.Eq("accountId", newOwnerAcc),
			), datastore.FindOneOptions{}, &existingMem)
			switch {
			case memErr == nil:
				if _, promErr := ds.Collection(circleMembersCollection).UpdateOne(txCtx,
					datastore.And(
						datastore.Eq("circleId", cur.CircleID),
						datastore.Eq("accountId", newOwnerAcc),
					),
					datastore.NewMutation().Set("role", api.RoleOwner).Set("uid", newOwnerUID).Set("updatedAt", ts),
					false,
				); promErr != nil {
					return promErr
				}
			case errors.Is(memErr, datastore.ErrNotFound):
				ladder := config.EffectiveLadder(fromCircleDoc(cur).RankLadder, nil)
				rankLevel, rankTitle := config.ResolveRank(0, ladder)
				newMem := api.Member{
					CircleID:  cur.CircleID,
					AccountID: newOwnerAcc,
					UID:       newOwnerUID,
					Role:      api.RoleOwner,
					RankLevel: rankLevel,
					RankTitle: rankTitle,
					JoinedAt:  ts,
					UpdatedAt: ts,
				}
				if insErr := ds.Collection(circleMembersCollection).InsertOne(txCtx, toMemberDoc(newMem)); insErr != nil {
					return insErr
				}
				mut = mut.Inc("memberCount", int64(1))
				cur.MemberCount++
			default:
				return memErr
			}
			mut = mut.Set("ownerAccountId", newOwnerAcc).Set("ownerUid", newOwnerUID)
			cur.OwnerAccountID = newOwnerAcc
			cur.OwnerUID = newOwnerUID
		}
		if _, updErr := ds.Collection(circlesCollection).UpdateOne(txCtx, datastore.Eq("circleId", cur.CircleID), mut, false); updErr != nil {
			return updErr
		}
		cur.UpdatedAt = ts
		updated = fromCircleDoc(cur)
		return s.appendModLog(txCtx, ds, api.ModLogInput{
			CircleID:       cur.CircleID,
			ActorAccountID: in.ActorAccountID,
			ActorUID:       in.ActorUID,
			Action:         api.ModActionAdminUpdate,
			TargetType:     "circle",
			TargetID:       cur.CircleID,
			TargetUID:      targetUID,
			Reason:         in.Reason,
			Detail:         strings.Join(details, "; "),
			Now:            ts,
		})
	})
	return updated, err
}

// ApproveCircle activates a pending or rejected circle.
func (s *CircleStore) ApproveCircle(ctx context.Context, circleID string, now int64) (api.Circle, error) {
	ds, err := s.ds()
	if err != nil {
		return api.Circle{}, err
	}
	ts := s.nowMillis(now)
	var cur circleDoc
	err = ds.Collection(circlesCollection).FindOne(ctx, datastore.Eq("circleId", circleID), datastore.FindOneOptions{}, &cur)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Circle{}, api.ErrCircleNotFound
	}
	if err != nil {
		return api.Circle{}, err
	}
	if cur.Status == api.CircleStatusActive {
		return api.Circle{}, api.ErrAlreadyReviewed
	}
	res, err := ds.Collection(circlesCollection).UpdateOne(ctx,
		datastore.And(
			datastore.Eq("circleId", circleID),
			datastore.In("status", []string{api.CircleStatusPending, api.CircleStatusRejected}),
		),
		datastore.NewMutation().
			Set("status", api.CircleStatusActive).
			Set("rejectReason", "").
			Set("updatedAt", ts),
		false,
	)
	if err != nil {
		return api.Circle{}, err
	}
	if res.Matched == 0 {
		return api.Circle{}, api.ErrAlreadyReviewed
	}
	cur.Status = api.CircleStatusActive
	cur.RejectReason = ""
	cur.UpdatedAt = ts
	return fromCircleDoc(cur), nil
}

// RejectCircle rejects a pending circle with an optional reason.
func (s *CircleStore) RejectCircle(ctx context.Context, circleID, reason string, now int64) (api.Circle, error) {
	ds, err := s.ds()
	if err != nil {
		return api.Circle{}, err
	}
	ts := s.nowMillis(now)
	var cur circleDoc
	err = ds.Collection(circlesCollection).FindOne(ctx, datastore.Eq("circleId", circleID), datastore.FindOneOptions{}, &cur)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Circle{}, api.ErrCircleNotFound
	}
	if err != nil {
		return api.Circle{}, err
	}
	if cur.Status != api.CircleStatusPending {
		return api.Circle{}, api.ErrAlreadyReviewed
	}
	res, err := ds.Collection(circlesCollection).UpdateOne(ctx,
		datastore.And(
			datastore.Eq("circleId", circleID),
			datastore.Eq("status", api.CircleStatusPending),
		),
		datastore.NewMutation().
			Set("status", api.CircleStatusRejected).
			Set("rejectReason", reason).
			Set("updatedAt", ts),
		false,
	)
	if err != nil {
		return api.Circle{}, err
	}
	if res.Matched == 0 {
		return api.Circle{}, api.ErrAlreadyReviewed
	}
	cur.Status = api.CircleStatusRejected
	cur.RejectReason = reason
	cur.UpdatedAt = ts
	return fromCircleDoc(cur), nil
}

// GetMember returns one account's membership in circleID.
func (s *CircleStore) GetMember(ctx context.Context, circleID, accountID string) (api.Member, bool, error) {
	ds, err := s.ds()
	if err != nil {
		return api.Member{}, false, err
	}
	var doc memberDoc
	err = ds.Collection(circleMembersCollection).FindOne(ctx, datastore.And(
		datastore.Eq("circleId", circleID),
		datastore.Eq("accountId", accountID),
	), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Member{}, false, nil
	}
	if err != nil {
		return api.Member{}, false, err
	}
	return fromMemberDoc(doc), true, nil
}

// GetMemberByUID returns one UID's membership in circleID.
func (s *CircleStore) GetMemberByUID(ctx context.Context, circleID string, uid int64) (api.Member, bool, error) {
	ds, err := s.ds()
	if err != nil {
		return api.Member{}, false, err
	}
	var doc memberDoc
	err = ds.Collection(circleMembersCollection).FindOne(ctx, datastore.And(
		datastore.Eq("circleId", circleID),
		datastore.Eq("uid", uid),
	), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Member{}, false, nil
	}
	if err != nil {
		return api.Member{}, false, err
	}
	return fromMemberDoc(doc), true, nil
}

// ListMyCircles returns paginated circles joined by accountID.
func (s *CircleStore) ListMyCircles(ctx context.Context, accountID string, page, pageSize int) ([]api.MyCircleItem, int64, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePage(page, pageSize)
	col := ds.Collection(circleMembersCollection)
	filter := datastore.Eq("accountId", accountID)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	var docs []memberDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("joinedAt")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}

	members := make([]api.Member, 0, len(docs))
	circleIDs := make([]string, 0, len(docs))
	for _, doc := range docs {
		m := fromMemberDoc(doc)
		members = append(members, m)
		circleIDs = append(circleIDs, m.CircleID)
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
	ds, err := s.ds()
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
		if err := ds.Collection(circleMembersCollection).InsertOne(txCtx, toMemberDoc(member)); err != nil {
			if errors.Is(err, datastore.ErrDuplicateKey) {
				return api.ErrAlreadyMember
			}
			return err
		}
		_, err := ds.Collection(circlesCollection).UpdateOne(txCtx,
			datastore.Eq("circleId", circleID),
			datastore.NewMutation().Inc("memberCount", int64(1)).Set("updatedAt", ts),
			false,
		)
		return err
	})
	return member, err
}

// RedeemInviteAndJoin atomically consumes an invite use and inserts membership.
func (s *CircleStore) RedeemInviteAndJoin(ctx context.Context, circleID, code, accountID string, uid int64, ladder []api.RankTier, now int64) (api.Member, error) {
	ds, err := s.ds()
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
		filter := datastore.And(
			datastore.Eq("circleId", circleID),
			datastore.Eq("code", code),
			datastore.Eq("revoked", false),
			datastore.Or(
				datastore.Exists("expiresAt", false),
				datastore.Eq("expiresAt", int64(0)),
				datastore.Gt("expiresAt", ts),
			),
			datastore.Or(
				datastore.Eq("maxUses", int64(0)),
				datastore.FieldCmp("usedCount", datastore.OpLt, "maxUses"),
			),
		)
		res, updErr := ds.Collection(circleInvitesCollection).UpdateOne(txCtx, filter, datastore.NewMutation().Inc("usedCount", int64(1)), false)
		if updErr != nil {
			return updErr
		}
		if res.Matched == 0 {
			return api.ErrInvalidInvite
		}
		if insErr := ds.Collection(circleMembersCollection).InsertOne(txCtx, toMemberDoc(member)); insErr != nil {
			if errors.Is(insErr, datastore.ErrDuplicateKey) {
				return api.ErrAlreadyMember
			}
			return insErr
		}
		_, updCircleErr := ds.Collection(circlesCollection).UpdateOne(txCtx,
			datastore.Eq("circleId", circleID),
			datastore.NewMutation().Inc("memberCount", int64(1)).Set("updatedAt", ts),
			false,
		)
		return updCircleErr
	})
	return member, err
}

// LeaveCircle removes a non-owner member and decrements memberCount.
func (s *CircleStore) LeaveCircle(ctx context.Context, circleID, accountID string, now int64) error {
	ds, err := s.ds()
	if err != nil {
		return err
	}
	ts := s.nowMillis(now)
	return s.withTx(ctx, func(txCtx context.Context) error {
		memberFilter := datastore.And(
			datastore.Eq("circleId", circleID),
			datastore.Eq("accountId", accountID),
		)
		var mem memberDoc
		err := ds.Collection(circleMembersCollection).FindOne(txCtx, memberFilter, datastore.FindOneOptions{}, &mem)
		if errors.Is(err, datastore.ErrNotFound) {
			return api.ErrNotMember
		}
		if err != nil {
			return err
		}
		if mem.Role == api.RoleOwner {
			return api.ErrOwnerCannotLeave
		}
		deleted, err := ds.Collection(circleMembersCollection).DeleteOne(txCtx, memberFilter)
		if err != nil {
			return err
		}
		if deleted == 0 {
			return api.ErrNotMember
		}
		_, err = ds.Collection(circlesCollection).UpdateOne(txCtx,
			datastore.And(
				datastore.Eq("circleId", circleID),
				datastore.Gt("memberCount", int64(0)),
			),
			datastore.NewMutation().Inc("memberCount", int64(-1)).Set("updatedAt", ts),
			false,
		)
		return err
	})
}

// CreateJoinRequest records a pending application for an application-mode circle.
func (s *CircleStore) CreateJoinRequest(ctx context.Context, in api.CreateJoinRequestInput) (api.JoinRequest, error) {
	ds, err := s.ds()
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
		existing, countErr := ds.Collection(circleJoinRequestCollection).Count(txCtx, datastore.And(
			datastore.Eq("circleId", in.CircleID),
			datastore.Eq("accountId", in.AccountID),
			datastore.Eq("status", api.JoinRequestPending),
		))
		if countErr != nil {
			return countErr
		}
		if existing > 0 {
			return api.ErrJoinRequestPending
		}
		return ds.Collection(circleJoinRequestCollection).InsertOne(txCtx, doc)
	})
	return fromJoinRequestDoc(doc), err
}

// ListJoinRequests returns paginated join requests for circleID, optionally filtered by status.
func (s *CircleStore) ListJoinRequests(ctx context.Context, circleID, status string, page, pageSize int) ([]api.JoinRequest, int64, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePage(page, pageSize)
	clauses := []datastore.Filter{datastore.Eq("circleId", circleID)}
	if status != "" && status != "all" {
		clauses = append(clauses, datastore.Eq("status", status))
	}
	filter := datastore.And(clauses...)
	col := ds.Collection(circleJoinRequestCollection)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	var docs []joinRequestDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("requestId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	rows := make([]api.JoinRequest, 0, len(docs))
	for _, doc := range docs {
		rows = append(rows, fromJoinRequestDoc(doc))
	}
	return rows, total, nil
}

// ApproveJoinRequest marks a pending request approved, adds the applicant as a member, and logs the action.
func (s *CircleStore) ApproveJoinRequest(ctx context.Context, circleID, requestID, reviewerAccountID string, reviewerUID int64, note string, ladder []api.RankTier, now int64) (api.JoinRequest, api.Member, error) {
	ds, err := s.ds()
	if err != nil {
		return api.JoinRequest{}, api.Member{}, err
	}
	ts := s.nowMillis(now)
	var outReq api.JoinRequest
	var outMem api.Member
	err = s.withTx(ctx, func(txCtx context.Context) error {
		var req joinRequestDoc
		if err := ds.Collection(circleJoinRequestCollection).FindOne(txCtx, datastore.And(
			datastore.Eq("circleId", circleID),
			datastore.Eq("requestId", requestID),
		), datastore.FindOneOptions{}, &req); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrJoinRequestNotFound
			}
			return err
		}
		if req.Status != api.JoinRequestPending {
			return api.ErrJoinRequestReviewed
		}
		res, err := ds.Collection(circleJoinRequestCollection).UpdateOne(txCtx,
			datastore.And(
				datastore.Eq("circleId", circleID),
				datastore.Eq("requestId", requestID),
				datastore.Eq("status", api.JoinRequestPending),
			),
			datastore.NewMutation().
				Set("status", api.JoinRequestApproved).
				Set("reviewNote", note).
				Set("reviewerAccountId", reviewerAccountID).
				Set("reviewedAt", ts),
			false,
		)
		if err != nil {
			return err
		}
		if res.Matched == 0 {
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
		insErr := ds.Collection(circleMembersCollection).InsertOne(txCtx, toMemberDoc(mem))
		if insErr != nil {
			if !errors.Is(insErr, datastore.ErrDuplicateKey) {
				return insErr
			}
			var existing memberDoc
			if err := ds.Collection(circleMembersCollection).FindOne(txCtx, datastore.And(
				datastore.Eq("circleId", circleID),
				datastore.Eq("accountId", req.AccountID),
			), datastore.FindOneOptions{}, &existing); err != nil {
				return err
			}
			outMem = fromMemberDoc(existing)
		} else {
			outMem = mem
			if _, err := ds.Collection(circlesCollection).UpdateOne(txCtx,
				datastore.Eq("circleId", circleID),
				datastore.NewMutation().Inc("memberCount", int64(1)).Set("updatedAt", ts),
				false,
			); err != nil {
				return err
			}
		}
		return s.appendModLog(txCtx, ds, api.ModLogInput{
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
	ds, err := s.ds()
	if err != nil {
		return api.JoinRequest{}, err
	}
	ts := s.nowMillis(now)
	var outReq api.JoinRequest
	err = s.withTx(ctx, func(txCtx context.Context) error {
		var req joinRequestDoc
		if err := ds.Collection(circleJoinRequestCollection).FindOne(txCtx, datastore.And(
			datastore.Eq("circleId", circleID),
			datastore.Eq("requestId", requestID),
		), datastore.FindOneOptions{}, &req); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrJoinRequestNotFound
			}
			return err
		}
		if req.Status != api.JoinRequestPending {
			return api.ErrJoinRequestReviewed
		}
		res, err := ds.Collection(circleJoinRequestCollection).UpdateOne(txCtx,
			datastore.And(
				datastore.Eq("circleId", circleID),
				datastore.Eq("requestId", requestID),
				datastore.Eq("status", api.JoinRequestPending),
			),
			datastore.NewMutation().
				Set("status", api.JoinRequestRejected).
				Set("reviewNote", note).
				Set("reviewerAccountId", reviewerAccountID).
				Set("reviewedAt", ts),
			false,
		)
		if err != nil {
			return err
		}
		if res.Matched == 0 {
			return api.ErrJoinRequestReviewed
		}
		req.Status = api.JoinRequestRejected
		req.ReviewNote = note
		req.ReviewerAccountID = reviewerAccountID
		req.ReviewedAt = ts
		outReq = fromJoinRequestDoc(req)
		return s.appendModLog(txCtx, ds, api.ModLogInput{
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
	ds, err := s.ds()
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
	if err := ds.Collection(circleInvitesCollection).InsertOne(ctx, doc); err != nil {
		return api.Invite{}, err
	}
	return fromInviteDoc(doc), nil
}

// UpdateMemberRole updates a member's autonomous governance role and writes an immutable mod log.
// When newRole == "owner", ownership transfers atomically and the prior owner becomes "admin".
func (s *CircleStore) UpdateMemberRole(ctx context.Context, circleID string, targetUID int64, newRole, actorAccountID string, actorUID int64, reason string, now int64) (api.Member, error) {
	ds, err := s.ds()
	if err != nil {
		return api.Member{}, err
	}
	ts := s.nowMillis(now)
	var updated api.Member
	err = s.withTx(ctx, func(txCtx context.Context) error {
		var target memberDoc
		if err := ds.Collection(circleMembersCollection).FindOne(txCtx, datastore.And(
			datastore.Eq("circleId", circleID),
			datastore.Eq("uid", targetUID),
		), datastore.FindOneOptions{}, &target); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotMember
			}
			return err
		}
		oldRole := target.Role
		if newRole == api.RoleOwner {
			if _, err := ds.Collection(circleMembersCollection).UpdateOne(txCtx,
				datastore.And(
					datastore.Eq("circleId", circleID),
					datastore.Eq("accountId", actorAccountID),
				),
				datastore.NewMutation().Set("role", api.RoleAdmin).Set("updatedAt", ts),
				false,
			); err != nil {
				return err
			}
			if _, err := ds.Collection(circlesCollection).UpdateOne(txCtx,
				datastore.Eq("circleId", circleID),
				datastore.NewMutation().
					Set("ownerAccountId", target.AccountID).
					Set("ownerUid", target.UID).
					Set("updatedAt", ts),
				false,
			); err != nil {
				return err
			}
		}
		if _, err := ds.Collection(circleMembersCollection).UpdateOne(txCtx,
			datastore.And(
				datastore.Eq("circleId", circleID),
				datastore.Eq("uid", targetUID),
			),
			datastore.NewMutation().Set("role", newRole).Set("updatedAt", ts),
			false,
		); err != nil {
			return err
		}
		target.Role = newRole
		target.UpdatedAt = ts
		updated = fromMemberDoc(target)
		return s.appendModLog(txCtx, ds, api.ModLogInput{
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

// CheckCircleAdmin accepts canonical IDs only, so a mutable slug cannot alias a stored owner.
func (s *CircleStore) CheckCircleAdmin(ctx context.Context, circleID, accountID string) (active, admin bool, err error) {
	ds, err := s.ds()
	if err != nil {
		return false, false, err
	}
	var doc circleDoc
	err = ds.Collection(circlesCollection).FindOne(ctx, datastore.And(datastore.Eq("circleId", circleID), datastore.Eq("status", api.CircleStatusActive)), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	member, found, err := s.GetMember(ctx, circleID, accountID)
	if err != nil || !found || api.RoleRank(member.Role) < api.RoleRank(api.RoleAdmin) {
		return true, false, err
	}
	_, restricted, err := s.ActiveBan(ctx, circleID, accountID, 0)
	return true, err == nil && !restricted, err
}
