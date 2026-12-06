package store

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/internal/ledger"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func toFanclubMemberWithDecay(m fanclubMemberDoc, medalName, today string, cfg config.Settings) api.FanclubMember {
	effInt, effLvl, _, active := ledger.ApplyIntimacyDecay(
		m.Intimacy, m.LastIntimacyDay, m.JoinedAt, today,
		cfg.FanclubInactivityDecayDays, cfg.FanclubDailyDecayAmount, cfg.FanclubMaxLevel,
	)
	daily := m.DailyIntimacy
	if m.LastIntimacyDay != today {
		daily = 0
	}
	return api.FanclubMember{
		CreatorAccountID: m.CreatorAccountID,
		CreatorUID:       m.CreatorUID,
		MemberAccountID:  m.MemberAccountID,
		MemberUID:        m.MemberUID,
		MedalName:        medalName,
		Intimacy:         effInt,
		DailyIntimacy:    daily,
		LastIntimacyDay:  m.LastIntimacyDay,
		Level:            effLvl,
		Equipped:         m.Equipped,
		Active:           active,
		JoinedAt:         m.JoinedAt,
		UpdatedAt:        m.UpdatedAt,
	}
}

// CreateFanclub activates a creator's exclusive fanclub with a 2..6-rune medal name.
func (s *GrowthStore) CreateFanclub(ctx context.Context, in api.CreateFanclubInput) (api.Fanclub, error) {
	medalName, ok := ledger.ValidateMedalName(in.MedalName)
	if !ok {
		return api.Fanclub{}, api.ErrInvalidMedalName
	}
	desc := strings.TrimSpace(in.Description)
	if utf8.RuneCountInString(desc) > api.MaxFanclubDescRunes {
		return api.Fanclub{}, api.ErrInvalidInput
	}
	col, err := s.colPrimary(colFanclubs)
	if err != nil {
		return api.Fanclub{}, err
	}
	now := s.nowMilli(in.Now)
	doc := fanclubDoc{
		ID:               in.CreatorAccountID,
		CreatorAccountID: in.CreatorAccountID,
		CreatorUID:       in.CreatorUID,
		MedalName:        medalName,
		Description:      desc,
		MemberCount:      0,
		Active:           true,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	if _, err := col.InsertOne(ctx, doc); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return api.Fanclub{}, api.ErrFanclubAlreadyExists
		}
		return api.Fanclub{}, err
	}
	return toFanclub(doc), nil
}

// UpdateFanclub updates a creator's fanclub medal name, description, or active state.
func (s *GrowthStore) UpdateFanclub(ctx context.Context, in api.UpdateFanclubInput) (api.Fanclub, error) {
	col, err := s.colPrimary(colFanclubs)
	if err != nil {
		return api.Fanclub{}, err
	}
	now := s.nowMilli(in.Now)
	setFields := bson.M{"updatedAt": now}
	if in.MedalName != nil {
		name, ok := ledger.ValidateMedalName(*in.MedalName)
		if !ok {
			return api.Fanclub{}, api.ErrInvalidMedalName
		}
		setFields["medalName"] = name
	}
	if in.Description != nil {
		desc := strings.TrimSpace(*in.Description)
		if utf8.RuneCountInString(desc) > api.MaxFanclubDescRunes {
			return api.Fanclub{}, api.ErrInvalidInput
		}
		setFields["description"] = desc
	}
	if in.Active != nil {
		setFields["active"] = *in.Active
	}
	var updated fanclubDoc
	err = col.FindOneAndUpdate(
		ctx,
		bson.M{"_id": in.CreatorAccountID},
		bson.M{"$set": setFields},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.Fanclub{}, api.ErrFanclubNotFound
	}
	if err != nil {
		return api.Fanclub{}, err
	}
	if s.medalCache != nil {
		s.medalCache.Purge()
	}
	return toFanclub(updated), nil
}

// GetFanclubByCreator returns a creator's fanclub and the optional viewer's membership record.
func (s *GrowthStore) GetFanclubByCreator(ctx context.Context, creatorAccountID string, viewerAccountID string, now int64) (api.Fanclub, *api.FanclubMember, error) {
	clubCol, err := s.colRead(colFanclubs)
	if err != nil {
		return api.Fanclub{}, nil, err
	}
	var clubDoc fanclubDoc
	if err := clubCol.FindOne(ctx, bson.M{"_id": creatorAccountID}).Decode(&clubDoc); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.Fanclub{}, nil, api.ErrFanclubNotFound
		}
		return api.Fanclub{}, nil, err
	}
	club := toFanclub(clubDoc)
	if viewerAccountID == "" {
		return club, nil, nil
	}
	memCol, err := s.colRead(colFanclubMembers)
	if err != nil {
		return api.Fanclub{}, nil, err
	}
	var memDoc fanclubMemberDoc
	mErr := memCol.FindOne(ctx, bson.M{
		"creatorAccountId": creatorAccountID,
		"memberAccountId":  viewerAccountID,
	}).Decode(&memDoc)
	if errors.Is(mErr, mongo.ErrNoDocuments) {
		return club, nil, nil
	}
	if mErr != nil {
		return api.Fanclub{}, nil, mErr
	}
	today := ledger.UTCDateString(s.nowMilli(now))
	cfg := s.settings(ctx)
	member := toFanclubMemberWithDecay(memDoc, club.MedalName, today, cfg)
	return club, &member, nil
}

// JoinFanclub idempotently joins an active creator fanclub and equips the medal if none is equipped.
func (s *GrowthStore) JoinFanclub(ctx context.Context, creatorAccountID string, memberAccountID string, memberUID int64, now int64) (api.FanclubMember, bool, error) {
	if creatorAccountID == "" || memberAccountID == "" {
		return api.FanclubMember{}, false, api.ErrInvalidInput
	}
	if creatorAccountID == memberAccountID {
		return api.FanclubMember{}, false, api.ErrCannotJoinOwnFanclub
	}
	now = s.nowMilli(now)
	today := ledger.UTCDateString(now)
	cfg := s.settings(ctx)

	var (
		member api.FanclubMember
		joined bool
	)
	err := s.withTxRetry(ctx, func(txCtx context.Context) error {
		joined = false
		clubCol, colErr := s.colPrimary(colFanclubs)
		if colErr != nil {
			return colErr
		}
		memCol, colErr := s.colPrimary(colFanclubMembers)
		if colErr != nil {
			return colErr
		}

		var club fanclubDoc
		if err := clubCol.FindOne(txCtx, bson.M{"_id": creatorAccountID}).Decode(&club); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrFanclubNotFound
			}
			return err
		}
		if !club.Active {
			return api.ErrFanclubInactive
		}

		var existing fanclubMemberDoc
		findErr := memCol.FindOne(txCtx, bson.M{
			"creatorAccountId": creatorAccountID,
			"memberAccountId":  memberAccountID,
		}).Decode(&existing)
		if findErr == nil {
			member = toFanclubMemberWithDecay(existing, club.MedalName, today, cfg)
			return nil
		}
		if !errors.Is(findErr, mongo.ErrNoDocuments) {
			return findErr
		}

		// Equip automatically if the user has no equipped medal yet.
		equippedCount, cntErr := memCol.CountDocuments(txCtx, bson.M{"memberAccountId": memberAccountID, "equipped": true})
		if cntErr != nil {
			return cntErr
		}
		doc := fanclubMemberDoc{
			CreatorAccountID: creatorAccountID,
			CreatorUID:       club.CreatorUID,
			MemberAccountID:  memberAccountID,
			MemberUID:        memberUID,
			Intimacy:         0,
			DailyIntimacy:    0,
			LastIntimacyDay:  today,
			Level:            api.MinFanclubLevel,
			Equipped:         equippedCount == 0,
			JoinedAt:         now,
			UpdatedAt:        now,
		}
		if _, insErr := memCol.InsertOne(txCtx, doc); insErr != nil {
			return insErr
		}
		if _, incErr := clubCol.UpdateOne(
			txCtx,
			bson.M{"_id": creatorAccountID},
			bson.M{"$inc": bson.M{"memberCount": int64(1)}, "$set": bson.M{"updatedAt": now}},
		); incErr != nil {
			return incErr
		}
		joined = true
		member = toFanclubMemberWithDecay(doc, club.MedalName, today, cfg)
		return nil
	})
	if err != nil {
		return api.FanclubMember{}, false, err
	}
	if joined && member.Equipped {
		s.invalidateMedal(memberAccountID)
	}
	return member, joined, nil
}

// LeaveFanclub removes a user's fanclub membership and decrements memberCount cleanly.
func (s *GrowthStore) LeaveFanclub(ctx context.Context, creatorAccountID string, memberAccountID string, now int64) error {
	now = s.nowMilli(now)
	var removed bool
	err := s.withTx(ctx, func(txCtx context.Context) error {
		removed = false
		clubCol, colErr := s.colPrimary(colFanclubs)
		if colErr != nil {
			return colErr
		}
		memCol, colErr := s.colPrimary(colFanclubMembers)
		if colErr != nil {
			return colErr
		}
		res, delErr := memCol.DeleteOne(txCtx, bson.M{
			"creatorAccountId": creatorAccountID,
			"memberAccountId":  memberAccountID,
		})
		if delErr != nil {
			return delErr
		}
		if res.DeletedCount == 0 {
			return api.ErrNotFanclubMember
		}
		removed = true
		if _, upErr := clubCol.UpdateOne(
			txCtx,
			bson.M{"_id": creatorAccountID, "memberCount": bson.M{"$gt": int64(0)}},
			bson.M{"$inc": bson.M{"memberCount": int64(-1)}, "$set": bson.M{"updatedAt": now}},
		); upErr != nil {
			return upErr
		}
		return nil
	})
	if err != nil {
		return err
	}
	if removed {
		s.invalidateMedal(memberAccountID)
	}
	return nil
}

// RecordIntimacy applies inactivity decay if overdue, enforces daily intimacy cap from runtimecfg,
// recomputes fanclub level 1..30, and persists atomically.
func (s *GrowthStore) RecordIntimacy(ctx context.Context, in api.RecordIntimacyInput) (api.RecordIntimacyOutcome, error) {
	if in.Amount <= 0 || in.Amount > api.MaxIntimacySingleStep {
		return api.RecordIntimacyOutcome{}, api.ErrInvalidInput
	}
	now := s.nowMilli(in.Now)
	today := ledger.UTCDateString(now)
	cfg := s.settings(ctx)

	var out api.RecordIntimacyOutcome
	err := s.withTxRetry(ctx, func(txCtx context.Context) error {
		out = api.RecordIntimacyOutcome{}
		clubCol, colErr := s.colPrimary(colFanclubs)
		if colErr != nil {
			return colErr
		}
		memCol, colErr := s.colPrimary(colFanclubMembers)
		if colErr != nil {
			return colErr
		}

		var club fanclubDoc
		if err := clubCol.FindOne(txCtx, bson.M{"_id": in.CreatorAccountID}).Decode(&club); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrFanclubNotFound
			}
			return err
		}
		if !club.Active {
			return api.ErrFanclubInactive
		}

		var mem fanclubMemberDoc
		if err := memCol.FindOne(txCtx, bson.M{
			"creatorAccountId": in.CreatorAccountID,
			"memberAccountId":  in.MemberAccountID,
		}).Decode(&mem); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrNotFanclubMember
			}
			return err
		}

		baseIntimacy, prevLevel, decayed, _ := ledger.ApplyIntimacyDecay(
			mem.Intimacy, mem.LastIntimacyDay, mem.JoinedAt, today,
			cfg.FanclubInactivityDecayDays, cfg.FanclubDailyDecayAmount, cfg.FanclubMaxLevel,
		)
		currentDaily := mem.DailyIntimacy
		if mem.LastIntimacyDay != today {
			currentDaily = 0
		}
		added, newDaily, remaining, capped := ledger.ComputeDailyIntimacyGain(currentDaily, in.Amount, cfg.FanclubDailyIntimacyCap)
		newIntimacy := baseIntimacy + added
		newLevel := ledger.ComputeFanclubLevel(newIntimacy, cfg.FanclubMaxLevel)

		if _, upErr := memCol.UpdateOne(
			txCtx,
			bson.M{"creatorAccountId": in.CreatorAccountID, "memberAccountId": in.MemberAccountID},
			bson.M{"$set": bson.M{
				"intimacy":        newIntimacy,
				"dailyIntimacy":   newDaily,
				"lastIntimacyDay": today,
				"level":           newLevel,
				"updatedAt":       now,
			}},
		); upErr != nil {
			return upErr
		}

		out = api.RecordIntimacyOutcome{
			CreatorAccountID: in.CreatorAccountID,
			CreatorUID:       club.CreatorUID,
			MedalName:        club.MedalName,
			Intimacy:         newIntimacy,
			Added:            added,
			Decayed:          decayed,
			DailyIntimacy:    newDaily,
			DailyCap:         cfg.FanclubDailyIntimacyCap,
			DailyRemaining:   remaining,
			Capped:           capped,
			Level:            newLevel,
			PreviousLevel:    prevLevel,
			LeveledUp:        newLevel > prevLevel,
		}
		return nil
	})
	if err != nil {
		return api.RecordIntimacyOutcome{}, err
	}
	s.invalidateMedal(in.MemberAccountID)
	return out, nil
}

// ListMyFanclubs returns all fanclubs the authenticated user has joined with live decay applied.
func (s *GrowthStore) ListMyFanclubs(ctx context.Context, memberAccountID string, now int64) ([]api.FanclubMember, error) {
	memCol, err := s.colRead(colFanclubMembers)
	if err != nil {
		return nil, err
	}
	clubCol, err := s.colRead(colFanclubs)
	if err != nil {
		return nil, err
	}

	cur, err := memCol.Find(
		ctx,
		bson.M{"memberAccountId": memberAccountID},
		options.Find().SetSort(bson.D{{Key: "equipped", Value: -1}, {Key: "intimacy", Value: -1}}),
	)
	if err != nil {
		return nil, err
	}
	var mems []fanclubMemberDoc
	creatorIDs := make([]string, 0)
	for cur.Next(ctx) {
		var m fanclubMemberDoc
		if decErr := cur.Decode(&m); decErr != nil {
			// Close cursor before returning decode failure while listing joined fanclubs.
			_ = cur.Close(ctx)
			return nil, decErr
		}
		mems = append(mems, m)
		creatorIDs = append(creatorIDs, m.CreatorAccountID)
	}
	curErr := cur.Err()
	// Cursor fully drained; close error cannot alter collected fanclub memberships.
	_ = cur.Close(ctx)
	if curErr != nil {
		return nil, curErr
	}
	if len(mems) == 0 {
		return []api.FanclubMember{}, nil
	}

	clubCur, err := clubCol.Find(ctx, bson.M{"_id": bson.M{"$in": creatorIDs}})
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor close errors cannot alter already decoded fanclub metadata.
		_ = clubCur.Close(ctx)
	}()
	medalByCreator := make(map[string]string, len(creatorIDs))
	for clubCur.Next(ctx) {
		var c fanclubDoc
		if decErr := clubCur.Decode(&c); decErr != nil {
			return nil, decErr
		}
		medalByCreator[c.CreatorAccountID] = c.MedalName
	}
	if err := clubCur.Err(); err != nil {
		return nil, err
	}

	today := ledger.UTCDateString(s.nowMilli(now))
	cfg := s.settings(ctx)
	out := make([]api.FanclubMember, 0, len(mems))
	for _, m := range mems {
		out = append(out, toFanclubMemberWithDecay(m, medalByCreator[m.CreatorAccountID], today, cfg))
	}
	return out, nil
}

// EquipFanMedal atomically unequips all other medals for memberAccountID and equips creatorAccountID's medal.
func (s *GrowthStore) EquipFanMedal(ctx context.Context, memberAccountID string, creatorAccountID string, now int64) (api.FanclubMember, error) {
	now = s.nowMilli(now)
	today := ledger.UTCDateString(now)
	cfg := s.settings(ctx)

	var out api.FanclubMember
	err := s.withTx(ctx, func(txCtx context.Context) error {
		clubCol, colErr := s.colPrimary(colFanclubs)
		if colErr != nil {
			return colErr
		}
		memCol, colErr := s.colPrimary(colFanclubMembers)
		if colErr != nil {
			return colErr
		}

		var club fanclubDoc
		if err := clubCol.FindOne(txCtx, bson.M{"_id": creatorAccountID}).Decode(&club); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrFanclubNotFound
			}
			return err
		}
		var target fanclubMemberDoc
		if err := memCol.FindOne(txCtx, bson.M{
			"creatorAccountId": creatorAccountID,
			"memberAccountId":  memberAccountID,
		}).Decode(&target); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrNotFanclubMember
			}
			return err
		}

		if _, unErr := memCol.UpdateMany(
			txCtx,
			bson.M{"memberAccountId": memberAccountID, "equipped": true},
			bson.M{"$set": bson.M{"equipped": false, "updatedAt": now}},
		); unErr != nil {
			return unErr
		}
		if _, eqErr := memCol.UpdateOne(
			txCtx,
			bson.M{"creatorAccountId": creatorAccountID, "memberAccountId": memberAccountID},
			bson.M{"$set": bson.M{"equipped": true, "updatedAt": now}},
		); eqErr != nil {
			return eqErr
		}
		target.Equipped = true
		target.UpdatedAt = now
		out = toFanclubMemberWithDecay(target, club.MedalName, today, cfg)
		return nil
	})
	if err != nil {
		return api.FanclubMember{}, err
	}
	s.invalidateMedal(memberAccountID)
	return out, nil
}

type cachedMedalEntry struct {
	present bool
	medal   api.EquippedFanMedal
}

// BatchEquippedMedals implements growth.fan-medals@1 for site-wide fan medal hydration.
func (s *GrowthStore) BatchEquippedMedals(ctx context.Context, accountIDs []string) (map[string]api.EquippedFanMedal, error) {
	result := make(map[string]api.EquippedFanMedal)
	if len(accountIDs) == 0 {
		return result, nil
	}
	seen := make(map[string]bool, len(accountIDs))
	missing := make([]string, 0, len(accountIDs))
	for _, raw := range accountIDs {
		id := strings.TrimSpace(raw)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		if s.medalCache != nil {
			if val, ok := s.medalCache.Get(ctx, id); ok {
				if entry, okEntry := val.(cachedMedalEntry); okEntry {
					if entry.present {
						result[id] = entry.medal
					}
					continue
				}
			}
		}
		missing = append(missing, id)
	}
	if len(missing) == 0 {
		return result, nil
	}

	memCol, err := s.colRead(colFanclubMembers)
	if err != nil {
		return nil, err
	}
	clubCol, err := s.colRead(colFanclubs)
	if err != nil {
		return nil, err
	}

	cur, err := memCol.Find(ctx, bson.M{
		"memberAccountId": bson.M{"$in": missing},
		"equipped":        true,
	})
	if err != nil {
		return nil, err
	}
	mems := make([]fanclubMemberDoc, 0, len(missing))
	creatorSet := make(map[string]bool)
	for cur.Next(ctx) {
		var m fanclubMemberDoc
		if decErr := cur.Decode(&m); decErr != nil {
			// Close cursor before returning decode failure during medal batch hydration.
			_ = cur.Close(ctx)
			return nil, decErr
		}
		mems = append(mems, m)
		creatorSet[m.CreatorAccountID] = true
	}
	curErr := cur.Err()
	// Cursor fully drained; close error cannot alter hydrated equipped medals.
	_ = cur.Close(ctx)
	if curErr != nil {
		return nil, curErr
	}

	clubsByCreator := make(map[string]fanclubDoc, len(creatorSet))
	if len(creatorSet) > 0 {
		cIDs := make([]string, 0, len(creatorSet))
		for id := range creatorSet {
			cIDs = append(cIDs, id)
		}
		cCur, cErr := clubCol.Find(ctx, bson.M{"_id": bson.M{"$in": cIDs}, "active": true})
		if cErr != nil {
			return nil, cErr
		}
		for cCur.Next(ctx) {
			var c fanclubDoc
			if decErr := cCur.Decode(&c); decErr != nil {
				// Close cursor before returning decode failure when hydrating creator fanclubs.
				_ = cCur.Close(ctx)
				return nil, decErr
			}
			clubsByCreator[c.CreatorAccountID] = c
		}
		cCurErr := cCur.Err()
		// Cursor drained; close error cannot alter loaded active fanclubs.
		_ = cCur.Close(ctx)
		if cCurErr != nil {
			return nil, cCurErr
		}
	}

	today := ledger.UTCDateString(s.nowMilli(0))
	cfg := s.settings(ctx)
	hydrated := make(map[string]api.EquippedFanMedal, len(mems))
	for _, m := range mems {
		club, ok := clubsByCreator[m.CreatorAccountID]
		if !ok {
			continue
		}
		effInt, effLvl, _, active := ledger.ApplyIntimacyDecay(
			m.Intimacy, m.LastIntimacyDay, m.JoinedAt, today,
			cfg.FanclubInactivityDecayDays, cfg.FanclubDailyDecayAmount, cfg.FanclubMaxLevel,
		)
		medal := api.EquippedFanMedal{
			AccountID:        m.MemberAccountID,
			CreatorAccountID: m.CreatorAccountID,
			CreatorUID:       club.CreatorUID,
			MedalName:        club.MedalName,
			Level:            effLvl,
			Intimacy:         effInt,
			Active:           active,
		}
		hydrated[m.MemberAccountID] = medal
		result[m.MemberAccountID] = medal
	}
	if s.medalCache != nil {
		for _, id := range missing {
			if medal, ok := hydrated[id]; ok {
				s.medalCache.Set(ctx, id, hotcache.Entry{Value: cachedMedalEntry{present: true, medal: medal}})
			} else {
				s.medalCache.Set(ctx, id, hotcache.Entry{Value: cachedMedalEntry{present: false}})
			}
		}
	}
	return result, nil
}
