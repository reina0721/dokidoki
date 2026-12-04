package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// AdminListUsers always applies $match BEFORE $sort BEFORE $skip/$limit, and enriches
// account roles/emails via accounts.directory@1 (zero direct user-auths reads).
func (p *Profiles) AdminListUsers(ctx context.Context, q api.AdminUsersQuery) ([]api.Profile, int64, error) {
	filter := bson.M{}
	if q.UID != nil {
		filter["uid"] = *q.UID
	}
	if q.PendingOnly {
		filter["isUpdatedAfterReview"] = true
	}
	if q.BlockedOnly {
		filter["blocked"] = true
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
	out := make([]api.Profile, 0, len(docs))
	for _, d := range docs {
		prof := toAPIProfile(d, nil)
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

func (p *Profiles) AdminApproveProfile(ctx context.Context, uid int64, editorID string, now int64) error {
	res, err := p.infos().UpdateOne(
		ctx,
		bson.M{"uid": uid},
		bson.M{"$set": bson.M{"isUpdatedAfterReview": false, "editOperatorUUID": editorID, "editDateTime": now}},
	)
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return errors.Join(api.ErrNotFound, mongo.ErrNoDocuments)
	}
	return nil
}

func (p *Profiles) AdminClearProfile(ctx context.Context, uid int64, editorID string, now int64) error {
	res, err := p.infos().UpdateOne(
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
			"$inc": bson.M{"_publicDetailRevision": int64(1)},
		},
	)
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return errors.Join(api.ErrNotFound, mongo.ErrNoDocuments)
	}
	return nil
}
