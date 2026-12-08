package httpapi

import (
	"slices"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/visualworks/api"
)

// UploadSessionRequest requests a direct upload grant for a visual work image.
type UploadSessionRequest struct {
	Purpose       string `json:"purpose"`
	ContentType   string `json:"contentType"`
	FileSizeBytes int64  `json:"fileSizeBytes,omitempty"`
}

// UploadSessionDTO is returned by POST /api/v1/visual-works/upload-sessions.
type UploadSessionDTO struct {
	AssetKey  string            `json:"assetKey"`
	Purpose   string            `json:"purpose"`
	UploadURL string            `json:"uploadUrl"`
	Method    string            `json:"method"`
	Headers   map[string]string `json:"headers,omitempty"`
	ExpiresAt string            `json:"expiresAt"`
	MaxBytes  int64             `json:"maxBytes"`
}

// WorkPageInput specifies one ordered page during work creation or update.
type WorkPageInput struct {
	PageID   string `json:"pageId,omitempty"`
	AssetKey string `json:"assetKey"`
	Caption  string `json:"caption,omitempty"`
	Width    int    `json:"width,omitempty"`
	Height   int    `json:"height,omitempty"`
}

// CommercialDisclosureInput carries mandatory commercial promotion metadata.
type CommercialDisclosureInput struct {
	ContainsCommercialPromotion bool   `json:"containsCommercialPromotion"`
	DisclosureLabel             string `json:"disclosureLabel,omitempty"`
	BrandDealID                 string `json:"brandDealId,omitempty"`
	BrandName                   string `json:"brandName,omitempty"`
}

// CommentPolicyInput configures commenting rules on a visual work.
type CommentPolicyInput struct {
	Mode          string `json:"mode"`
	MinFollowDays int    `json:"minFollowDays,omitempty"`
}

// CreateWorkRequest is the JSON payload for POST /api/v1/visual-works.
type CreateWorkRequest struct {
	Kind                 string                     `json:"kind"`
	Title                string                     `json:"title"`
	Description          string                     `json:"description,omitempty"`
	CoverKey             string                     `json:"coverKey,omitempty"`
	SeriesID             string                     `json:"seriesId,omitempty"`
	VolumeNumber         int                        `json:"volumeNumber,omitempty"`
	ChapterNumber        float64                    `json:"chapterNumber,omitempty"`
	ReadingDirection     string                     `json:"readingDirection,omitempty"`
	Pages                []WorkPageInput            `json:"pages"`
	TagIDs               []int64                    `json:"tagIds,omitempty"`
	Topics               []string                   `json:"topics,omitempty"`
	SensitivityRating    string                     `json:"sensitivityRating,omitempty"`
	SpoilerReason        string                     `json:"spoilerReason,omitempty"`
	AIGCDeclaration      string                     `json:"aigcDeclaration,omitempty"`
	AIGCModelNote        string                     `json:"aigcModelNote,omitempty"`
	Visibility           string                     `json:"visibility,omitempty"`
	RequiredTierID       string                     `json:"requiredTierId,omitempty"`
	DownloadPolicy       string                     `json:"downloadPolicy,omitempty"`
	ScrubOriginalExif    *bool                      `json:"scrubOriginalExif,omitempty"`
	CommercialDisclosure *CommercialDisclosureInput `json:"commercialDisclosure,omitempty"`
	CommentPolicy        *CommentPolicyInput        `json:"commentPolicy,omitempty"`
	AgeRating            string                     `json:"ageRating,omitempty"`
}

// UpdateWorkRequest is the partial update JSON payload for PATCH /api/v1/visual-works/{workId}.
type UpdateWorkRequest struct {
	Title                *string                                       `json:"title,omitempty"`
	Description          *string                                       `json:"description,omitempty"`
	CoverKey             *string                                       `json:"coverKey,omitempty"`
	SeriesID             *string                                       `json:"seriesId,omitempty"`
	VolumeNumber         *int                                          `json:"volumeNumber,omitempty"`
	ChapterNumber        *float64                                      `json:"chapterNumber,omitempty"`
	ReadingDirection     *string                                       `json:"readingDirection,omitempty"`
	Pages                *[]WorkPageInput                              `json:"pages,omitempty"`
	TagIDs               *[]int64                                      `json:"tagIds,omitempty"`
	Topics               *[]string                                     `json:"topics,omitempty"`
	SensitivityRating    *string                                       `json:"sensitivityRating,omitempty"`
	SpoilerReason        *string                                       `json:"spoilerReason,omitempty"`
	AIGCDeclaration      *string                                       `json:"aigcDeclaration,omitempty"`
	AIGCModelNote        *string                                       `json:"aigcModelNote,omitempty"`
	Visibility           *string                                       `json:"visibility,omitempty"`
	RequiredTierID       *string                                       `json:"requiredTierId,omitempty"`
	DownloadPolicy       *string                                       `json:"downloadPolicy,omitempty"`
	ScrubOriginalExif    *bool                                         `json:"scrubOriginalExif,omitempty"`
	CommercialDisclosure transport.Optional[CommercialDisclosureInput] `json:"commercialDisclosure,omitempty"`
	CommentPolicy        *CommentPolicyInput                           `json:"commentPolicy,omitempty"`
}

// CreateSeriesRequest is the JSON payload for POST /api/v1/manga-series.
type CreateSeriesRequest struct {
	Title             string  `json:"title"`
	Summary           string  `json:"summary,omitempty"`
	CoverKey          string  `json:"coverKey,omitempty"`
	ReadingDirection  string  `json:"readingDirection,omitempty"`
	Status            string  `json:"status,omitempty"`
	SensitivityRating string  `json:"sensitivityRating,omitempty"`
	AIGCDeclaration   string  `json:"aigcDeclaration,omitempty"`
	TagIDs            []int64 `json:"tagIds,omitempty"`
}

// UpdateSeriesRequest is the partial update payload for PATCH /api/v1/manga-series/{seriesId}.
type UpdateSeriesRequest struct {
	Title             *string  `json:"title,omitempty"`
	Summary           *string  `json:"summary,omitempty"`
	CoverKey          *string  `json:"coverKey,omitempty"`
	ReadingDirection  *string  `json:"readingDirection,omitempty"`
	Status            *string  `json:"status,omitempty"`
	SensitivityRating *string  `json:"sensitivityRating,omitempty"`
	AIGCDeclaration   *string  `json:"aigcDeclaration,omitempty"`
	TagIDs            *[]int64 `json:"tagIds,omitempty"`
}

// AdminApproveRequest optionally overrides compliance metadata when approving a work.
type AdminApproveRequest struct {
	AgeRating         *string `json:"ageRating,omitempty"`
	YouthPoolApproved *bool   `json:"youthPoolApproved,omitempty"`
}

// AdminRejectRequest provides the moderation rejection reason.
type AdminRejectRequest struct {
	Reason string `json:"reason"`
}

// AuthorSummaryDTO presents basic author identity hydrated from profiles.cards@1.
type AuthorSummaryDTO struct {
	UID      int64  `json:"uid"`
	Username string `json:"username,omitempty"`
	Nickname string `json:"nickname,omitempty"`
	Avatar   string `json:"avatar,omitempty"`
}

// TagSummaryDTO presents localized tag metadata hydrated from tags.resolve@1.
type TagSummaryDTO struct {
	TagID          int64  `json:"tagId"`
	CanonicalTagID int64  `json:"canonicalTagId"`
	DisplayName    string `json:"displayName"`
	DefaultLocale  string `json:"defaultLocale,omitempty"`
}

// ImageVariantDTO represents one derived image variant.
type ImageVariantDTO struct {
	Preset string `json:"preset"`
	Format string `json:"format"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Key    string `json:"key"`
	Bytes  int64  `json:"bytes"`
}

// EXIFDTO exposes structured EXIF camera/exposure fields without raw GPS coordinates.
type EXIFDTO struct {
	CameraMake   string `json:"cameraMake,omitempty"`
	CameraModel  string `json:"cameraModel,omitempty"`
	LensModel    string `json:"lensModel,omitempty"`
	FocalLength  string `json:"focalLength,omitempty"`
	Aperture     string `json:"aperture,omitempty"`
	ExposureTime string `json:"exposureTime,omitempty"`
	ISO          int    `json:"iso,omitempty"`
	TakenAt      string `json:"takenAt,omitempty"`
	Orientation  int    `json:"orientation,omitempty"`
	ColorSpace   string `json:"colorSpace,omitempty"`
	HasGPS       bool   `json:"hasGps"`
	GPSScrubbed  bool   `json:"gpsScrubbed"`
}

// WorkPageDTO represents one page within a visual work response.
type WorkPageDTO struct {
	PageID           string            `json:"pageId"`
	PageOrder        int               `json:"pageOrder"`
	AssetKey         string            `json:"assetKey"`
	ScrubbedKey      string            `json:"scrubbedKey,omitempty"`
	EXIFScrubbed     bool              `json:"exifScrubbed"`
	Caption          string            `json:"caption,omitempty"`
	Width            int               `json:"width,omitempty"`
	Height           int               `json:"height,omitempty"`
	BlurHash         string            `json:"blurHash,omitempty"`
	Variants         []ImageVariantDTO `json:"variants"`
	EXIF             *EXIFDTO          `json:"exif,omitempty"`
	DominantColors   []string          `json:"dominantColors"`
	PrimaryColorHex  string            `json:"primaryColorHex,omitempty"`
	ProcessingStatus string            `json:"processingStatus,omitempty"`
}

// CommercialDisclosureDTO exposes commercial promotion disclosure metadata.
type CommercialDisclosureDTO struct {
	ContainsCommercialPromotion bool   `json:"containsCommercialPromotion"`
	DisclosureLabel             string `json:"disclosureLabel,omitempty"`
	BrandDealID                 string `json:"brandDealId,omitempty"`
	BrandName                   string `json:"brandName,omitempty"`
	Locked                      bool   `json:"locked"`
}

// CommentPolicyDTO represents comment policy on a visual work.
type CommentPolicyDTO struct {
	Mode          string `json:"mode"`
	MinFollowDays int    `json:"minFollowDays,omitempty"`
}

// IPRegionDTO exposes coarse geographic publish attribution.
type IPRegionDTO struct {
	CountryCode string `json:"countryCode,omitempty"`
	RegionName  string `json:"regionName,omitempty"`
}

// VisualWorkDTO is the wire representation of an illustration, manga chapter, or photo portfolio.
type VisualWorkDTO struct {
	WorkID               string                   `json:"workId"`
	AuthorUID            int64                    `json:"authorUid"`
	Author               *AuthorSummaryDTO        `json:"author,omitempty"`
	Kind                 string                   `json:"kind"`
	Title                string                   `json:"title"`
	Description          string                   `json:"description,omitempty"`
	CoverKey             string                   `json:"coverKey,omitempty"`
	SeriesID             string                   `json:"seriesId,omitempty"`
	VolumeNumber         int                      `json:"volumeNumber,omitempty"`
	ChapterNumber        float64                  `json:"chapterNumber,omitempty"`
	ReadingDirection     string                   `json:"readingDirection,omitempty"`
	Pages                []WorkPageDTO            `json:"pages"`
	PageCount            int                      `json:"pageCount"`
	DominantColors       []string                 `json:"dominantColors"`
	PrimaryColorHex      string                   `json:"primaryColorHex,omitempty"`
	TagIDs               []int64                  `json:"tagIds"`
	Tags                 []TagSummaryDTO          `json:"tags"`
	Topics               []string                 `json:"topics"`
	SensitivityRating    string                   `json:"sensitivityRating"`
	SpoilerReason        string                   `json:"spoilerReason,omitempty"`
	AIGCDeclaration      string                   `json:"aigcDeclaration"`
	AIGCModelNote        string                   `json:"aigcModelNote,omitempty"`
	Visibility           string                   `json:"visibility"`
	RequiredTierID       string                   `json:"requiredTierId,omitempty"`
	DownloadPolicy       string                   `json:"downloadPolicy"`
	ScrubOriginalExif    bool                     `json:"scrubOriginalExif"`
	CommercialDisclosure *CommercialDisclosureDTO `json:"commercialDisclosure,omitempty"`
	CommentPolicy        CommentPolicyDTO         `json:"commentPolicy"`
	Status               string                   `json:"status"`
	RejectReason         string                   `json:"rejectReason,omitempty"`
	AgeRating            string                   `json:"ageRating"`
	YouthPoolApproved    bool                     `json:"youthPoolApproved"`
	IPRegion             *IPRegionDTO             `json:"ipRegion,omitempty"`
	ViewCount            int64                    `json:"viewCount"`
	LikeCount            int64                    `json:"likeCount"`
	CommentCount         int64                    `json:"commentCount"`
	CreatedAt            string                   `json:"createdAt"`
	UpdatedAt            string                   `json:"updatedAt"`
}

// MangaSeriesDTO is the wire representation of a serialized manga series.
type MangaSeriesDTO struct {
	SeriesID          string            `json:"seriesId"`
	AuthorUID         int64             `json:"authorUid"`
	Author            *AuthorSummaryDTO `json:"author,omitempty"`
	Title             string            `json:"title"`
	Summary           string            `json:"summary,omitempty"`
	CoverKey          string            `json:"coverKey,omitempty"`
	ReadingDirection  string            `json:"readingDirection"`
	Status            string            `json:"status"`
	SensitivityRating string            `json:"sensitivityRating"`
	AIGCDeclaration   string            `json:"aigcDeclaration"`
	TagIDs            []int64           `json:"tagIds"`
	Tags              []TagSummaryDTO   `json:"tags"`
	ChapterCount      int64             `json:"chapterCount"`
	CreatedAt         string            `json:"createdAt"`
	UpdatedAt         string            `json:"updatedAt"`
}

// ChapterRefDTO is a compact chapter summary for directory and navigation responses.
type ChapterRefDTO struct {
	WorkID            string  `json:"workId"`
	Title             string  `json:"title"`
	CoverKey          string  `json:"coverKey,omitempty"`
	VolumeNumber      int     `json:"volumeNumber"`
	ChapterNumber     float64 `json:"chapterNumber"`
	PageCount         int     `json:"pageCount"`
	ReadingDirection  string  `json:"readingDirection,omitempty"`
	SensitivityRating string  `json:"sensitivityRating"`
	Visibility        string  `json:"visibility"`
	CreatedAt         string  `json:"createdAt"`
}

// SeriesDirectoryDTO is returned by GET /api/v1/manga-series/{seriesId}/directory.
type SeriesDirectoryDTO struct {
	Series        MangaSeriesDTO  `json:"series"`
	Chapters      []ChapterRefDTO `json:"chapters"`
	TotalChapters int64           `json:"totalChapters"`
}

// NavigationDTO is returned by GET /api/v1/visual-works/{workId}/navigation.
type NavigationDTO struct {
	Series          *MangaSeriesDTO `json:"series,omitempty"`
	CurrentChapter  ChapterRefDTO   `json:"currentChapter"`
	PreviousChapter *ChapterRefDTO  `json:"previousChapter,omitempty"`
	NextChapter     *ChapterRefDTO  `json:"nextChapter,omitempty"`
	TotalChapters   int64           `json:"totalChapters"`
}

// OriginalDownloadDTO is returned by POST /api/v1/visual-works/{workId}/pages/{pageId}/original-download.
type OriginalDownloadDTO struct {
	DownloadURL     string            `json:"downloadUrl"`
	Method          string            `json:"method"`
	Headers         map[string]string `json:"headers,omitempty"`
	ExpiresAt       string            `json:"expiresAt"`
	Filename        string            `json:"filename"`
	EXIFScrubbed    bool              `json:"exifScrubbed"`
	EffectivePolicy string            `json:"effectivePolicy"`
}

func formatTimestamp(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

func toChapterRefDTO(c api.ChapterRef) ChapterRefDTO {
	return ChapterRefDTO{
		WorkID:            c.WorkID,
		Title:             c.Title,
		CoverKey:          c.CoverKey,
		VolumeNumber:      c.VolumeNumber,
		ChapterNumber:     c.ChapterNumber,
		PageCount:         c.PageCount,
		ReadingDirection:  c.ReadingDirection,
		SensitivityRating: c.SensitivityRating,
		Visibility:        c.Visibility,
		CreatedAt:         formatTimestamp(c.CreatedAt),
	}
}

func toSeriesDTO(s api.MangaSeries, authors map[string]ProfileCard, tags map[int64]ResolvedTagCard) MangaSeriesDTO {
	var author *AuthorSummaryDTO
	if card, ok := authors[s.AuthorAccountID]; ok {
		author = &AuthorSummaryDTO{
			UID:      card.UID,
			Username: card.Username,
			Nickname: card.Nickname,
			Avatar:   card.Avatar,
		}
	}
	tagIDs := slices.Clone(s.TagIDs)
	if tagIDs == nil {
		tagIDs = []int64{}
	}
	tagDTOs := make([]TagSummaryDTO, 0, len(tagIDs))
	for _, tid := range tagIDs {
		if card, ok := tags[tid]; ok {
			tagDTOs = append(tagDTOs, TagSummaryDTO{
				TagID:          card.TagID,
				CanonicalTagID: card.CanonicalTagID,
				DisplayName:    card.DisplayName,
				DefaultLocale:  card.DefaultLocale,
			})
		}
	}
	return MangaSeriesDTO{
		SeriesID:          s.SeriesID,
		AuthorUID:         s.AuthorUID,
		Author:            author,
		Title:             s.Title,
		Summary:           s.Summary,
		CoverKey:          s.CoverKey,
		ReadingDirection:  s.ReadingDirection,
		Status:            s.Status,
		SensitivityRating: s.SensitivityRating,
		AIGCDeclaration:   s.AIGCDeclaration,
		TagIDs:            tagIDs,
		Tags:              tagDTOs,
		ChapterCount:      s.ChapterCount,
		CreatedAt:         formatTimestamp(s.CreatedAt),
		UpdatedAt:         formatTimestamp(s.UpdatedAt),
	}
}

func toWorkDTO(w api.VisualWork, authors map[string]ProfileCard, tags map[int64]ResolvedTagCard) VisualWorkDTO {
	var author *AuthorSummaryDTO
	if card, ok := authors[w.AuthorAccountID]; ok {
		author = &AuthorSummaryDTO{
			UID:      card.UID,
			Username: card.Username,
			Nickname: card.Nickname,
			Avatar:   card.Avatar,
		}
	}
	pages := make([]WorkPageDTO, 0, len(w.Pages))
	for _, p := range w.Pages {
		variants := make([]ImageVariantDTO, 0, len(p.Variants))
		for _, v := range p.Variants {
			variants = append(variants, ImageVariantDTO{
				Preset: v.Preset,
				Format: v.Format,
				Width:  v.Width,
				Height: v.Height,
				Key:    v.Key,
				Bytes:  v.Bytes,
			})
		}
		var exif *EXIFDTO
		if p.EXIF != nil {
			exif = &EXIFDTO{
				CameraMake:   p.EXIF.CameraMake,
				CameraModel:  p.EXIF.CameraModel,
				LensModel:    p.EXIF.LensModel,
				FocalLength:  p.EXIF.FocalLength,
				Aperture:     p.EXIF.Aperture,
				ExposureTime: p.EXIF.ExposureTime,
				ISO:          p.EXIF.ISO,
				TakenAt:      formatTimestamp(p.EXIF.TakenAt),
				Orientation:  p.EXIF.Orientation,
				ColorSpace:   p.EXIF.ColorSpace,
				HasGPS:       p.EXIF.HasGPS,
				GPSScrubbed:  p.EXIF.GPSScrubbed,
			}
		}
		pColors := slices.Clone(p.DominantColors)
		if pColors == nil {
			pColors = []string{}
		}
		pages = append(pages, WorkPageDTO{
			PageID:           p.PageID,
			PageOrder:        p.PageOrder,
			AssetKey:         p.AssetKey,
			ScrubbedKey:      p.ScrubbedKey,
			EXIFScrubbed:     p.EXIFScrubbed,
			Caption:          p.Caption,
			Width:            p.Width,
			Height:           p.Height,
			BlurHash:         p.BlurHash,
			Variants:         variants,
			EXIF:             exif,
			DominantColors:   pColors,
			PrimaryColorHex:  p.PrimaryColorHex,
			ProcessingStatus: p.ProcessingStatus,
		})
	}
	wColors := slices.Clone(w.DominantColors)
	if wColors == nil {
		wColors = []string{}
	}
	tagIDs := slices.Clone(w.TagIDs)
	if tagIDs == nil {
		tagIDs = []int64{}
	}
	tagDTOs := make([]TagSummaryDTO, 0, len(tagIDs))
	for _, tid := range tagIDs {
		if card, ok := tags[tid]; ok {
			tagDTOs = append(tagDTOs, TagSummaryDTO{
				TagID:          card.TagID,
				CanonicalTagID: card.CanonicalTagID,
				DisplayName:    card.DisplayName,
				DefaultLocale:  card.DefaultLocale,
			})
		}
	}
	topics := slices.Clone(w.Topics)
	if topics == nil {
		topics = []string{}
	}
	var cd *CommercialDisclosureDTO
	if w.CommercialDisclosure != nil {
		cd = &CommercialDisclosureDTO{
			ContainsCommercialPromotion: w.CommercialDisclosure.ContainsCommercialPromotion,
			DisclosureLabel:             w.CommercialDisclosure.DisclosureLabel,
			BrandDealID:                 w.CommercialDisclosure.BrandDealID,
			BrandName:                   w.CommercialDisclosure.BrandName,
			Locked:                      w.CommercialDisclosure.Locked,
		}
	}
	var ip *IPRegionDTO
	if w.IPRegion != nil {
		ip = &IPRegionDTO{
			CountryCode: w.IPRegion.CountryCode,
			RegionName:  w.IPRegion.RegionName,
		}
	}
	return VisualWorkDTO{
		WorkID:               w.WorkID,
		AuthorUID:            w.AuthorUID,
		Author:               author,
		Kind:                 w.Kind,
		Title:                w.Title,
		Description:          w.Description,
		CoverKey:             w.CoverKey,
		SeriesID:             w.SeriesID,
		VolumeNumber:         w.VolumeNumber,
		ChapterNumber:        w.ChapterNumber,
		ReadingDirection:     w.ReadingDirection,
		Pages:                pages,
		PageCount:            len(pages),
		DominantColors:       wColors,
		PrimaryColorHex:      w.PrimaryColorHex,
		TagIDs:               tagIDs,
		Tags:                 tagDTOs,
		Topics:               topics,
		SensitivityRating:    w.SensitivityRating,
		SpoilerReason:        w.SpoilerReason,
		AIGCDeclaration:      w.AIGCDeclaration,
		AIGCModelNote:        w.AIGCModelNote,
		Visibility:           w.Visibility,
		RequiredTierID:       w.RequiredTierID,
		DownloadPolicy:       w.DownloadPolicy,
		ScrubOriginalExif:    w.ScrubOriginalExif,
		CommercialDisclosure: cd,
		CommentPolicy: CommentPolicyDTO{
			Mode:          w.CommentPolicy.Mode,
			MinFollowDays: w.CommentPolicy.MinFollowDays,
		},
		Status:            w.Status,
		RejectReason:      w.RejectReason,
		AgeRating:         w.AgeRating,
		YouthPoolApproved: w.YouthPoolApproved,
		IPRegion:          ip,
		ViewCount:         w.ViewCount,
		LikeCount:         w.LikeCount,
		CommentCount:      w.CommentCount,
		CreatedAt:         formatTimestamp(w.CreatedAt),
		UpdatedAt:         formatTimestamp(w.UpdatedAt),
	}
}
