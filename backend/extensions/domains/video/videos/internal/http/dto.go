package httpapi

import (
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
)

type VideoPartDTO struct {
	PartID   int     `json:"partId,omitempty"`
	Title    string  `json:"title"`
	Link     string  `json:"link"`
	Duration float64 `json:"duration,omitempty"`
}

type CreateVideoRequest struct {
	Title          string         `json:"title"`
	Description    string         `json:"description"`
	Cover          string         `json:"cover"`
	Category       string         `json:"category"`
	Copyright      string         `json:"copyright"`
	OriginalAuthor string         `json:"originalAuthor"`
	OriginalLink   string         `json:"originalLink"`
	Duration       float64        `json:"duration"`
	TagIDs         []int64        `json:"tagIds"`
	Parts          []VideoPartDTO `json:"parts"`
}

type UpdateVideoRequest struct {
	Title          transport.Optional[string]         `json:"title"`
	Description    transport.Optional[string]         `json:"description"`
	Cover          transport.Optional[string]         `json:"cover"`
	Category       transport.Optional[string]         `json:"category"`
	Copyright      transport.Optional[string]         `json:"copyright"`
	OriginalAuthor transport.Optional[string]         `json:"originalAuthor"`
	OriginalLink   transport.Optional[string]         `json:"originalLink"`
	Duration       transport.Optional[float64]        `json:"duration"`
	TagIDs         transport.Optional[[]int64]        `json:"tagIds"`
	Parts          transport.Optional[[]VideoPartDTO] `json:"parts"`
}

type ApproveVideoRequest struct {
	AssignVideoID *int64 `json:"assignVideoId,omitempty"`
}

type RejectVideoRequest struct {
	Reason string `json:"reason"`
}

type CreateUploadSessionRequest struct {
	FileSizeBytes int64  `json:"fileSizeBytes"`
	Metadata      string `json:"metadata,omitempty"`
}

type UploadGrantData struct {
	UploadURL string `json:"uploadUrl"`
	AssetKey  string `json:"assetKey,omitempty"`
	ExpiresAt string `json:"expiresAt"`
}

type AuthorData struct {
	UID      int64  `json:"uid"`
	Username string `json:"username,omitempty"`
	Nickname string `json:"nickname,omitempty"`
	Avatar   string `json:"avatar,omitempty"`
}

type VoteSummaryData struct {
	Upvotes    int64  `json:"upvotes"`
	Downvotes  int64  `json:"downvotes"`
	ViewerVote string `json:"viewerVote,omitempty"`
}

type VideoData struct {
	VideoUUID      string           `json:"videoUuid"`
	VideoID        int64            `json:"videoId,omitempty"`
	ShortCode      string           `json:"shortCode,omitempty"`
	Status         string           `json:"status"`
	RejectReason   string           `json:"rejectReason,omitempty"`
	Title          string           `json:"title"`
	Description    string           `json:"description,omitempty"`
	Cover          string           `json:"cover,omitempty"`
	Category       string           `json:"category,omitempty"`
	Copyright      string           `json:"copyright,omitempty"`
	OriginalAuthor string           `json:"originalAuthor,omitempty"`
	OriginalLink   string           `json:"originalLink,omitempty"`
	Duration       float64          `json:"duration"`
	TagIDs         []int64          `json:"tagIds"`
	Parts          []VideoPartDTO   `json:"parts,omitempty"`
	Author         AuthorData       `json:"author"`
	WatchedCount   int64            `json:"watchedCount"`
	Votes          *VoteSummaryData `json:"votes,omitempty"`
	IsFollowing    bool             `json:"isFollowing,omitempty"`
	IsBlocked      bool             `json:"isBlocked,omitempty"`
	UploadedAt     string           `json:"uploadedAt,omitempty"`
	UpdatedAt      string           `json:"updatedAt,omitempty"`
}

func formatMillis(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

func toVideoData(v api.Video, author *ProfileCard) VideoData {
	parts := make([]VideoPartDTO, 0, len(v.Parts))
	for _, p := range v.Parts {
		parts = append(parts, VideoPartDTO{PartID: p.PartID, Title: p.Title, Link: p.Link, Duration: p.Duration})
	}
	tagIDs := v.TagIDs
	if tagIDs == nil {
		tagIDs = []int64{}
	}
	ad := AuthorData{UID: v.AuthorUID}
	if author != nil {
		ad.Username = author.Username
		ad.Nickname = author.Nickname
		ad.Avatar = author.Avatar
		if ad.UID == 0 {
			ad.UID = author.UID
		}
	}
	return VideoData{
		VideoUUID:      v.VideoUUID,
		VideoID:        v.VideoID,
		ShortCode:      v.ShortCode,
		Status:         v.Status,
		RejectReason:   v.RejectReason,
		Title:          v.Title,
		Description:    v.Description,
		Cover:          v.Cover,
		Category:       v.Category,
		Copyright:      v.Copyright,
		OriginalAuthor: v.OriginalAuthor,
		OriginalLink:   v.OriginalLink,
		Duration:       v.Duration,
		TagIDs:         tagIDs,
		Parts:          parts,
		Author:         ad,
		WatchedCount:   v.WatchedCount,
		UploadedAt:     formatMillis(v.UploadedAt),
		UpdatedAt:      formatMillis(v.UpdatedAt),
	}
}
