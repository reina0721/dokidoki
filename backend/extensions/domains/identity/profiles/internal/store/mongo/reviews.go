package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/profile"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/review"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func (p *Profiles) Reviews(ctx context.Context, q review.Query) ([]profile.Fields, int64, error) {
	fields := profileProjection("uid UUID userCreateDateTime roles email totalCount")
	base := bson.A{}
	if q.BlockedOnly {
		base = append(base, bson.M{"$match": bson.M{"roles": "blocked"}})
	}
	base = append(base, joinProfile("user-infos", "UUID", "profile", true)...)
	countPipeline := append(bson.A{}, base...)
	rowsPipeline := append(bson.A{}, base...)
	profileFrom(fields, "profile", "username userNickname")
	if !q.BlockedOnly {
		rowsPipeline = append(rowsPipeline, invitationRows(p.Invitations.ProfileInvitationSourceV1())...)
		fields["invitationCode"] = "$invitation.invitationCode"
		profileFrom(fields, "profile", "avatar userBannerImage signature gender userBirthday isUpdatedAfterReview editOperatorUUID editDateTime")
	}
	order := 1
	if q.Descending {
		order = -1
	}
	rowsPipeline = append(rowsPipeline, bson.M{"$sort": bson.M{"profile." + q.Sort: order}}, bson.M{"$skip": (q.Page - 1) * q.Size}, bson.M{"$limit": q.Size})
	filter := bson.M{}
	if !q.BlockedOnly && q.UID != nil && *q.UID != -1 {
		filter["uid"] = *q.UID
	}
	if !q.BlockedOnly && q.PendingOnly {
		filter["profile.isUpdatedAfterReview"] = true
	}
	if len(filter) > 0 {
		countPipeline = append(countPipeline, bson.M{"$match": filter})
		rowsPipeline = append(rowsPipeline, bson.M{"$match": filter})
	}
	count, err := p.profileRows(ctx, p.accounts(), append(countPipeline, bson.M{"$count": "n"}))
	if err != nil {
		return nil, 0, err
	}
	var total int64
	if len(count) > 0 {
		switch n := count[0]["n"].(type) {
		case int32:
			total = int64(n)
		case int64:
			total = n
		}
	}
	rows, err := p.profileRows(ctx, p.accounts(), append(rowsPipeline, bson.M{"$project": fields}))
	return rows, total, err
}

func (p *Profiles) Approve(ctx context.Context, uuid string) error {
	res, err := p.Database.Database().Collection("user-infos").UpdateOne(ctx, bson.M{"UUID": uuid}, bson.M{"$set": bson.M{"isUpdatedAfterReview": false, "editDateTime": clock.Now(p.Clock).UnixMilli()}})
	if err == nil && res.MatchedCount == 0 {
		return errors.Join(profile.ErrMissing, mongo.ErrNoDocuments)
	}
	return err
}

func invitationRows(source string) bson.A {
	return bson.A{
		bson.M{"$lookup": bson.M{"from": source, "localField": "UUID", "foreignField": "assigneeUUID", "pipeline": bson.A{bson.M{"$project": bson.M{"_id": 0, "invitationCode": 1}}}, "as": "invitation"}},
		bson.M{"$unwind": bson.M{"path": "$invitation", "preserveNullAndEmptyArrays": true}},
	}
}
