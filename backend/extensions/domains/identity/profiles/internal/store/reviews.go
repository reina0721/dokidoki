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

// AdminListUsers always filters before sort and pagination, and enriches account roles/emails
// via accounts.directory@1 (zero direct user-auths reads).
// When BlockedOnly is set, authoritative restriction rows are read via accounts.restrictions@1.
func (p *Profiles) AdminListUsers(ctx context.Context, q api.AdminUsersQuery) ([]api.Profile, int64, error) {
	if q.BlockedOnly && p.Restrictions != nil {
		return p.adminListRestrictedUsers(ctx, q)
	}
	if q.BlockedOnly {
		return []api.Profile{}, 0, nil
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
	var summaries map[string]struct {
		Email string
		Roles []string
		At    int64
	}
	if p.Accounts != nil {
		accMap, err := p.Accounts.BatchByAccountIDs(ctx, ids)
		if err != nil {
			return nil, 0, err
		}
		summaries = make(map[string]struct {
			Email string
			Roles []string
			At    int64
		}, len(accMap))
		for id, s := range accMap {
			summaries[id] = struct {
				Email string
				Roles []string
				At    int64
			}{Email: s.Email, Roles: s.Roles, At: s.CreatedAt}
		}
	}
	nowMillis := clock.Now(p.Clock).UnixMilli()
	out := make([]api.Profile, 0, len(docs))
	for _, d := range docs {
		prof := toAPIProfile(d, nil, nowMillis)
		if s, ok := summaries[d.UUID]; ok {
			prof.Email = s.Email
			if s.Roles != nil {
				prof.Roles = s.Roles
			}
			if s.At > 0 {
				prof.CreatedAt = s.At
			}
		}
		out = append(out, prof)
	}
	return out, total, nil
}

func (p *Profiles) adminListRestrictedUsers(ctx context.Context, q api.AdminUsersQuery) ([]api.Profile, int64, error) {
	rows, total, err := p.Restrictions.ListRestricted(ctx, "", q.Page, q.PageSize, clock.Now(p.Clock).UnixMilli())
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
	nowMillis := clock.Now(p.Clock).UnixMilli()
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
		out = append(out, prof)
	}
	return out, total, nil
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
