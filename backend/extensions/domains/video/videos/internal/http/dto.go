package httpapi

import (
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
)

type ChapterDTO struct {
	Title        string  `json:"title"`
	StartSeconds float64 `json:"startSeconds"`
	EndSeconds   float64 `json:"endSeconds"`
}

type PartSegmentsDTO struct {
	IntroStartSeconds *float64 `json:"introStartSeconds,omitempty"`
	IntroEndSeconds   *float64 `json:"introEndSeconds,omitempty"`
	OutroStartSeconds *float64 `json:"outroStartSeconds,omitempty"`
	OutroEndSeconds   *float64 `json:"outroEndSeconds,omitempty"`
}

type VideoPartDTO struct {
	PartID   int              `json:"partId,omitempty"`
	Title    string           `json:"title"`
	Link     string           `json:"link"`
	Duration float64          `json:"duration,omitempty"`
	Chapters []ChapterDTO     `json:"chapters,omitempty"`
	Segments *PartSegmentsDTO `json:"segments,omitempty"`
}

type CommentPolicyDTO struct {
	Mode          string `json:"mode"`
	MinFollowDays int    `json:"minFollowDays,omitempty"`
}

type IPRegionDTO struct {
	CountryCode string `json:"countryCode,omitempty"`
	RegionName  string `json:"regionName,omitempty"`
}

type CollaboratorData struct {
	UID         int64  `json:"uid"`
	Role        string `json:"role"`
	Status      string `json:"status"`
	Username    string `json:"username,omitempty"`
	Nickname    string `json:"nickname,omitempty"`
	Avatar      string `json:"avatar,omitempty"`
	InvitedAt   string `json:"invitedAt,omitempty"`
	RespondedAt string `json:"respondedAt,omitempty"`
}

type CreateVideoRequest struct {
	SaveAsDraft                 bool              `json:"saveAsDraft,omitempty"`
	ScheduledPublishAt          string            `json:"scheduledPublishAt,omitempty"`
	Visibility                  string            `json:"visibility,omitempty"`
	RequiredTierID              string            `json:"requiredTierId,omitempty"`
	IsTrialPreview              bool              `json:"isTrialPreview,omitempty"`
	ContainsCommercialPromotion bool              `json:"containsCommercialPromotion,omitempty"`
	DisclosureLabel             string            `json:"disclosureLabel,omitempty"`
	Password                    string            `json:"password,omitempty"`
	AgeRating          string            `json:"ageRating,omitempty"`
	YouthPoolApproved  bool              `json:"youthPoolApproved,omitempty"`
	CommentPolicy      *CommentPolicyDTO `json:"commentPolicy,omitempty"`
	Format             string            `json:"format,omitempty"`
	AspectWidth        int               `json:"aspectWidth,omitempty"`
	AspectHeight       int               `json:"aspectHeight,omitempty"`
	StoryTTLHours      int               `json:"storyTtlHours,omitempty"`
	ExpiresAt          string            `json:"expiresAt,omitempty"`
	Title              string            `json:"title"`
	Description        string            `json:"description"`
	Cover              string            `json:"cover"`
	Category           string            `json:"category"`
	Partition          string            `json:"partition,omitempty"`
	SubPartition       string            `json:"subPartition,omitempty"`
	Copyright          string            `json:"copyright"`
	OriginalAuthor     string            `json:"originalAuthor"`
	OriginalLink       string            `json:"originalLink"`
	Duration           float64           `json:"duration"`
	TagIDs             []int64           `json:"tagIds"`
	Parts              []VideoPartDTO    `json:"parts"`
}

type UpdateVideoRequest struct {
	Visibility                  transport.Optional[string]           `json:"visibility"`
	RequiredTierID              transport.Optional[string]           `json:"requiredTierId"`
	IsTrialPreview              transport.Optional[bool]             `json:"isTrialPreview"`
	ContainsCommercialPromotion transport.Optional[bool]             `json:"containsCommercialPromotion"`
	DisclosureLabel             transport.Optional[string]           `json:"disclosureLabel"`
	Password                    transport.Optional[string]           `json:"password"`
	AgeRating         transport.Optional[string]           `json:"ageRating"`
	YouthPoolApproved transport.Optional[bool]             `json:"youthPoolApproved"`
	CommentPolicy     transport.Optional[CommentPolicyDTO] `json:"commentPolicy"`
	Format            transport.Optional[string]           `json:"format"`
	AspectWidth       transport.Optional[int]              `json:"aspectWidth"`
	AspectHeight      transport.Optional[int]              `json:"aspectHeight"`
	Title             transport.Optional[string]           `json:"title"`
	Description       transport.Optional[string]           `json:"description"`
	Cover             transport.Optional[string]           `json:"cover"`
	Category          transport.Optional[string]           `json:"category"`
	Partition         transport.Optional[string]           `json:"partition"`
	SubPartition      transport.Optional[string]           `json:"subPartition"`
	Copyright         transport.Optional[string]           `json:"copyright"`
	OriginalAuthor    transport.Optional[string]           `json:"originalAuthor"`
	OriginalLink      transport.Optional[string]           `json:"originalLink"`
	Duration          transport.Optional[float64]          `json:"duration"`
	TagIDs            transport.Optional[[]int64]          `json:"tagIds"`
	Parts             transport.Optional[[]VideoPartDTO]   `json:"parts"`
}

type ScheduleVideoRequest struct {
	ScheduledPublishAt string `json:"scheduledPublishAt"`
}

type UnlockVideoRequest struct {
	Password string `json:"password"`
}

type UnlockVideoData struct {
	AccessToken string `json:"accessToken"`
	ExpiresAt   string `json:"expiresAt"`
}

type InviteCollaboratorRequest struct {
	UID  int64  `json:"uid"`
	Role string `json:"role"`
}

type CollaborationItemData struct {
	Video        VideoData        `json:"video"`
	Collaborator CollaboratorData `json:"collaborator"`
}

type UpdatePartChaptersRequest struct {
	Chapters []ChapterDTO     `json:"chapters"`
	Segments *PartSegmentsDTO `json:"segments,omitempty"`
}

type PartChaptersData struct {
	VideoUUID string           `json:"videoUuid"`
	PartID    int              `json:"partId"`
	Duration  float64          `json:"duration"`
	Chapters  []ChapterDTO     `json:"chapters"`
	Segments  *PartSegmentsDTO `json:"segments,omitempty"`
}

type HeatmapEventDTO struct {
	Bucket int    `json:"bucket"`
	Kind   string `json:"kind"`
}

type RecordHeatmapEventsRequest struct {
	Events []HeatmapEventDTO `json:"events"`
}

type HeatmapData struct {
	VideoUUID    string    `json:"videoUuid"`
	PartID       int       `json:"partId"`
	Curve        []float64 `json:"curve"`
	PeakBuckets  []int     `json:"peakBuckets"`
	TotalSamples int64     `json:"totalSamples"`
	UpdatedAt    string    `json:"updatedAt,omitempty"`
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

type CommercialDisclosureData struct {
	ContainsCommercialPromotion bool   `json:"containsCommercialPromotion"`
	DisclosureLabel             string `json:"disclosureLabel,omitempty"`
	BrandDealID                 string `json:"brandDealId,omitempty"`
	BrandName                   string `json:"brandName,omitempty"`
	Locked                      bool   `json:"locked"`
}

type VideoData struct {
	VideoUUID            string                    `json:"videoUuid"`
	VideoID              int64                     `json:"videoId,omitempty"`
	ShortCode            string                    `json:"shortCode,omitempty"`
	Status               string                    `json:"status"`
	RejectReason         string                    `json:"rejectReason,omitempty"`
	ScheduledPublishAt   string                    `json:"scheduledPublishAt,omitempty"`
	Visibility           string                    `json:"visibility,omitempty"`
	RequiredTierID       string                    `json:"requiredTierId,omitempty"`
	IsTrialPreview       bool                      `json:"isTrialPreview,omitempty"`
	CommercialDisclosure *CommercialDisclosureData `json:"commercialDisclosure,omitempty"`
	HasPassword          bool                      `json:"hasPassword,omitempty"`
	AgeRating          string             `json:"ageRating,omitempty"`
	YouthPoolApproved  bool               `json:"youthPoolApproved,omitempty"`
	CommentPolicy      *CommentPolicyDTO  `json:"commentPolicy,omitempty"`
	IPRegion           *IPRegionDTO       `json:"ipRegion,omitempty"`
	Format             string             `json:"format,omitempty"`
	AspectWidth        int                `json:"aspectWidth,omitempty"`
	AspectHeight       int                `json:"aspectHeight,omitempty"`
	ExpiresAt          string             `json:"expiresAt,omitempty"`
	StoryArchivedAt    string             `json:"storyArchivedAt,omitempty"`
	Collaborators      []CollaboratorData `json:"collaborators,omitempty"`
	Title              string             `json:"title"`
	Description        string             `json:"description,omitempty"`
	Cover              string             `json:"cover,omitempty"`
	Category           string             `json:"category,omitempty"`
	Partition          string             `json:"partition,omitempty"`
	SubPartition       string             `json:"subPartition,omitempty"`
	Copyright          string             `json:"copyright,omitempty"`
	OriginalAuthor     string             `json:"originalAuthor,omitempty"`
	OriginalLink       string             `json:"originalLink,omitempty"`
	Duration           float64            `json:"duration"`
	TagIDs             []int64            `json:"tagIds"`
	Parts              []VideoPartDTO     `json:"parts,omitempty"`
	Author             AuthorData         `json:"author"`
	WatchedCount       int64              `json:"watchedCount"`
	Votes              *VoteSummaryData   `json:"votes,omitempty"`
	IsFollowing        bool               `json:"isFollowing,omitempty"`
	IsBlocked          bool               `json:"isBlocked,omitempty"`
	UploadedAt         string             `json:"uploadedAt,omitempty"`
	UpdatedAt          string             `json:"updatedAt,omitempty"`
}

func buildCommercialDisclosure(v api.Video, deal *WorkDisclosure) *CommercialDisclosureData {
	authorLabel := strings.TrimSpace(v.DisclosureLabel)
	if deal != nil && (deal.ContainsCommercialPromotion || deal.Locked || strings.TrimSpace(deal.BrandDealID) != "") {
		label := strings.TrimSpace(deal.DisclosureLabel)
		if label == "" {
			label = authorLabel
		}
		return &CommercialDisclosureData{
			ContainsCommercialPromotion: deal.ContainsCommercialPromotion || deal.Locked || v.ContainsCommercialPromotion,
			DisclosureLabel:             label,
			BrandDealID:                 strings.TrimSpace(deal.BrandDealID),
			BrandName:                   strings.TrimSpace(deal.BrandName),
			Locked:                      deal.Locked,
		}
	}
	if v.ContainsCommercialPromotion || authorLabel != "" {
		return &CommercialDisclosureData{
			ContainsCommercialPromotion: v.ContainsCommercialPromotion,
			DisclosureLabel:             authorLabel,
			Locked:                      false,
		}
	}
	return nil
}

func formatMillis(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

func toChapterDTOs(chapters []api.Chapter) []ChapterDTO {
	if len(chapters) == 0 {
		return nil
	}
	out := make([]ChapterDTO, 0, len(chapters))
	for _, c := range chapters {
		out = append(out, ChapterDTO{
			Title:        c.Title,
			StartSeconds: c.StartSeconds,
			EndSeconds:   c.EndSeconds,
		})
	}
	return out
}

func toPartSegmentsDTO(seg *api.PartSegments) *PartSegmentsDTO {
	if seg == nil {
		return nil
	}
	return &PartSegmentsDTO{
		IntroStartSeconds: seg.IntroStartSeconds,
		IntroEndSeconds:   seg.IntroEndSeconds,
		OutroStartSeconds: seg.OutroStartSeconds,
		OutroEndSeconds:   seg.OutroEndSeconds,
	}
}

func toVideoData(v api.Video, author *ProfileCard) VideoData {
	parts := make([]VideoPartDTO, 0, len(v.Parts))
	for _, p := range v.Parts {
		parts = append(parts, VideoPartDTO{
			PartID:   p.PartID,
			Title:    p.Title,
			Link:     p.Link,
			Duration: p.Duration,
			Chapters: toChapterDTOs(p.Chapters),
			Segments: toPartSegmentsDTO(p.Segments),
		})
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
	var cp *CommentPolicyDTO
	if v.CommentPolicy.Mode != "" {
		cp = &CommentPolicyDTO{Mode: v.CommentPolicy.Mode, MinFollowDays: v.CommentPolicy.MinFollowDays}
	}
	var ipReg *IPRegionDTO
	if v.IPRegion != nil && (v.IPRegion.CountryCode != "" || v.IPRegion.RegionName != "") {
		ipReg = &IPRegionDTO{CountryCode: v.IPRegion.CountryCode, RegionName: v.IPRegion.RegionName}
	}
	var collabs []CollaboratorData
	if len(v.Collaborators) > 0 {
		collabs = make([]CollaboratorData, 0, len(v.Collaborators))
		for _, c := range v.Collaborators {
			collabs = append(collabs, CollaboratorData{
				UID:         c.UID,
				Role:        c.Role,
				Status:      c.Status,
				InvitedAt:   formatMillis(c.InvitedAt),
				RespondedAt: formatMillis(c.RespondedAt),
			})
		}
	}
	partition := v.Partition
	if partition == "" {
		partition = v.Category
	}
	return VideoData{
		VideoUUID:            v.VideoUUID,
		VideoID:              v.VideoID,
		ShortCode:            v.ShortCode,
		Status:               v.Status,
		RejectReason:         v.RejectReason,
		ScheduledPublishAt:   formatMillis(v.ScheduledPublishAt),
		Visibility:           v.Visibility,
		RequiredTierID:       v.RequiredTierID,
		IsTrialPreview:       v.IsTrialPreview,
		CommercialDisclosure: buildCommercialDisclosure(v, nil),
		HasPassword:          v.HasPassword,
		AgeRating:          v.AgeRating,
		YouthPoolApproved:  v.YouthPoolApproved,
		CommentPolicy:      cp,
		IPRegion:           ipReg,
		Format:             v.Format,
		AspectWidth:        v.AspectWidth,
		AspectHeight:       v.AspectHeight,
		ExpiresAt:          formatMillis(v.ExpiresAt),
		StoryArchivedAt:    formatMillis(v.StoryArchivedAt),
		Collaborators:      collabs,
		Title:              v.Title,
		Description:        v.Description,
		Cover:              v.Cover,
		Category:           v.Category,
		Partition:          partition,
		SubPartition:       v.SubPartition,
		Copyright:          v.Copyright,
		OriginalAuthor:     v.OriginalAuthor,
		OriginalLink:       v.OriginalLink,
		Duration:           v.Duration,
		TagIDs:             tagIDs,
		Parts:              parts,
		Author:             ad,
		WatchedCount:       v.WatchedCount,
		UploadedAt:         formatMillis(v.UploadedAt),
		UpdatedAt:          formatMillis(v.UpdatedAt),
	}
}
