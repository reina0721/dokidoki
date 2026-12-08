package store

import (
	"slices"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/visualworks/api"
)

type exifDoc struct {
	CameraMake   string `store:"cameraMake,omitempty"`
	CameraModel  string `store:"cameraModel,omitempty"`
	LensModel    string `store:"lensModel,omitempty"`
	FocalLength  string `store:"focalLength,omitempty"`
	Aperture     string `store:"aperture,omitempty"`
	ExposureTime string `store:"exposureTime,omitempty"`
	ISO          int    `store:"iso,omitempty"`
	TakenAt      int64  `store:"takenAt,omitempty"`
	Orientation  int    `store:"orientation,omitempty"`
	ColorSpace   string `store:"colorSpace,omitempty"`
	HasGPS       bool   `store:"hasGps,omitempty"`
	GPSScrubbed  bool   `store:"gpsScrubbed,omitempty"`
}

type imageVariantDoc struct {
	Preset string `store:"preset"`
	Format string `store:"format"`
	Width  int    `store:"width"`
	Height int    `store:"height"`
	Key    string `store:"key"`
	Bytes  int64  `store:"bytes"`
}

type workPageDoc struct {
	PageID           string            `store:"pageId"`
	PageOrder        int               `store:"pageOrder"`
	AssetKey         string            `store:"assetKey"`
	ScrubbedKey      string            `store:"scrubbedKey,omitempty"`
	EXIFScrubbed     bool              `store:"exifScrubbed,omitempty"`
	Caption          string            `store:"caption,omitempty"`
	Width            int               `store:"width,omitempty"`
	Height           int               `store:"height,omitempty"`
	BlurHash         string            `store:"blurHash,omitempty"`
	Variants         []imageVariantDoc `store:"variants,omitempty"`
	EXIF             *exifDoc          `store:"exif,omitempty"`
	DominantColors   []string          `store:"dominantColors,omitempty"`
	PrimaryColorHex  string            `store:"primaryColorHex,omitempty"`
	ProcessingStatus string            `store:"processingStatus,omitempty"`
}

type commercialDisclosureDoc struct {
	ContainsCommercialPromotion bool   `store:"containsCommercialPromotion"`
	DisclosureLabel             string `store:"disclosureLabel,omitempty"`
	BrandDealID                 string `store:"brandDealId,omitempty"`
	BrandName                   string `store:"brandName,omitempty"`
	Locked                      bool   `store:"locked,omitempty"`
}

type commentPolicyDoc struct {
	Mode          string `store:"mode"`
	MinFollowDays int    `store:"minFollowDays,omitempty"`
}

type ipRegionDoc struct {
	CountryCode string `store:"countryCode,omitempty"`
	RegionName  string `store:"regionName,omitempty"`
}

type visualWorkDoc struct {
	WorkID               string                   `store:"workId"`
	AuthorAccountID      string                   `store:"authorAccountId"`
	AuthorUID            int64                    `store:"authorUid"`
	Kind                 string                   `store:"kind"`
	Title                string                   `store:"title"`
	Description          string                   `store:"description,omitempty"`
	CoverKey             string                   `store:"coverKey,omitempty"`
	SeriesID             string                   `store:"seriesId,omitempty"`
	VolumeNumber         int                      `store:"volumeNumber,omitempty"`
	ChapterNumber        float64                  `store:"chapterNumber,omitempty"`
	ReadingDirection     string                   `store:"readingDirection,omitempty"`
	Pages                []workPageDoc            `store:"pages"`
	PageCount            int                      `store:"pageCount"`
	DominantColors       []string                 `store:"dominantColors,omitempty"`
	PrimaryColorHex      string                   `store:"primaryColorHex,omitempty"`
	TagIDs               []int64                  `store:"tagIds,omitempty"`
	Topics               []string                 `store:"topics,omitempty"`
	SensitivityRating    string                   `store:"sensitivityRating"`
	SpoilerReason        string                   `store:"spoilerReason,omitempty"`
	AIGCDeclaration      string                   `store:"aigcDeclaration"`
	AIGCModelNote        string                   `store:"aigcModelNote,omitempty"`
	Visibility           string                   `store:"visibility"`
	RequiredTierID       string                   `store:"requiredTierId,omitempty"`
	DownloadPolicy       string                   `store:"downloadPolicy"`
	ScrubOriginalExif    bool                     `store:"scrubOriginalExif,omitempty"`
	CommercialDisclosure *commercialDisclosureDoc `store:"commercialDisclosure,omitempty"`
	CommentPolicy        commentPolicyDoc         `store:"commentPolicy"`
	Status               string                   `store:"status"`
	RejectReason         string                   `store:"rejectReason,omitempty"`
	AgeRating            string                   `store:"ageRating"`
	YouthPoolApproved    bool                     `store:"youthPoolApproved"`
	IPRegion             *ipRegionDoc             `store:"ipRegion,omitempty"`
	ViewCount            int64                    `store:"viewCount"`
	LikeCount            int64                    `store:"likeCount"`
	CommentCount         int64                    `store:"commentCount"`
	CreatedAt            int64                    `store:"createdAt"`
	UpdatedAt            int64                    `store:"updatedAt"`
	DeletedAt            *int64                   `store:"deletedAt,omitempty"`
}

type mangaSeriesDoc struct {
	SeriesID          string  `store:"seriesId"`
	AuthorAccountID   string  `store:"authorAccountId"`
	AuthorUID         int64   `store:"authorUid"`
	Title             string  `store:"title"`
	Summary           string  `store:"summary,omitempty"`
	CoverKey          string  `store:"coverKey,omitempty"`
	ReadingDirection  string  `store:"readingDirection"`
	Status            string  `store:"status"`
	SensitivityRating string  `store:"sensitivityRating"`
	AIGCDeclaration   string  `store:"aigcDeclaration"`
	TagIDs            []int64 `store:"tagIds,omitempty"`
	ChapterCount      int64   `store:"chapterCount"`
	CreatedAt         int64   `store:"createdAt"`
	UpdatedAt         int64   `store:"updatedAt"`
}

func normalizeColors(raw []string) ([]string, string) {
	if len(raw) == 0 {
		return nil, ""
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, c := range raw {
		norm, ok := api.NormalizeColorHex(c)
		if !ok {
			continue
		}
		if _, dup := seen[norm]; dup {
			continue
		}
		seen[norm] = struct{}{}
		out = append(out, norm)
	}
	if len(out) == 0 {
		return nil, ""
	}
	return out, out[0]
}

func aggregateWorkColors(pages []workPageDoc) ([]string, string) {
	seen := make(map[string]struct{})
	var colors []string
	for _, p := range pages {
		for _, c := range p.DominantColors {
			norm, ok := api.NormalizeColorHex(c)
			if !ok {
				continue
			}
			if _, dup := seen[norm]; dup {
				continue
			}
			seen[norm] = struct{}{}
			colors = append(colors, norm)
			if len(colors) >= 24 {
				break
			}
		}
		if len(colors) >= 24 {
			break
		}
	}
	primary := ""
	if len(pages) > 0 && pages[0].PrimaryColorHex != "" {
		primary = pages[0].PrimaryColorHex
	} else if len(colors) > 0 {
		primary = colors[0]
	}
	return colors, primary
}

func toWorkPageDocs(pages []api.WorkPage) []workPageDoc {
	out := make([]workPageDoc, 0, len(pages))
	for i, p := range pages {
		colors, primary := normalizeColors(p.DominantColors)
		if primary == "" && p.PrimaryColorHex != "" {
			if norm, ok := api.NormalizeColorHex(p.PrimaryColorHex); ok {
				primary = norm
				colors = append([]string{norm}, colors...)
			}
		}
		var variants []imageVariantDoc
		if len(p.Variants) > 0 {
			variants = make([]imageVariantDoc, 0, len(p.Variants))
			for _, v := range p.Variants {
				variants = append(variants, imageVariantDoc{
					Preset: v.Preset,
					Format: v.Format,
					Width:  v.Width,
					Height: v.Height,
					Key:    v.Key,
					Bytes:  v.Bytes,
				})
			}
		}
		var exif *exifDoc
		if p.EXIF != nil {
			exif = &exifDoc{
				CameraMake:   p.EXIF.CameraMake,
				CameraModel:  p.EXIF.CameraModel,
				LensModel:    p.EXIF.LensModel,
				FocalLength:  p.EXIF.FocalLength,
				Aperture:     p.EXIF.Aperture,
				ExposureTime: p.EXIF.ExposureTime,
				ISO:          p.EXIF.ISO,
				TakenAt:      p.EXIF.TakenAt,
				Orientation:  p.EXIF.Orientation,
				ColorSpace:   p.EXIF.ColorSpace,
				HasGPS:       p.EXIF.HasGPS,
				GPSScrubbed:  p.EXIF.GPSScrubbed,
			}
		}
		order := p.PageOrder
		if order <= 0 {
			order = i + 1
		}
		out = append(out, workPageDoc{
			PageID:           p.PageID,
			PageOrder:        order,
			AssetKey:         p.AssetKey,
			ScrubbedKey:      p.ScrubbedKey,
			EXIFScrubbed:     p.EXIFScrubbed,
			Caption:          p.Caption,
			Width:            p.Width,
			Height:           p.Height,
			BlurHash:         p.BlurHash,
			Variants:         variants,
			EXIF:             exif,
			DominantColors:   colors,
			PrimaryColorHex:  primary,
			ProcessingStatus: p.ProcessingStatus,
		})
	}
	return out
}

func toAPIWork(d visualWorkDoc) api.VisualWork {
	pages := make([]api.WorkPage, 0, len(d.Pages))
	for _, p := range d.Pages {
		variants := make([]api.ImageVariant, 0, len(p.Variants))
		for _, v := range p.Variants {
			variants = append(variants, api.ImageVariant{
				Preset: v.Preset,
				Format: v.Format,
				Width:  v.Width,
				Height: v.Height,
				Key:    v.Key,
				Bytes:  v.Bytes,
			})
		}
		var exif *api.EXIFData
		if p.EXIF != nil {
			exif = &api.EXIFData{
				CameraMake:   p.EXIF.CameraMake,
				CameraModel:  p.EXIF.CameraModel,
				LensModel:    p.EXIF.LensModel,
				FocalLength:  p.EXIF.FocalLength,
				Aperture:     p.EXIF.Aperture,
				ExposureTime: p.EXIF.ExposureTime,
				ISO:          p.EXIF.ISO,
				TakenAt:      p.EXIF.TakenAt,
				Orientation:  p.EXIF.Orientation,
				ColorSpace:   p.EXIF.ColorSpace,
				HasGPS:       p.EXIF.HasGPS,
				GPSScrubbed:  p.EXIF.GPSScrubbed,
			}
		}
		colors := slices.Clone(p.DominantColors)
		if colors == nil {
			colors = []string{}
		}
		pages = append(pages, api.WorkPage{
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
			DominantColors:   colors,
			PrimaryColorHex:  p.PrimaryColorHex,
			ProcessingStatus: p.ProcessingStatus,
		})
	}
	workColors := slices.Clone(d.DominantColors)
	if workColors == nil {
		workColors = []string{}
	}
	tagIDs := slices.Clone(d.TagIDs)
	if tagIDs == nil {
		tagIDs = []int64{}
	}
	topics := slices.Clone(d.Topics)
	if topics == nil {
		topics = []string{}
	}
	var cd *api.CommercialDisclosure
	if d.CommercialDisclosure != nil {
		cd = &api.CommercialDisclosure{
			ContainsCommercialPromotion: d.CommercialDisclosure.ContainsCommercialPromotion,
			DisclosureLabel:             d.CommercialDisclosure.DisclosureLabel,
			BrandDealID:                 d.CommercialDisclosure.BrandDealID,
			BrandName:                   d.CommercialDisclosure.BrandName,
			Locked:                      d.CommercialDisclosure.Locked,
		}
	}
	var ip *api.IPRegion
	if d.IPRegion != nil {
		ip = &api.IPRegion{
			CountryCode: d.IPRegion.CountryCode,
			RegionName:  d.IPRegion.RegionName,
		}
	}
	commentMode := d.CommentPolicy.Mode
	if commentMode == "" {
		commentMode = api.CommentPolicyOpen
	}
	downloadPolicy := d.DownloadPolicy
	if downloadPolicy == "" {
		downloadPolicy = api.DownloadPolicyInheritProfile
	}
	sensitivity := d.SensitivityRating
	if sensitivity == "" {
		sensitivity = api.SensitivityAllAges
	}
	aigc := d.AIGCDeclaration
	if aigc == "" {
		aigc = api.AIGCNone
	}
	ageRating := d.AgeRating
	if ageRating == "" {
		ageRating = "all"
	}
	return api.VisualWork{
		WorkID:               d.WorkID,
		AuthorAccountID:      d.AuthorAccountID,
		AuthorUID:            d.AuthorUID,
		Kind:                 d.Kind,
		Title:                d.Title,
		Description:          d.Description,
		CoverKey:             d.CoverKey,
		SeriesID:             d.SeriesID,
		VolumeNumber:         d.VolumeNumber,
		ChapterNumber:        d.ChapterNumber,
		ReadingDirection:     d.ReadingDirection,
		Pages:                pages,
		PageCount:            len(pages),
		DominantColors:       workColors,
		PrimaryColorHex:      d.PrimaryColorHex,
		TagIDs:               tagIDs,
		Topics:               topics,
		SensitivityRating:    sensitivity,
		SpoilerReason:        d.SpoilerReason,
		AIGCDeclaration:      aigc,
		AIGCModelNote:        d.AIGCModelNote,
		Visibility:           d.Visibility,
		RequiredTierID:       d.RequiredTierID,
		DownloadPolicy:       downloadPolicy,
		ScrubOriginalExif:    d.ScrubOriginalExif,
		CommercialDisclosure: cd,
		CommentPolicy: api.CommentPolicy{
			Mode:          commentMode,
			MinFollowDays: d.CommentPolicy.MinFollowDays,
		},
		Status:            d.Status,
		RejectReason:      d.RejectReason,
		AgeRating:         ageRating,
		YouthPoolApproved: d.YouthPoolApproved,
		IPRegion:          ip,
		ViewCount:         d.ViewCount,
		LikeCount:         d.LikeCount,
		CommentCount:      d.CommentCount,
		CreatedAt:         d.CreatedAt,
		UpdatedAt:         d.UpdatedAt,
	}
}

func toAPISeries(d mangaSeriesDoc) api.MangaSeries {
	tagIDs := slices.Clone(d.TagIDs)
	if tagIDs == nil {
		tagIDs = []int64{}
	}
	return api.MangaSeries{
		SeriesID:          d.SeriesID,
		AuthorAccountID:   d.AuthorAccountID,
		AuthorUID:         d.AuthorUID,
		Title:             d.Title,
		Summary:           d.Summary,
		CoverKey:          d.CoverKey,
		ReadingDirection:  d.ReadingDirection,
		Status:            d.Status,
		SensitivityRating: d.SensitivityRating,
		AIGCDeclaration:   d.AIGCDeclaration,
		TagIDs:            tagIDs,
		ChapterCount:      d.ChapterCount,
		CreatedAt:         d.CreatedAt,
		UpdatedAt:         d.UpdatedAt,
	}
}

func toChapterRef(d visualWorkDoc) api.ChapterRef {
	return api.ChapterRef{
		WorkID:            d.WorkID,
		Title:             d.Title,
		CoverKey:          d.CoverKey,
		VolumeNumber:      d.VolumeNumber,
		ChapterNumber:     d.ChapterNumber,
		PageCount:         len(d.Pages),
		ReadingDirection:  d.ReadingDirection,
		SensitivityRating: d.SensitivityRating,
		Visibility:        d.Visibility,
		CreatedAt:         d.CreatedAt,
	}
}
