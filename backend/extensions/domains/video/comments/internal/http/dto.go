package httpapi

import (
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
)

type CreateCommentRequest struct {
	Text            string   `json:"text"`
	ParentCommentID string   `json:"parentCommentId,omitempty"`
	Images          []string `json:"images,omitempty"`
	StickerID       string   `json:"stickerId,omitempty"`
	MentionUIDs     []int64  `json:"mentionUids,omitempty"`
	BlockID         string   `json:"blockId,omitempty"`
	ParagraphHash   string   `json:"paragraphHash,omitempty"`
	QuoteExcerpt    string   `json:"quoteExcerpt,omitempty"`
	Sage            bool     `json:"sage,omitempty"`
	UnlockToken     string   `json:"unlockToken,omitempty"`
}

type VoteCommentRequest struct {
	Direction string `json:"direction"`
}

type ImageUploadSessionRequest struct {
	ContentType string `json:"contentType,omitempty"`
}

type ImageUploadGrantData struct {
	AssetKey  string            `json:"assetKey"`
	UploadURL string            `json:"uploadUrl"`
	Method    string            `json:"method"`
	Headers   map[string]string `json:"headers,omitempty"`
	ExpiresAt string            `json:"expiresAt"`
}

type CommentBadgeData struct {
	Tier     string `json:"tier,omitempty"`
	Title    string `json:"title,omitempty"`
	Category string `json:"category,omitempty"`
}

type CommentDecorationsData struct {
	AvatarFrame   string `json:"avatarFrame,omitempty"`
	SpaceBg       string `json:"spaceBg,omitempty"`
	CommentBubble string `json:"commentBubble,omitempty"`
	NicknameColor string `json:"nicknameColor,omitempty"`
	FanBadge      string `json:"fanBadge,omitempty"`
}

type CommentAuthorData struct {
	UID                 int64                   `json:"uid"`
	Username            string                  `json:"username,omitempty"`
	Nickname            string                  `json:"nickname,omitempty"`
	Avatar              string                  `json:"avatar,omitempty"`
	OfficialBadge       *CommentBadgeData       `json:"officialBadge,omitempty"`
	EquippedDecorations *CommentDecorationsData `json:"equippedDecorations,omitempty"`
}

type CommentReplyToData struct {
	UID      int64  `json:"uid"`
	Username string `json:"username,omitempty"`
	Nickname string `json:"nickname,omitempty"`
}

type CommentTimestampData struct {
	Raw     string  `json:"raw"`
	Seconds float64 `json:"seconds"`
	Offset  int     `json:"offset"`
	Length  int     `json:"length"`
}

type CommentIPRegionData struct {
	CountryCode string `json:"countryCode,omitempty"`
	RegionName  string `json:"regionName,omitempty"`
}

type CommentData struct {
	CommentID        string                 `json:"commentId"`
	TargetType       string                 `json:"targetType,omitempty"`
	TargetID         string                 `json:"targetId,omitempty"`
	VideoUUID        string                 `json:"videoUuid,omitempty"`
	VideoID          int64                  `json:"videoId,omitempty"`
	Floor            int64                  `json:"floor,omitempty"`
	RootCommentID    string                 `json:"rootCommentId,omitempty"`
	ParentCommentID  string                 `json:"parentCommentId,omitempty"`
	ReplyTo          *CommentReplyToData    `json:"replyTo,omitempty"`
	ReplyCount       int64                  `json:"replyCount,omitempty"`
	Tombstoned       bool                   `json:"tombstoned,omitempty"`
	HotScore         float64                `json:"hotScore,omitempty"`
	IsTargetAuthor   bool                   `json:"isTargetAuthor,omitempty"`
	Pinned           bool                   `json:"pinned,omitempty"`
	Featured         bool                   `json:"featured,omitempty"`
	AuthorLiked      bool                   `json:"authorLiked,omitempty"`
	AuthorReplied    bool                   `json:"authorReplied,omitempty"`
	Author           CommentAuthorData      `json:"author"`
	Text             string                 `json:"text"`
	Images           []string               `json:"images,omitempty"`
	StickerID        string                 `json:"stickerId,omitempty"`
	Timestamps       []CommentTimestampData `json:"timestamps,omitempty"`
	MentionUIDs      []int64                `json:"mentionUids,omitempty"`
	ModerationStatus string                 `json:"moderationStatus,omitempty"`
	BlockID          string                 `json:"blockId,omitempty"`
	ParagraphHash    string                 `json:"paragraphHash,omitempty"`
	QuoteExcerpt     string                 `json:"quoteExcerpt,omitempty"`
	Sage             bool                   `json:"sage,omitempty"`
	IPRegion         *CommentIPRegionData   `json:"ipRegion,omitempty"`
	Upvotes          int64                  `json:"upvotes"`
	Downvotes        int64                  `json:"downvotes"`
	ViewerVote       string                 `json:"viewerVote,omitempty"`
	PreviewReplies   []CommentData          `json:"previewReplies,omitempty"`
	CreatedAt        string                 `json:"createdAt,omitempty"`
	UpdatedAt        string                 `json:"updatedAt,omitempty"`
}

type CommentVoteData struct {
	CommentID   string `json:"commentId"`
	Upvotes     int64  `json:"upvotes"`
	Downvotes   int64  `json:"downvotes"`
	ViewerVote  string `json:"viewerVote,omitempty"`
	AuthorLiked bool   `json:"authorLiked,omitempty"`
}

type CommentThreadData struct {
	FocusCommentID string        `json:"focusCommentId"`
	RootCommentID  string        `json:"rootCommentId"`
	Comments       []CommentData `json:"comments"`
}

type ParagraphCountsData struct {
	TargetType string           `json:"targetType"`
	TargetID   string           `json:"targetId"`
	Counts     map[string]int64 `json:"counts"`
}

func formatMillis(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

func toCommentData(c api.Comment) CommentData {
	author := CommentAuthorData{
		UID:      c.AuthorUID,
		Username: c.AuthorUsername,
		Nickname: c.AuthorNickname,
		Avatar:   c.AuthorAvatar,
	}
	if c.OfficialBadge != nil {
		author.OfficialBadge = &CommentBadgeData{
			Tier:     c.OfficialBadge.Tier,
			Title:    c.OfficialBadge.Title,
			Category: c.OfficialBadge.Category,
		}
	}
	if c.EquippedDecorations != nil {
		author.EquippedDecorations = &CommentDecorationsData{
			AvatarFrame:   c.EquippedDecorations.AvatarFrame,
			SpaceBg:       c.EquippedDecorations.SpaceBg,
			CommentBubble: c.EquippedDecorations.CommentBubble,
			NicknameColor: c.EquippedDecorations.NicknameColor,
			FanBadge:      c.EquippedDecorations.FanBadge,
		}
	}
	var replyTo *CommentReplyToData
	if c.ReplyToUID > 0 || c.ReplyToUsername != "" || c.ReplyToNickname != "" {
		replyTo = &CommentReplyToData{
			UID:      c.ReplyToUID,
			Username: c.ReplyToUsername,
			Nickname: c.ReplyToNickname,
		}
	}
	var ts []CommentTimestampData
	if len(c.Timestamps) > 0 {
		ts = make([]CommentTimestampData, len(c.Timestamps))
		for i, item := range c.Timestamps {
			ts[i] = CommentTimestampData{
				Raw:     item.Raw,
				Seconds: item.Seconds,
				Offset:  item.Offset,
				Length:  item.Length,
			}
		}
	}
	var ipReg *CommentIPRegionData
	if c.IPRegion != nil && (c.IPRegion.CountryCode != "" || c.IPRegion.RegionName != "") {
		ipReg = &CommentIPRegionData{
			CountryCode: c.IPRegion.CountryCode,
			RegionName:  c.IPRegion.RegionName,
		}
	}
	var previews []CommentData
	if len(c.PreviewReplies) > 0 {
		previews = make([]CommentData, len(c.PreviewReplies))
		for i, r := range c.PreviewReplies {
			previews[i] = toCommentData(r)
		}
	}
	return CommentData{
		CommentID:        c.CommentID,
		TargetType:       c.TargetType,
		TargetID:         c.TargetID,
		VideoUUID:        c.VideoUUID,
		VideoID:          c.VideoID,
		Floor:            c.Floor,
		RootCommentID:    c.RootCommentID,
		ParentCommentID:  c.ParentCommentID,
		ReplyTo:          replyTo,
		ReplyCount:       c.ReplyCount,
		Tombstoned:       c.Tombstoned,
		HotScore:         c.HotScore,
		IsTargetAuthor:   c.IsTargetAuthor,
		Pinned:           c.Pinned,
		Featured:         c.Featured,
		AuthorLiked:      c.AuthorLiked,
		AuthorReplied:    c.AuthorReplied,
		Author:           author,
		Text:             c.Text,
		Images:           c.Images,
		StickerID:        c.StickerID,
		Timestamps:       ts,
		MentionUIDs:      c.MentionUIDs,
		ModerationStatus: c.ModerationStatus,
		BlockID:          c.BlockID,
		ParagraphHash:    c.ParagraphHash,
		QuoteExcerpt:     c.QuoteExcerpt,
		Sage:             c.Sage,
		IPRegion:         ipReg,
		Upvotes:          c.Upvotes,
		Downvotes:        c.Downvotes,
		ViewerVote:       c.ViewerVote,
		PreviewReplies:   previews,
		CreatedAt:        formatMillis(c.CreatedAt),
		UpdatedAt:        formatMillis(c.UpdatedAt),
	}
}
