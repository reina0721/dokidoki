package store

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

const maxExportRecords = 10000

// ExportAccountData serializes the user's authored comments and comment votes
// for the dataexport.sources@1 contribution slot (comments-export.json).
func ExportAccountData(ctx context.Context, st datastore.Store, accountID string) ([]byte, error) {
	if accountID == "" {
		return []byte(`{"comments":[],"votes":[]}`), nil
	}
	if st == nil {
		return nil, errors.New("comments datastore unavailable")
	}

	var docs []commentDoc
	err := st.Collection("video-comments").Find(
		ctx,
		datastore.Eq("accountId", accountID),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("commentId")},
			Limit: maxExportRecords,
		},
		&docs,
	)
	if err != nil {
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
		BlockID          string            `json:"blockId,omitempty"`
		ParagraphHash    string            `json:"paragraphHash,omitempty"`
		QuoteExcerpt     string            `json:"quoteExcerpt,omitempty"`
		Sage             bool              `json:"sage,omitempty"`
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
			BlockID:          d.BlockID,
			ParagraphHash:    d.ParagraphHash,
			QuoteExcerpt:     d.QuoteExcerpt,
			Sage:             d.Sage,
			ModerationStatus: effectiveModerationStatus(d.ModerationStatus),
			Tombstoned:       d.Tombstoned,
			Upvotes:          d.Upvotes,
			Downvotes:        d.Downvotes,
			IPRegion:         ipReg,
			CreatedAt:        d.CreatedAt,
			UpdatedAt:        d.UpdatedAt,
		})
	}

	type exportedVote struct {
		CommentID string `store:"commentId" json:"commentId"`
		Direction string `store:"direction" json:"direction"`
		CreatedAt int64  `store:"createdAt" json:"createdAt,omitempty"`
		UpdatedAt int64  `store:"updatedAt" json:"updatedAt,omitempty"`
	}
	var votes []exportedVote
	err = st.Collection("video-comment-votes").Find(
		ctx,
		datastore.Eq("accountId", accountID),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("updatedAt")},
			Limit: maxExportRecords,
		},
		&votes,
	)
	if err != nil {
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
