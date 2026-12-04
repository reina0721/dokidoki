package httpapi

import (
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
)

type CreateCommentRequest struct {
	Text string `json:"text"`
}

type VoteCommentRequest struct {
	Direction string `json:"direction"`
}

type CommentAuthorData struct {
	UID      int64  `json:"uid"`
	Username string `json:"username,omitempty"`
	Nickname string `json:"nickname,omitempty"`
	Avatar   string `json:"avatar,omitempty"`
}

type CommentData struct {
	CommentID  string            `json:"commentId"`
	VideoUUID  string            `json:"videoUuid"`
	VideoID    int64             `json:"videoId"`
	Floor      int64             `json:"floor"`
	Author     CommentAuthorData `json:"author"`
	Text       string            `json:"text"`
	Upvotes    int64             `json:"upvotes"`
	Downvotes  int64             `json:"downvotes"`
	ViewerVote string            `json:"viewerVote,omitempty"`
	CreatedAt  string            `json:"createdAt,omitempty"`
	UpdatedAt  string            `json:"updatedAt,omitempty"`
}

type CommentVoteData struct {
	CommentID  string `json:"commentId"`
	Upvotes    int64  `json:"upvotes"`
	Downvotes  int64  `json:"downvotes"`
	ViewerVote string `json:"viewerVote,omitempty"`
}

func formatMillis(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

func toCommentData(c api.Comment) CommentData {
	return CommentData{
		CommentID: c.CommentID,
		VideoUUID: c.VideoUUID,
		VideoID:   c.VideoID,
		Floor:     c.Floor,
		Author: CommentAuthorData{
			UID:      c.AuthorUID,
			Username: c.AuthorUsername,
			Nickname: c.AuthorNickname,
			Avatar:   c.AuthorAvatar,
		},
		Text:       c.Text,
		Upvotes:    c.Upvotes,
		Downvotes:  c.Downvotes,
		ViewerVote: c.ViewerVote,
		CreatedAt:  formatMillis(c.CreatedAt),
		UpdatedAt:  formatMillis(c.UpdatedAt),
	}
}
