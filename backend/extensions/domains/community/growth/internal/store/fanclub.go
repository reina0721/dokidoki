package store

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/internal/ledger"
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
	if err := col.InsertOne(ctx, doc); err != nil {
		if errors.Is(err, datastore.ErrDuplicateKey) {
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
	mut := datastore.NewMutation().Set("updatedAt", now)
	if in.MedalName != nil {
		name, ok := ledger.ValidateMedalName(*in.MedalName)
		if !ok {
			return api.Fanclub{}, api.ErrInvalidMedalName
		}
		mut = mut.Set("medalName", name)
	}
	if in.Description != nil {
		desc := strings.TrimSpace(*in.Description)
		if utf8.RuneCountInString(desc) > api.MaxFanclubDescRunes {
			return api.Fanclub{}, api.ErrInvalidInput
		}
		mut = mut.Set("description", desc)
	}
	if in.Active != nil {
		mut = mut.Set("active", *in.Active)
	}
	var updated fanclubDoc
	err = col.FindOneAndUpdate(
		ctx,
		datastore.Eq("_id", in.CreatorAccountID),
		mut,
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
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
	if err := clubCol.FindOne(ctx, datastore.Eq("_id", creatorAccountID), datastore.FindOneOptions{}, &clubDoc); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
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
	mErr := memCol.FindOne(ctx, datastore.And(
		datastore.Eq("creatorAccountId", creatorAccountID),
		datastore.Eq("memberAccountId", viewerAccountID),
	), datastore.FindOneOptions{}, &memDoc)
	if errors.Is(mErr, datastore.ErrNotFound) {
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
		if err := clubCol.FindOne(txCtx, datastore.Eq("_id", creatorAccountID), datastore.FindOneOptions{}, &club); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrFanclubNotFound
			}
			return err
		}
		if !club.Active {
			return api.ErrFanclubInactive
		}

		var existing fanclubMemberDoc
		findErr := memCol.FindOne(txCtx, datastore.And(
			datastore.Eq("creatorAccountId", creatorAccountID),
			datastore.Eq("memberAccountId", memberAccountID),
		), datastore.FindOneOptions{}, &existing)
		if findErr == nil {
			member = toFanclubMemberWithDecay(existing, club.MedalName, today, cfg)
			return nil
		}
		if !errors.Is(findErr, datastore.ErrNotFound) {
			return findErr
		}

		// Equip automatically if the user has no equipped medal yet.
		equippedCount, cntErr := memCol.Count(txCtx, datastore.And(
			datastore.Eq("memberAccountId", memberAccountID),
			datastore.Eq("equipped", true),
		))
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
		if insErr := memCol.InsertOne(txCtx, doc); insErr != nil {
			return insErr
		}
		if _, incErr := clubCol.UpdateOne(
			txCtx,
			datastore.Eq("_id", creatorAccountID),
			datastore.NewMutation().
				Inc("memberCount", int64(1)).
				Set("updatedAt", now),
			false,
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
		deleted, delErr := memCol.DeleteOne(txCtx, datastore.And(
			datastore.Eq("creatorAccountId", creatorAccountID),
			datastore.Eq("memberAccountId", memberAccountID),
		))
		if delErr != nil {
			return delErr
		}
		if deleted == 0 {
			return api.ErrNotFanclubMember
		}
		removed = true
		if _, upErr := clubCol.UpdateOne(
			txCtx,
			datastore.And(
				datastore.Eq("_id", creatorAccountID),
				datastore.Gt("memberCount", int64(0)),
			),
			datastore.NewMutation().
				Inc("memberCount", int64(-1)).
				Set("updatedAt", now),
			false,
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
		if err := clubCol.FindOne(txCtx, datastore.Eq("_id", in.CreatorAccountID), datastore.FindOneOptions{}, &club); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrFanclubNotFound
			}
			return err
		}
		if !club.Active {
			return api.ErrFanclubInactive
		}

		var mem fanclubMemberDoc
		if err := memCol.FindOne(txCtx, datastore.And(
			datastore.Eq("creatorAccountId", in.CreatorAccountID),
			datastore.Eq("memberAccountId", in.MemberAccountID),
		), datastore.FindOneOptions{}, &mem); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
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
			datastore.And(
				datastore.Eq("creatorAccountId", in.CreatorAccountID),
				datastore.Eq("memberAccountId", in.MemberAccountID),
			),
			datastore.NewMutation().
				Set("intimacy", newIntimacy).
				Set("dailyIntimacy", newDaily).
				Set("lastIntimacyDay", today).
				Set("level", newLevel).
				Set("updatedAt", now),
			false,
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

	var mems []fanclubMemberDoc
	if err := memCol.Find(
		ctx,
		datastore.Eq("memberAccountId", memberAccountID),
		datastore.FindOptions{Sort: []datastore.SortField{datastore.Desc("equipped"), datastore.Desc("intimacy")}},
		&mems,
	); err != nil {
		return nil, err
	}
	if len(mems) == 0 {
		return []api.FanclubMember{}, nil
	}
	creatorIDs := make([]string, 0, len(mems))
	for _, m := range mems {
		creatorIDs = append(creatorIDs, m.CreatorAccountID)
	}

	var clubs []fanclubDoc
	if err := clubCol.Find(ctx, datastore.In("_id", creatorIDs), datastore.FindOptions{}, &clubs); err != nil {
		return nil, err
	}
	medalByCreator := make(map[string]string, len(clubs))
	for _, c := range clubs {
		medalByCreator[c.CreatorAccountID] = c.MedalName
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
		if err := clubCol.FindOne(txCtx, datastore.Eq("_id", creatorAccountID), datastore.FindOneOptions{}, &club); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrFanclubNotFound
			}
			return err
		}
		var target fanclubMemberDoc
		if err := memCol.FindOne(txCtx, datastore.And(
			datastore.Eq("creatorAccountId", creatorAccountID),
			datastore.Eq("memberAccountId", memberAccountID),
		), datastore.FindOneOptions{}, &target); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFanclubMember
			}
			return err
		}

		if _, unErr := memCol.UpdateMany(
			txCtx,
			datastore.And(
				datastore.Eq("memberAccountId", memberAccountID),
				datastore.Eq("equipped", true),
			),
			datastore.NewMutation().
				Set("equipped", false).
				Set("updatedAt", now),
		); unErr != nil {
			return unErr
		}
		if _, eqErr := memCol.UpdateOne(
			txCtx,
			datastore.And(
				datastore.Eq("creatorAccountId", creatorAccountID),
				datastore.Eq("memberAccountId", memberAccountID),
			),
			datastore.NewMutation().
				Set("equipped", true).
				Set("updatedAt", now),
			false,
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

	var mems []fanclubMemberDoc
	if err := memCol.Find(ctx, datastore.And(
		datastore.In("memberAccountId", missing),
		datastore.Eq("equipped", true),
	), datastore.FindOptions{}, &mems); err != nil {
		return nil, err
	}
	creatorSet := make(map[string]bool, len(mems))
	for _, m := range mems {
		creatorSet[m.CreatorAccountID] = true
	}

	clubsByCreator := make(map[string]fanclubDoc, len(creatorSet))
	if len(creatorSet) > 0 {
		cIDs := make([]string, 0, len(creatorSet))
		for id := range creatorSet {
			cIDs = append(cIDs, id)
		}
		var clubs []fanclubDoc
		if cErr := clubCol.Find(ctx, datastore.And(
			datastore.In("_id", cIDs),
			datastore.Eq("active", true),
		), datastore.FindOptions{}, &clubs); cErr != nil {
			return nil, cErr
		}
		for _, c := range clubs {
			clubsByCreator[c.CreatorAccountID] = c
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
