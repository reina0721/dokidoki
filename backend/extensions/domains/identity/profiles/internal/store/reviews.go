package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// AdminListUsers always applies $match BEFORE $sort BEFORE $skip/$limit, and enriches
// account roles/emails via accounts.directory@1 (zero direct user-auths reads).
// When BlockedOnly is set, authoritative restriction rows are read via accounts.restrictions@1.
func (p *Profiles) AdminListUsers(ctx context.Context, q api.AdminUsersQuery) ([]api.Profile, int64, error) {
	if q.BlockedOnly && p.Restrictions != nil {
		return p.adminListRestrictedUsers(ctx, q)
	}
	filter := bson.M{}
	if q.UID != nil {
		filter["uid"] = *q.UID
	}
	if q.PendingOnly {
		filter["isUpdatedAfterReview"] = true
	}
	if q.BlockedOnly {
		return []api.Profile{}, 0, nil
	}
	total, err := p.infos().CountDocuments(ctx, filter)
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
	dir := 1
	if q.SortOrder == "desc" {
		dir = -1
	}
	sortDoc := bson.D{{Key: sortField, Value: dir}, {Key: "UUID", Value: dir}}
	opts := options.Find().
		SetSort(sortDoc).
		SetSkip(int64(q.Page-1) * int64(q.PageSize)).
		SetLimit(int64(q.PageSize))
	cur, err := p.infos().Find(ctx, filter, opts)
	if err != nil {
		return nil, 0, err
	}
	var docs []profileDoc
	if err := cur.All(ctx, &docs); err != nil {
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
	cur, err := p.infos().Find(ctx, bson.M{"UUID": bson.M{"$in": ids}})
	if err != nil {
		return nil, 0, err
	}
	var docs []profileDoc
	if err := cur.All(ctx, &docs); err != nil {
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
		bson.M{"uid": uid},
		bson.M{"$set": bson.M{"isUpdatedAfterReview": false, "editOperatorUUID": editorID, "editDateTime": now}},
		options.FindOneAndUpdate().SetReturnDocument(options.After).SetProjection(bson.M{"UUID": 1, "uid": 1}),
	).Decode(&saved)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return errors.Join(api.ErrNotFound, mongo.ErrNoDocuments)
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
		bson.M{"uid": uid},
		bson.M{
			"$set": bson.M{
				"userNickname":         "",
				"signature":            "",
				"avatar":               "",
				"userBannerImage":      "",
				"isUpdatedAfterReview": false,
				"editOperatorUUID":     editorID,
				"editDateTime":         now,
			},
		},
		options.FindOneAndUpdate().SetReturnDocument(options.After).SetProjection(bson.M{"UUID": 1, "uid": 1}),
	).Decode(&saved)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return errors.Join(api.ErrNotFound, mongo.ErrNoDocuments)
	}
	if err != nil {
		return err
	}
	if p.Cards != nil {
		p.Cards.InvalidateCard(saved.UUID, saved.UID)
	}
	return nil
}
