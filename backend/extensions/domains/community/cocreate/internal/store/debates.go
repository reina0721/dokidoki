package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/api"
)

func (s *CocreateStore) CreateDebate(ctx context.Context, in api.CreateDebateInput) (api.Debate, error) {
	ds, err := s.store()
	if err != nil {
		return api.Debate{}, err
	}
	now := s.nowMillis(in.Now)
	debateID, err := s.newUUID(now)
	if err != nil {
		return api.Debate{}, err
	}
	debate := api.Debate{
		DebateID:         debateID,
		CreatorAccountID: in.CreatorAccountID,
		CreatorUID:       in.CreatorUID,
		Title:            in.Title,
		Description:      in.Description,
		RedLabel:         in.RedLabel,
		BlueLabel:        in.BlueLabel,
		RedCount:         0,
		BlueCount:        0,
		Status:           api.DebateStatusOpen,
		ClosesAt:         in.ClosesAt,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	if err := ds.Collection(colDebates).InsertOne(ctx, toDebateDoc(debate)); err != nil {
		return api.Debate{}, err
	}
	return debate, nil
}

func (s *CocreateStore) ListDebates(ctx context.Context, q api.ListDebatesQuery) ([]api.Debate, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	filter := datastore.All()
	if q.Status != "" {
		filter = datastore.Eq("status", q.Status)
	}
	total, err := ds.Collection(colDebates).Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizePage(q.Page, q.PageSize, 20, 100)
	var docs []debateDoc
	if err := ds.Collection(colDebates).Find(
		ctx,
		filter,
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("debateId")},
			Skip:  int64((page - 1) * pageSize),
			Limit: int64(pageSize),
		},
		&docs,
	); err != nil {
		return nil, 0, err
	}
	out := make([]api.Debate, len(docs))
	for i, d := range docs {
		out[i] = fromDebateDoc(d)
	}
	return out, total, nil
}

func (s *CocreateStore) GetDebate(ctx context.Context, debateID string) (api.Debate, error) {
	ds, err := s.store()
	if err != nil {
		return api.Debate{}, err
	}
	var doc debateDoc
	err = ds.Collection(colDebates).FindOne(ctx, datastore.Eq("debateId", debateID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Debate{}, api.ErrNotFound
	}
	if err != nil {
		return api.Debate{}, err
	}
	return fromDebateDoc(doc), nil
}

func (s *CocreateStore) BatchGetDebates(ctx context.Context, debateIDs []string) (map[string]api.Debate, error) {
	out := make(map[string]api.Debate, len(debateIDs))
	if len(debateIDs) == 0 {
		return out, nil
	}
	ds, err := s.store()
	if err != nil {
		return nil, err
	}
	var docs []debateDoc
	if err := ds.Collection(colDebates).Find(ctx, datastore.In("debateId", debateIDs), datastore.FindOptions{}, &docs); err != nil {
		return nil, err
	}
	for _, d := range docs {
		out[d.DebateID] = fromDebateDoc(d)
	}
	return out, nil
}

func (s *CocreateStore) SettleDebate(ctx context.Context, debateID, actorAccountID string, isAdmin bool, winnerStance string, now int64) (api.Debate, error) {
	ds, err := s.store()
	if err != nil {
		return api.Debate{}, err
	}
	ts := s.nowMillis(now)
	var updated api.Debate
	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		var dDoc debateDoc
		if fErr := ds.Collection(colDebates).FindOne(txCtx, datastore.Eq("debateId", debateID), datastore.FindOneOptions{}, &dDoc); fErr != nil {
			if errors.Is(fErr, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return fErr
		}
		if !isAdmin && dDoc.CreatorAccountID != actorAccountID {
			return api.ErrForbidden
		}
		if dDoc.Status == api.DebateStatusSettled {
			return api.ErrDebateAlreadySettled
		}
		winner := winnerStance
		if winner == "" {
			switch {
			case dDoc.RedCount > dDoc.BlueCount:
				winner = api.StanceRed
			case dDoc.BlueCount > dDoc.RedCount:
				winner = api.StanceBlue
			default:
				winner = api.WinnerDraw
			}
		}
		var after debateDoc
		updErr := ds.Collection(colDebates).FindOneAndUpdate(
			txCtx,
			datastore.And(datastore.Eq("debateId", debateID), datastore.Ne("status", api.DebateStatusSettled)),
			datastore.NewMutation().
				Set("status", api.DebateStatusSettled).
				Set("winnerStance", winner).
				Set("settledAt", ts).
				Set("updatedAt", ts),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&after,
		)
		if updErr != nil {
			if errors.Is(updErr, datastore.ErrNotFound) {
				return api.ErrDebateAlreadySettled
			}
			return updErr
		}
		updated = fromDebateDoc(after)
		return nil
	})
	if err != nil {
		return api.Debate{}, err
	}
	return updated, nil
}

func (s *CocreateStore) GetDebateStance(ctx context.Context, debateID, accountID string) (api.DebateStance, bool, error) {
	if accountID == "" {
		return api.DebateStance{}, false, nil
	}
	ds, err := s.store()
	if err != nil {
		return api.DebateStance{}, false, err
	}
	var doc debateStanceDoc
	err = ds.Collection(colDebateStances).FindOne(
		ctx,
		datastore.And(datastore.Eq("debateId", debateID), datastore.Eq("accountId", accountID)),
		datastore.FindOneOptions{},
		&doc,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.DebateStance{}, false, nil
	}
	if err != nil {
		return api.DebateStance{}, false, err
	}
	return fromDebateStanceDoc(doc), true, nil
}

func (s *CocreateStore) PickDebateStance(ctx context.Context, in api.PickStanceInput) (api.PickStanceResult, error) {
	ds, err := s.store()
	if err != nil {
		return api.PickStanceResult{}, err
	}
	now := s.nowMillis(in.Now)
	var res api.PickStanceResult

	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		var dDoc debateDoc
		if fErr := ds.Collection(colDebates).FindOne(txCtx, datastore.Eq("debateId", in.DebateID), datastore.FindOneOptions{}, &dDoc); fErr != nil {
			if errors.Is(fErr, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return fErr
		}
		if dDoc.Status != api.DebateStatusOpen || (dDoc.ClosesAt > 0 && now >= dDoc.ClosesAt) {
			return api.ErrDebateClosed
		}

		var existing debateStanceDoc
		sErr := ds.Collection(colDebateStances).FindOne(
			txCtx,
			datastore.And(datastore.Eq("debateId", in.DebateID), datastore.Eq("accountId", in.AccountID)),
			datastore.FindOneOptions{},
			&existing,
		)
		if sErr != nil && !errors.Is(sErr, datastore.ErrNotFound) {
			return sErr
		}

		if errors.Is(sErr, datastore.ErrNotFound) {
			newDoc := debateStanceDoc{
				DebateID:   in.DebateID,
				AccountID:  in.AccountID,
				UID:        in.UID,
				Stance:     in.Stance,
				SwitchedAt: now,
				CreatedAt:  now,
				UpdatedAt:  now,
			}
			if insErr := ds.Collection(colDebateStances).InsertOne(txCtx, newDoc); insErr != nil {
				if errors.Is(insErr, datastore.ErrDuplicateKey) {
					return api.ErrConflict
				}
				return insErr
			}
			incField := "redCount"
			if in.Stance == api.StanceBlue {
				incField = "blueCount"
			}
			var after debateDoc
			updErr := ds.Collection(colDebates).FindOneAndUpdate(
				txCtx,
				datastore.And(datastore.Eq("debateId", in.DebateID), datastore.Eq("status", api.DebateStatusOpen)),
				datastore.NewMutation().Inc(incField, int64(1)).Set("updatedAt", now),
				datastore.FindOneAndUpdateOptions{ReturnAfter: true},
				&after,
			)
			if updErr != nil {
				if errors.Is(updErr, datastore.ErrNotFound) {
					return api.ErrDebateClosed
				}
				return updErr
			}
			res = api.PickStanceResult{
				Debate:   fromDebateDoc(after),
				Stance:   fromDebateStanceDoc(newDoc),
				Switched: false,
			}
			return nil
		}

		// Idempotent re-pick of the exact same stance.
		if existing.Stance == in.Stance {
			res = api.PickStanceResult{
				Debate:         fromDebateDoc(dDoc),
				Stance:         fromDebateStanceDoc(existing),
				Switched:       false,
				PreviousStance: existing.Stance,
			}
			return nil
		}

		// Switching stance: enforce configured cooldown window.
		cooldownMs := int64(in.CooldownMinutes) * 60 * 1000
		if cooldownMs > 0 {
			elapsed := now - existing.SwitchedAt
			if elapsed < cooldownMs {
				remSec := int((cooldownMs - elapsed + 999) / 1000)
				if remSec < 1 {
					remSec = 1
				}
				return &api.CooldownError{RetryAfterSeconds: remSec}
			}
		}

		var updatedStance debateStanceDoc
		stErr := ds.Collection(colDebateStances).FindOneAndUpdate(
			txCtx,
			datastore.And(
				datastore.Eq("debateId", in.DebateID),
				datastore.Eq("accountId", in.AccountID),
				datastore.Eq("stance", existing.Stance),
			),
			datastore.NewMutation().
				Set("stance", in.Stance).
				Set("switchedAt", now).
				Set("updatedAt", now),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updatedStance,
		)
		if stErr != nil {
			if errors.Is(stErr, datastore.ErrNotFound) {
				return api.ErrConflict
			}
			return stErr
		}

		mut := datastore.NewMutation().Inc("redCount", int64(-1)).Inc("blueCount", int64(1)).Set("updatedAt", now)
		if in.Stance == api.StanceRed {
			mut = datastore.NewMutation().Inc("redCount", int64(1)).Inc("blueCount", int64(-1)).Set("updatedAt", now)
		}
		var after debateDoc
		updErr := ds.Collection(colDebates).FindOneAndUpdate(
			txCtx,
			datastore.And(datastore.Eq("debateId", in.DebateID), datastore.Eq("status", api.DebateStatusOpen)),
			mut,
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&after,
		)
		if updErr != nil {
			if errors.Is(updErr, datastore.ErrNotFound) {
				return api.ErrDebateClosed
			}
			return updErr
		}
		res = api.PickStanceResult{
			Debate:         fromDebateDoc(after),
			Stance:         fromDebateStanceDoc(updatedStance),
			Switched:       true,
			PreviousStance: existing.Stance,
		}
		return nil
	})
	if err != nil {
		return api.PickStanceResult{}, err
	}
	return res, nil
}

func (s *CocreateStore) CreateDebateComment(ctx context.Context, in api.CreateDebateCommentInput) (api.DebateComment, error) {
	ds, err := s.store()
	if err != nil {
		return api.DebateComment{}, err
	}
	now := s.nowMillis(in.Now)
	var dDoc debateDoc
	err = ds.Collection(colDebates).FindOne(ctx, datastore.Eq("debateId", in.DebateID), datastore.FindOneOptions{}, &dDoc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.DebateComment{}, api.ErrNotFound
	}
	if err != nil {
		return api.DebateComment{}, err
	}
	if dDoc.Status != api.DebateStatusOpen || (dDoc.ClosesAt > 0 && now >= dDoc.ClosesAt) {
		return api.DebateComment{}, api.ErrDebateClosed
	}

	picked, hasStance, err := s.GetDebateStance(ctx, in.DebateID, in.AccountID)
	if err != nil {
		return api.DebateComment{}, err
	}
	if !hasStance {
		return api.DebateComment{}, api.ErrDebateStanceRequired
	}
	stance := in.Stance
	if stance == "" {
		stance = picked.Stance
	} else if stance != picked.Stance {
		return api.DebateComment{}, api.ErrDebateStanceMismatch
	}

	commentID, err := s.newUUID(now)
	if err != nil {
		return api.DebateComment{}, err
	}
	comment := api.DebateComment{
		CommentID: commentID,
		DebateID:  in.DebateID,
		AccountID: in.AccountID,
		UID:       in.UID,
		Stance:    stance,
		Body:      in.Body,
		CreatedAt: now,
	}
	if err := ds.Collection(colDebateComments).InsertOne(ctx, toDebateCommentDoc(comment)); err != nil {
		return api.DebateComment{}, err
	}
	return comment, nil
}

func (s *CocreateStore) ListDebateComments(ctx context.Context, debateID, stance string, page, pageSize int) ([]api.DebateComment, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	if _, err := s.GetDebate(ctx, debateID); err != nil {
		return nil, 0, err
	}
	clauses := []datastore.Filter{datastore.Eq("debateId", debateID)}
	if stance != "" {
		clauses = append(clauses, datastore.Eq("stance", stance))
	}
	filter := datastore.And(clauses...)
	total, err := ds.Collection(colDebateComments).Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	p, ps := normalizePage(page, pageSize, 20, 100)
	var docs []debateCommentDoc
	if err := ds.Collection(colDebateComments).Find(
		ctx,
		filter,
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("commentId")},
			Skip:  int64((p - 1) * ps),
			Limit: int64(ps),
		},
		&docs,
	); err != nil {
		return nil, 0, err
	}
	out := make([]api.DebateComment, len(docs))
	for i, d := range docs {
		out[i] = fromDebateCommentDoc(d)
	}
	return out, total, nil
}

func (s *CocreateStore) CreateDebateDanmaku(ctx context.Context, in api.CreateDebateDanmakuInput) (api.DebateDanmaku, error) {
	ds, err := s.store()
	if err != nil {
		return api.DebateDanmaku{}, err
	}
	now := s.nowMillis(in.Now)
	var dDoc debateDoc
	err = ds.Collection(colDebates).FindOne(ctx, datastore.Eq("debateId", in.DebateID), datastore.FindOneOptions{}, &dDoc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.DebateDanmaku{}, api.ErrNotFound
	}
	if err != nil {
		return api.DebateDanmaku{}, err
	}
	if dDoc.Status != api.DebateStatusOpen || (dDoc.ClosesAt > 0 && now >= dDoc.ClosesAt) {
		return api.DebateDanmaku{}, api.ErrDebateClosed
	}

	picked, hasStance, err := s.GetDebateStance(ctx, in.DebateID, in.AccountID)
	if err != nil {
		return api.DebateDanmaku{}, err
	}
	if !hasStance {
		return api.DebateDanmaku{}, api.ErrDebateStanceRequired
	}
	stance := in.Stance
	if stance == "" {
		stance = picked.Stance
	} else if stance != picked.Stance {
		return api.DebateDanmaku{}, api.ErrDebateStanceMismatch
	}

	danmakuID, err := s.newUUID(now)
	if err != nil {
		return api.DebateDanmaku{}, err
	}
	dm := api.DebateDanmaku{
		DanmakuID: danmakuID,
		DebateID:  in.DebateID,
		AccountID: in.AccountID,
		UID:       in.UID,
		Stance:    stance,
		Text:      in.Text,
		Color:     in.Color,
		CreatedAt: now,
	}
	if err := ds.Collection(colDebateDanmaku).InsertOne(ctx, toDebateDanmakuDoc(dm)); err != nil {
		return api.DebateDanmaku{}, err
	}
	return dm, nil
}

func (s *CocreateStore) ListDebateDanmaku(ctx context.Context, debateID, stance string, limit int) ([]api.DebateDanmaku, error) {
	ds, err := s.store()
	if err != nil {
		return nil, err
	}
	if _, err := s.GetDebate(ctx, debateID); err != nil {
		return nil, err
	}
	if limit < 1 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	clauses := []datastore.Filter{datastore.Eq("debateId", debateID)}
	if stance != "" {
		clauses = append(clauses, datastore.Eq("stance", stance))
	}
	var docs []debateDanmakuDoc
	if err := ds.Collection(colDebateDanmaku).Find(
		ctx,
		datastore.And(clauses...),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("danmakuId")},
			Limit: int64(limit),
		},
		&docs,
	); err != nil {
		return nil, err
	}
	out := make([]api.DebateDanmaku, len(docs))
	for i, d := range docs {
		out[i] = fromDebateDanmakuDoc(d)
	}
	return out, nil
}
