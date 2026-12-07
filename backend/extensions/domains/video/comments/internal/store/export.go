package store

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

const maxExportRecords = 10000

// ExportAccountData serializes the user's authored comments and comment votes
// for the dataexport.sources@1 contribution slot (comments-export.json).
func ExportAccountData(ctx context.Context, conn docconn.Connection, accountID string) ([]byte, error) {
	if accountID == "" {
		return []byte(`{"comments":[],"votes":[]}`), nil
	}
	db := docconn.Database(conn)
	if db == nil {
		return nil, errors.New("comments database unavailable")
	}

	cur, err := db.Collection("video-comments", options.Collection().SetReadPreference(readpref.SecondaryPreferred())).Find(
		ctx,
		bson.M{"accountId": accountID},
		options.Find().
			SetSort(bson.D{{Key: "createdAt", Value: int32(-1)}, {Key: "commentId", Value: int32(-1)}}).
			SetLimit(maxExportRecords),
	)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var docs []commentDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}

	type exportedIPRegion struct {
		CountryCode string `json:"countryCode,omitempty"`
		RegionName  string `json:"regionName,omitempty"`
	}
	type exportedComment struct {
		CommentID        string            `json:"commentId"`
		TargetType       string            `json:"targetType"`
		TargetID         string            `json:"targetId"`
		Floor            int64             `json:"floor,omitempty"`
		RootCommentID    string            `json:"rootCommentId,omitempty"`
		ParentCommentID  string            `json:"parentCommentId,omitempty"`
		Text             string            `json:"text"`
		Images           []string          `json:"images,omitempty"`
		StickerID        string            `json:"stickerId,omitempty"`
		ParagraphHash    string            `json:"paragraphHash,omitempty"`
		ModerationStatus string            `json:"moderationStatus"`
		Tombstoned       bool              `json:"tombstoned,omitempty"`
		Upvotes          int64             `json:"upvotes"`
		Downvotes        int64             `json:"downvotes"`
		IPRegion         *exportedIPRegion `json:"ipRegion,omitempty"`
		CreatedAt        int64             `json:"createdAt"`
		UpdatedAt        int64             `json:"updatedAt"`
	}
	exportedComments := make([]exportedComment, 0, len(docs))
	for _, d := range docs {
		tt, tid := effectiveTarget(d)
		var ipReg *exportedIPRegion
		if d.IPRegion != nil && (d.IPRegion.CountryCode != "" || d.IPRegion.RegionName != "") {
			ipReg = &exportedIPRegion{
				CountryCode: d.IPRegion.CountryCode,
				RegionName:  d.IPRegion.RegionName,
			}
		}
		exportedComments = append(exportedComments, exportedComment{
			CommentID:        d.CommentID,
			TargetType:       tt,
			TargetID:         tid,
			Floor:            d.Floor,
			RootCommentID:    d.RootCommentID,
			ParentCommentID:  d.ParentCommentID,
			Text:             d.Text,
			Images:           d.Images,
			StickerID:        d.StickerID,
			ParagraphHash:    d.ParagraphHash,
			ModerationStatus: effectiveModerationStatus(d.ModerationStatus),
			Tombstoned:       d.Tombstoned,
			Upvotes:          d.Upvotes,
			Downvotes:        d.Downvotes,
			IPRegion:         ipReg,
			CreatedAt:        d.CreatedAt,
			UpdatedAt:        d.UpdatedAt,
		})
	}

	vcur, err := db.Collection("video-comment-votes", options.Collection().SetReadPreference(readpref.SecondaryPreferred())).Find(
		ctx,
		bson.M{"accountId": accountID},
		options.Find().
			SetSort(bson.D{{Key: "updatedAt", Value: int32(-1)}}).
			SetLimit(maxExportRecords),
	)
	if err != nil {
		return nil, err
	}
	defer vcur.Close(ctx)
	type exportedVote struct {
		CommentID string `bson:"commentId" json:"commentId"`
		Direction string `bson:"direction" json:"direction"`
		CreatedAt int64  `bson:"createdAt" json:"createdAt,omitempty"`
		UpdatedAt int64  `bson:"updatedAt" json:"updatedAt,omitempty"`
	}
	var votes []exportedVote
	if err := vcur.All(ctx, &votes); err != nil {
		return nil, err
	}
	if votes == nil {
		votes = []exportedVote{}
	}

	payload := struct {
		Comments []exportedComment `json:"comments"`
		Votes    []exportedVote    `json:"votes"`
	}{
		Comments: exportedComments,
		Votes:    votes,
	}
	return json.Marshal(payload)
}
