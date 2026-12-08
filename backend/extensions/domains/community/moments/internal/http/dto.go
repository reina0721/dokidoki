package httpapi

import (
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

type CreateMediaUploadSessionRequest struct {
	Kind              string `json:"kind"`
	ContentType       string `json:"contentType"`
	ImageContentType  string `json:"imageContentType"`
	ImageMaxBytes     int64  `json:"imageMaxBytes"`
	MotionContentType string `json:"motionContentType"`
	MotionMaxBytes    int64  `json:"motionMaxBytes"`
}

type UploadGrantDTO struct {
	AssetKey  string            `json:"assetKey"`
	UploadURL string            `json:"uploadUrl"`
	Method    string            `json:"method"`
	Headers   map[string]string `json:"headers,omitempty"`
	ExpiresAt string            `json:"expiresAt,omitempty"`
}

type MediaUploadSessionData struct {
	Kind        string          `json:"kind"`
	Image       UploadGrantDTO  `json:"image"`
	MotionVideo *UploadGrantDTO `json:"motionVideo,omitempty"`
}

type MediaAnchorInput struct {
	AnchorID  string         `json:"anchorId"`
	X         float64        `json:"x"`
	Y         float64        `json:"y"`
	Kind      string         `json:"kind"`
	TargetUID int64          `json:"targetUid"`
	Label     string         `json:"label"`
	RefID     string         `json:"refId"`
	Metadata  map[string]any `json:"metadata"`
}

type MediaItemInput struct {
	MediaID        string             `json:"mediaId"`
	Kind           string             `json:"kind"`
	ImageKey       string             `json:"imageKey"`
	MotionVideoKey string             `json:"motionVideoKey"`
	Width          int                `json:"width"`
	Height         int                `json:"height"`
	AspectRatio    float64            `json:"aspectRatio"`
	BlurHash       string             `json:"blurhash"`
	Anchors        []MediaAnchorInput `json:"anchors"`
}

type POIInput struct {
	Name    string  `json:"name"`
	Address string  `json:"address"`
	Lat     float64 `json:"lat"`
	Lng     float64 `json:"lng"`
}

type AttachmentInput struct {
	Kind  string    `json:"kind"`
	RefID string    `json:"refId"`
	POI   *POIInput `json:"poi"`
}

type RepostInput struct {
	Mode           string `json:"mode"`
	ParentMomentID string `json:"parentMomentId"`
}

type CommentPolicyInput struct {
	Mode          string `json:"mode"`
	MinFollowDays int    `json:"minFollowDays"`
}

type CreateMomentRequest struct {
	Kind                        string              `json:"kind"`
	Title                       string              `json:"title"`
	Body                        string              `json:"body"`
	Topics                      []string            `json:"topics"`
	TagIDs                      []int64             `json:"tagIds,omitempty"`
	Media                       []MediaItemInput    `json:"media"`
	Attachments                 []AttachmentInput   `json:"attachments"`
	Repost                      *RepostInput        `json:"repost"`
	Visibility                  string              `json:"visibility"`
	AllowedGroupIDs             []string            `json:"allowedGroupIds"`
	RequiredTierID              string              `json:"requiredTierId,omitempty"`
	IsTrialPreview              bool                `json:"isTrialPreview,omitempty"`
	ContainsCommercialPromotion bool                `json:"containsCommercialPromotion,omitempty"`
	DisclosureLabel             string              `json:"disclosureLabel,omitempty"`
	Status                      string              `json:"status"`
	AgeRating                   string              `json:"ageRating"`
	CommentPolicy               *CommentPolicyInput `json:"commentPolicy"`
}

type RepostMomentRequest struct {
	Mode                        string              `json:"mode"`
	Body                        string              `json:"body"`
	Topics                      []string            `json:"topics"`
	TagIDs                      []int64             `json:"tagIds,omitempty"`
	Media                       []MediaItemInput    `json:"media"`
	Attachments                 []AttachmentInput   `json:"attachments"`
	Visibility                  string              `json:"visibility"`
	AllowedGroupIDs             []string            `json:"allowedGroupIds"`
	RequiredTierID              string              `json:"requiredTierId,omitempty"`
	IsTrialPreview              bool                `json:"isTrialPreview,omitempty"`
	ContainsCommercialPromotion bool                `json:"containsCommercialPromotion,omitempty"`
	DisclosureLabel             string              `json:"disclosureLabel,omitempty"`
	AgeRating                   string              `json:"ageRating"`
	CommentPolicy               *CommentPolicyInput `json:"commentPolicy"`
}

type UpdateMomentRequest struct {
	Title                       transport.Optional[string]              `json:"title"`
	Body                        transport.Optional[string]              `json:"body"`
	Topics                      transport.Optional[[]string]            `json:"topics"`
	TagIDs                      transport.Optional[[]int64]             `json:"tagIds"`
	Media                       transport.Optional[[]MediaItemInput]    `json:"media"`
	Attachments                 transport.Optional[[]AttachmentInput]   `json:"attachments"`
	Visibility                  transport.Optional[string]              `json:"visibility"`
	AllowedGroupIDs             transport.Optional[[]string]            `json:"allowedGroupIds"`
	RequiredTierID              transport.Optional[string]              `json:"requiredTierId"`
	IsTrialPreview              transport.Optional[bool]                `json:"isTrialPreview"`
	ContainsCommercialPromotion transport.Optional[bool]                `json:"containsCommercialPromotion"`
	DisclosureLabel             transport.Optional[string]              `json:"disclosureLabel"`
	AgeRating                   transport.Optional[string]              `json:"ageRating"`
	CommentPolicy               transport.Optional[*CommentPolicyInput] `json:"commentPolicy"`
}

type ApproveMomentRequest struct {
	AgeRating         *string `json:"ageRating"`
	YouthPoolApproved *bool   `json:"youthPoolApproved"`
}

type RejectMomentRequest struct {
	Reason string `json:"reason"`
}

type UserSummaryDTO struct {
	UID      int64  `json:"uid"`
	Username string `json:"username,omitempty"`
	Nickname string `json:"nickname,omitempty"`
	Avatar   string `json:"avatar,omitempty"`
}

type MediaVariantDTO struct {
	Preset string `json:"preset"`
	Format string `json:"format"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Key    string `json:"key"`
	Bytes  int64  `json:"bytes"`
}

type MediaAnchorDTO struct {
	AnchorID          string          `json:"anchorId"`
	X                 float64         `json:"x"`
	Y                 float64         `json:"y"`
	Kind              string          `json:"kind"`
	TargetUID         int64           `json:"targetUid,omitempty"`
	TargetUser        *UserSummaryDTO `json:"targetUser,omitempty"`
	MentionRestricted bool            `json:"mentionRestricted,omitempty"`
	Label             string          `json:"label,omitempty"`
	RefID             string          `json:"refId,omitempty"`
	Metadata          map[string]any  `json:"metadata,omitempty"`
}

type MediaItemDTO struct {
	MediaID        string            `json:"mediaId"`
	Kind           string            `json:"kind"`
	ImageKey       string            `json:"imageKey"`
	MotionVideoKey string            `json:"motionVideoKey,omitempty"`
	Width          int               `json:"width,omitempty"`
	Height         int               `json:"height,omitempty"`
	AspectRatio    float64           `json:"aspectRatio,omitempty"`
	BlurHash       string            `json:"blurhash,omitempty"`
	Variants       []MediaVariantDTO `json:"variants,omitempty"`
	Anchors        []MediaAnchorDTO  `json:"anchors,omitempty"`
}

type POIDTO struct {
	Name    string  `json:"name"`
	Address string  `json:"address,omitempty"`
	Lat     float64 `json:"lat"`
	Lng     float64 `json:"lng"`
}

type EmbedCardDTO struct {
	Kind       string `json:"kind"`
	ID         string `json:"id,omitempty"`
	Title      string `json:"title,omitempty"`
	Summary    string `json:"summary,omitempty"`
	CoverURL   string `json:"coverUrl,omitempty"`
	AuthorUID  int64  `json:"authorUid,omitempty"`
	AuthorName string `json:"authorName,omitempty"`
	Available  bool   `json:"available"`
	Reason     string `json:"reason,omitempty"`
}

type AttachmentDTO struct {
	Kind  string        `json:"kind"`
	RefID string        `json:"refId,omitempty"`
	POI   *POIDTO       `json:"poi,omitempty"`
	Card  *EmbedCardDTO `json:"card,omitempty"`
}

type RepostTombstoneDTO struct {
	Unavailable bool   `json:"unavailable"`
	Reason      string `json:"reason"`
}

type RepostSummaryDTO struct {
	MomentID       string `json:"momentId"`
	AuthorUID      int64  `json:"authorUid"`
	AuthorUsername string `json:"authorUsername,omitempty"`
	AuthorNickname string `json:"authorNickname,omitempty"`
	AuthorAvatar   string `json:"authorAvatar,omitempty"`
	Kind           string `json:"kind"`
	Title          string `json:"title,omitempty"`
	Body           string `json:"body,omitempty"`
	CoverURL       string `json:"coverUrl,omitempty"`
	MediaCount     int    `json:"mediaCount"`
	Visibility     string `json:"visibility"`
	CreatedAt      string `json:"createdAt,omitempty"`
}

type RepostDTO struct {
	Mode           string              `json:"mode"`
	ParentMomentID string              `json:"parentMomentId"`
	RootMomentID   string              `json:"rootMomentId"`
	Parent         *RepostSummaryDTO   `json:"parent,omitempty"`
	Root           *RepostSummaryDTO   `json:"root,omitempty"`
	Tombstone      *RepostTombstoneDTO `json:"tombstone,omitempty"`
}

type CommentPolicyDTO struct {
	Mode          string `json:"mode"`
	MinFollowDays int    `json:"minFollowDays,omitempty"`
}

type IPRegionDTO struct {
	CountryCode string `json:"countryCode,omitempty"`
	RegionName  string `json:"regionName,omitempty"`
}

type CommercialDisclosureDTO struct {
	ContainsCommercialPromotion bool   `json:"containsCommercialPromotion"`
	DisclosureLabel             string `json:"disclosureLabel,omitempty"`
	BrandDealID                 string `json:"brandDealId,omitempty"`
	BrandName                   string `json:"brandName,omitempty"`
	Locked                      bool   `json:"locked"`
}

type MomentData struct {
	MomentID                    string                   `json:"momentId"`
	AuthorUID                   int64                    `json:"authorUid"`
	AuthorUsername              string                   `json:"authorUsername,omitempty"`
	AuthorNickname              string                   `json:"authorNickname,omitempty"`
	AuthorAvatar                string                   `json:"authorAvatar,omitempty"`
	Kind                        string                   `json:"kind"`
	Title                       string                   `json:"title,omitempty"`
	Body                        string                   `json:"body,omitempty"`
	Topics                      []string                 `json:"topics"`
	TagIDs                      []int64                  `json:"tagIds"`
	Media                       []MediaItemDTO           `json:"media"`
	Attachments                 []AttachmentDTO          `json:"attachments"`
	Repost                      *RepostDTO               `json:"repost,omitempty"`
	Visibility                  string                   `json:"visibility"`
	AllowedGroupIDs             []string                 `json:"allowedGroupIds,omitempty"`
	RequiredTierID              string                   `json:"requiredTierId,omitempty"`
	IsTrialPreview              bool                     `json:"isTrialPreview"`
	ContainsCommercialPromotion bool                     `json:"containsCommercialPromotion"`
	DisclosureLabel             string                   `json:"disclosureLabel,omitempty"`
	CommercialDisclosure        *CommercialDisclosureDTO `json:"commercialDisclosure,omitempty"`
	Status                      string                   `json:"status"`
	RejectReason                string                   `json:"rejectReason,omitempty"`
	AgeRating                   string                   `json:"ageRating"`
	YouthPoolApproved           bool                     `json:"youthPoolApproved"`
	CommentPolicy               CommentPolicyDTO         `json:"commentPolicy"`
	IPRegion                    *IPRegionDTO             `json:"ipRegion,omitempty"`
	RepostCount                 int64                    `json:"repostCount"`
	LikeCount                   int64                    `json:"likeCount"`
	CommentCount                int64                    `json:"commentCount"`
	ViewerLiked                 bool                     `json:"viewerLiked"`
	CreatedAt                   string                   `json:"createdAt,omitempty"`
	UpdatedAt                   string                   `json:"updatedAt,omitempty"`
}

type LikeData struct {
	Liked     bool  `json:"liked"`
	LikeCount int64 `json:"likeCount"`
}

type momentCursor struct {
	T  int64  `json:"t"`
	ID string `json:"id"`
}

func formatMillis(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}
