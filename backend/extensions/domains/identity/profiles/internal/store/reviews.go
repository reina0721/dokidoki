package store

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
)

// AdminListUsers always filters before sort and pagination, enriches account roles/emails
// via accounts.directory@1, and projects authoritative restriction & lifecycle snapshots
// via accounts.restrictions@1 (zero direct user-auths reads).
func (p *Profiles) AdminListUsers(ctx context.Context, q api.AdminUsersQuery) ([]api.Profile, int64, error) {
	status := strings.ToLower(strings.TrimSpace(q.Status))
	if q.BlockedOnly {
		if p.Restrictions == nil {
			return []api.Profile{}, 0, nil
		}
		stateFilter := ""
		if status == "muted" || status == "banned" {
			stateFilter = status
		}
		return p.adminListRestrictedUsers(ctx, q, stateFilter)
	}
	switch status {
	case "muted", "banned":
		if p.Restrictions == nil {
			return []api.Profile{}, 0, nil
		}
		return p.adminListRestrictedUsers(ctx, q, status)
	case "deactivating", "memorialized":
		if p.Restrictions == nil {
			return []api.Profile{}, 0, nil
		}
		return p.adminListLifecycleUsers(ctx, q, status)
	case "pending_review":
		q.PendingOnly = true
	}

	var parts []datastore.Filter
	if q.UID != nil {
		parts = append(parts, datastore.Eq("uid", *q.UID))
	}
	if q.PendingOnly {
		parts = append(parts, datastore.Eq("isUpdatedAfterReview", true))
	}
	if kw := strings.TrimSpace(q.Query); kw != "" {
		lower := strings.ToLower(kw)
		orClauses := []datastore.Filter{
			datastore.Contains("usernameLowerCase", lower, false),
			datastore.Contains("username", kw, true),
			datastore.Contains("userNickname", kw, true),
		}
		if parsedUID, err := strconv.ParseInt(strings.TrimPrefix(lower, "#"), 10, 64); err == nil && parsedUID > 0 {
			orClauses = append(orClauses, datastore.Eq("uid", parsedUID))
		}
		if p.Restrictions != nil {
			if emailIDs, err := p.Restrictions.SearchAccountIDsByEmail(ctx, kw, 100); err == nil && len(emailIDs) > 0 {
				orClauses = append(orClauses, datastore.In("UUID", emailIDs))
			}
		}
		parts = append(parts, datastore.Or(orClauses...))
	}
	filter := datastore.And(parts...)
	total, err := p.infos().Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Profile{}, 0, nil
	}
	sortField := "uid"
	if q.SortBy == "updatedAt" {
		sortField = "editDateTime"
	}
	desc := q.SortOrder == "desc"
	sortFields := []datastore.SortField{
		{Field: sortField, Desc: desc},
		{Field: "UUID", Desc: desc},
	}
	var docs []profileDoc
	if err := p.infos().Find(
		ctx,
		filter,
		datastore.FindOptions{
			Sort:  sortFields,
			Skip:  int64(q.Page-1) * int64(q.PageSize),
			Limit: int64(q.PageSize),
		},
		&docs,
	); err != nil {
		return nil, 0, err
	}
	ids := make([]string, 0, len(docs))
	for _, d := range docs {
		ids = append(ids, d.UUID)
	}
	nowMillis := clock.Now(p.Clock).UnixMilli()
	var summaries map[string]AccountSummary
	if p.Accounts != nil {
		accMap, err := p.Accounts.BatchByAccountIDs(ctx, ids)
		if err != nil {
			return nil, 0, err
		}
		summaries = accMap
	}
	var snapshots map[string]AccountAccessSnapshot
	if p.Restrictions != nil {
		if snapMap, err := p.Restrictions.BatchAccountStates(ctx, ids, nowMillis); err == nil {
			snapshots = snapMap
		}
	}
	out := make([]api.Profile, 0, len(docs))
	for _, d := range docs {
		var accPtr *AccountSummary
		if s, ok := summaries[d.UUID]; ok {
			copySum := s
			accPtr = &copySum
		}
		prof := toAPIProfile(d, accPtr, nowMillis)
		if snap, ok := snapshots[d.UUID]; ok {
			applyAccessSnapshot(&prof, snap)
		}
		out = append(out, prof)
	}
	return out, total, nil
}

func (p *Profiles) adminListRestrictedUsers(ctx context.Context, q api.AdminUsersQuery, state string) ([]api.Profile, int64, error) {
	nowMillis := clock.Now(p.Clock).UnixMilli()
	rows, total, err := p.Restrictions.ListRestricted(ctx, state, q.Page, q.PageSize, nowMillis)
	if err != nil {
		return nil, 0, err
	}
	if len(rows) == 0 {
		return []api.Profile{}, total, nil
	}
	ids := make([]string, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.AccountID)
	}
	var docs []profileDoc
	if err := p.infos().Find(ctx, datastore.In("UUID", ids), datastore.FindOptions{}, &docs); err != nil {
		return nil, 0, err
	}
	byID := make(map[string]profileDoc, len(docs))
	for _, d := range docs {
		byID[d.UUID] = d
	}
	snapshots, _ := p.Restrictions.BatchAccountStates(ctx, ids, nowMillis)
	out := make([]api.Profile, 0, len(rows))
	for _, r := range rows {
		d, ok := byID[r.AccountID]
		if !ok {
			d = profileDoc{UUID: r.AccountID, UID: r.UID}
		}
		prof := toAPIProfile(d, nil, nowMillis)
		prof.Email = r.Email
		if r.Roles != nil {
			prof.Roles = r.Roles
		}
		if snap, ok := snapshots[r.AccountID]; ok {
			applyAccessSnapshot(&prof, snap)
		} else {
			var restrictedAt int64
			if r.RestrictedAt != nil {
				restrictedAt = *r.RestrictedAt
			}
			prof.Restriction = &api.RestrictionInfo{
				State:        r.RestrictionState,
				MutedUntil:   r.MutedUntil,
				BannedUntil:  r.BannedUntil,
				Reason:       r.RestrictionReason,
				RestrictedAt: restrictedAt,
			}
		}
		out = append(out, prof)
	}
	return out, total, nil
}

func (p *Profiles) adminListLifecycleUsers(ctx context.Context, q api.AdminUsersQuery, lifecycleState string) ([]api.Profile, int64, error) {
	snaps, total, err := p.Restrictions.ListByLifecycleState(ctx, lifecycleState, q.Page, q.PageSize)
	if err != nil {
		return nil, 0, err
	}
	if len(snaps) == 0 {
		return []api.Profile{}, total, nil
	}
	ids := make([]string, 0, len(snaps))
	for _, s := range snaps {
		ids = append(ids, s.AccountID)
	}
	var docs []profileDoc
	if err := p.infos().Find(ctx, datastore.In("UUID", ids), datastore.FindOptions{}, &docs); err != nil {
		return nil, 0, err
	}
	byID := make(map[string]profileDoc, len(docs))
	for _, d := range docs {
		byID[d.UUID] = d
	}
	nowMillis := clock.Now(p.Clock).UnixMilli()
	out := make([]api.Profile, 0, len(snaps))
	for _, snap := range snaps {
		d, ok := byID[snap.AccountID]
		if !ok {
			d = profileDoc{UUID: snap.AccountID, UID: snap.UID}
		}
		prof := toAPIProfile(d, nil, nowMillis)
		applyAccessSnapshot(&prof, snap)
		out = append(out, prof)
	}
	return out, total, nil
}

func applyAccessSnapshot(prof *api.Profile, snap AccountAccessSnapshot) {
	if prof.Email == "" && snap.Email != "" {
		prof.Email = snap.Email
	}
	if len(snap.Roles) > 0 {
		prof.Roles = snap.Roles
	}
	rState := snap.RestrictionState
	if rState == "" {
		rState = "active"
	}
	var restrictedAt int64
	if snap.RestrictedAt != nil {
		restrictedAt = *snap.RestrictedAt
	}
	prof.Restriction = &api.RestrictionInfo{
		State:        rState,
		MutedUntil:   snap.MutedUntil,
		BannedUntil:  snap.BannedUntil,
		Reason:       snap.RestrictionReason,
		RestrictedAt: restrictedAt,
	}
	lState := snap.LifecycleState
	if lState == "" {
		lState = "active"
	}
	lc := &api.LifecycleInfo{
		State:                 lState,
		MemorialReason:        snap.MemorialReason,
		MemorialCommentPolicy: snap.MemorialCommentPolicy,
	}
	if snap.DeactivationRequestedAt != nil {
		lc.DeactivationRequestedAt = *snap.DeactivationRequestedAt
	}
	if snap.ScheduledDeletionAt != nil {
		lc.ScheduledDeletionAt = *snap.ScheduledDeletionAt
	}
	if snap.MemorializedAt != nil {
		lc.MemorializedAt = *snap.MemorializedAt
	}
	prof.Lifecycle = lc
}

func (p *Profiles) AdminApproveProfile(ctx context.Context, uid int64, editorID string, now int64) error {
	var saved profileDoc
	err := p.infos().FindOneAndUpdate(
		ctx,
		datastore.Eq("uid", uid),
		datastore.NewMutation().
			Set("isUpdatedAfterReview", false).
			Set("editOperatorUUID", editorID).
			Set("editDateTime", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true, Projection: []string{"UUID", "uid"}},
		&saved,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return errors.Join(api.ErrNotFound, datastore.ErrNotFound)
	}
	if err != nil {
		return err
	}
	if p.Cards != nil {
		p.Cards.InvalidateCard(saved.UUID, saved.UID)
	}
	return nil
}

// AdminRejectProfile dismisses a pending profile review flag without erasing the user's live profile fields.
func (p *Profiles) AdminRejectProfile(ctx context.Context, uid int64, editorID string, now int64) error {
	var saved profileDoc
	err := p.infos().FindOneAndUpdate(
		ctx,
		datastore.Eq("uid", uid),
		datastore.NewMutation().
			Set("isUpdatedAfterReview", false).
			Set("editOperatorUUID", editorID).
			Set("editDateTime", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true, Projection: []string{"UUID", "uid"}},
		&saved,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return errors.Join(api.ErrNotFound, datastore.ErrNotFound)
	}
	if err != nil {
		return err
	}
	if p.Cards != nil {
		p.Cards.InvalidateCard(saved.UUID, saved.UID)
	}
	return nil
}

func (p *Profiles) AdminClearProfile(ctx context.Context, uid int64, editorID string, now int64) error {
	var saved profileDoc
	err := p.infos().FindOneAndUpdate(
		ctx,
		datastore.Eq("uid", uid),
		datastore.NewMutation().
			Set("userNickname", "").
			Set("signature", "").
			Set("avatar", "").
			Set("userBannerImage", "").
			Set("isUpdatedAfterReview", false).
			Set("editOperatorUUID", editorID).
			Set("editDateTime", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true, Projection: []string{"UUID", "uid"}},
		&saved,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return errors.Join(api.ErrNotFound, datastore.ErrNotFound)
	}
	if err != nil {
		return err
	}
	if p.Cards != nil {
		p.Cards.InvalidateCard(saved.UUID, saved.UID)
	}
	return nil
}
