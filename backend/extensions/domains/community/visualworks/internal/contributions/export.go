package contributions

import (
	"encoding/json"
	"slices"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/visualworks/api"
)

type exportEXIF struct {
	CameraMake   string `json:"cameraMake,omitempty"`
	CameraModel  string `json:"cameraModel,omitempty"`
	LensModel    string `json:"lensModel,omitempty"`
	FocalLength  string `json:"focalLength,omitempty"`
	Aperture     string `json:"aperture,omitempty"`
	ExposureTime string `json:"exposureTime,omitempty"`
	ISO          int    `json:"iso,omitempty"`
	TakenAt      int64  `json:"takenAt,omitempty"`
	Orientation  int    `json:"orientation,omitempty"`
	ColorSpace   string `json:"colorSpace,omitempty"`
	HasGPS       bool   `json:"hasGps,omitempty"`
	GPSScrubbed  bool   `json:"gpsScrubbed,omitempty"`
}

type exportPage struct {
	PageID          string      `json:"pageId"`
	PageOrder       int         `json:"pageOrder"`
	AssetKey        string      `json:"assetKey"`
	ScrubbedKey     string      `json:"scrubbedKey,omitempty"`
	EXIFScrubbed    bool        `json:"exifScrubbed,omitempty"`
	Caption         string      `json:"caption,omitempty"`
	Width           int         `json:"width,omitempty"`
	Height          int         `json:"height,omitempty"`
	BlurHash        string      `json:"blurHash,omitempty"`
	EXIF            *exportEXIF `json:"exif,omitempty"`
	DominantColors  []string    `json:"dominantColors,omitempty"`
	PrimaryColorHex string      `json:"primaryColorHex,omitempty"`
}

type exportWork struct {
	WorkID            string       `json:"workId"`
	AuthorAccountID   string       `json:"authorAccountId"`
	AuthorUID         int64        `json:"authorUid"`
	Kind              string       `json:"kind"`
	Title             string       `json:"title"`
	Description       string       `json:"description,omitempty"`
	CoverKey          string       `json:"coverKey,omitempty"`
	SeriesID          string       `json:"seriesId,omitempty"`
	VolumeNumber      int          `json:"volumeNumber,omitempty"`
	ChapterNumber     float64      `json:"chapterNumber,omitempty"`
	ReadingDirection  string       `json:"readingDirection,omitempty"`
	Pages             []exportPage `json:"pages"`
	DominantColors    []string     `json:"dominantColors,omitempty"`
	PrimaryColorHex   string       `json:"primaryColorHex,omitempty"`
	TagIDs            []int64      `json:"tagIds,omitempty"`
	Topics            []string     `json:"topics,omitempty"`
	SensitivityRating string       `json:"sensitivityRating"`
	SpoilerReason     string       `json:"spoilerReason,omitempty"`
	AIGCDeclaration   string       `json:"aigcDeclaration"`
	AIGCModelNote     string       `json:"aigcModelNote,omitempty"`
	Visibility        string       `json:"visibility"`
	DownloadPolicy    string       `json:"downloadPolicy"`
	ScrubOriginalExif bool         `json:"scrubOriginalExif"`
	Status            string       `json:"status"`
	CreatedAt         int64        `json:"createdAt"`
	UpdatedAt         int64        `json:"updatedAt"`
}

type exportSeries struct {
	SeriesID          string  `json:"seriesId"`
	AuthorAccountID   string  `json:"authorAccountId"`
	AuthorUID         int64   `json:"authorUid"`
	Title             string  `json:"title"`
	Summary           string  `json:"summary,omitempty"`
	CoverKey          string  `json:"coverKey,omitempty"`
	ReadingDirection  string  `json:"readingDirection"`
	Status            string  `json:"status"`
	SensitivityRating string  `json:"sensitivityRating"`
	AIGCDeclaration   string  `json:"aigcDeclaration"`
	TagIDs            []int64 `json:"tagIds,omitempty"`
	ChapterCount      int64   `json:"chapterCount"`
	CreatedAt         int64   `json:"createdAt"`
	UpdatedAt         int64   `json:"updatedAt"`
}

type exportPayload struct {
	Works  []exportWork   `json:"works"`
	Series []exportSeries `json:"series"`
}

func marshalExportBundle(bundle api.ExportBundle) ([]byte, error) {
	works := make([]exportWork, 0, len(bundle.Works))
	for _, w := range bundle.Works {
		pages := make([]exportPage, 0, len(w.Pages))
		for _, p := range w.Pages {
			var exif *exportEXIF
			if p.EXIF != nil {
				exif = &exportEXIF{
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
			pages = append(pages, exportPage{
				PageID:          p.PageID,
				PageOrder:       p.PageOrder,
				AssetKey:        p.AssetKey,
				ScrubbedKey:     p.ScrubbedKey,
				EXIFScrubbed:    p.EXIFScrubbed,
				Caption:         p.Caption,
				Width:           p.Width,
				Height:          p.Height,
				BlurHash:        p.BlurHash,
				EXIF:            exif,
				DominantColors:  slices.Clone(p.DominantColors),
				PrimaryColorHex: p.PrimaryColorHex,
			})
		}
		works = append(works, exportWork{
			WorkID:            w.WorkID,
			AuthorAccountID:   w.AuthorAccountID,
			AuthorUID:         w.AuthorUID,
			Kind:              w.Kind,
			Title:             w.Title,
			Description:       w.Description,
			CoverKey:          w.CoverKey,
			SeriesID:          w.SeriesID,
			VolumeNumber:      w.VolumeNumber,
			ChapterNumber:     w.ChapterNumber,
			ReadingDirection:  w.ReadingDirection,
			Pages:             pages,
			DominantColors:    slices.Clone(w.DominantColors),
			PrimaryColorHex:   w.PrimaryColorHex,
			TagIDs:            slices.Clone(w.TagIDs),
			Topics:            slices.Clone(w.Topics),
			SensitivityRating: w.SensitivityRating,
			SpoilerReason:     w.SpoilerReason,
			AIGCDeclaration:   w.AIGCDeclaration,
			AIGCModelNote:     w.AIGCModelNote,
			Visibility:        w.Visibility,
			DownloadPolicy:    w.DownloadPolicy,
			ScrubOriginalExif: w.ScrubOriginalExif,
			Status:            w.Status,
			CreatedAt:         w.CreatedAt,
			UpdatedAt:         w.UpdatedAt,
		})
	}
	series := make([]exportSeries, 0, len(bundle.Series))
	for _, s := range bundle.Series {
		series = append(series, exportSeries{
			SeriesID:          s.SeriesID,
			AuthorAccountID:   s.AuthorAccountID,
			AuthorUID:         s.AuthorUID,
			Title:             s.Title,
			Summary:           s.Summary,
			CoverKey:          s.CoverKey,
			ReadingDirection:  s.ReadingDirection,
			Status:            s.Status,
			SensitivityRating: s.SensitivityRating,
			AIGCDeclaration:   s.AIGCDeclaration,
			TagIDs:            slices.Clone(s.TagIDs),
			ChapterCount:      s.ChapterCount,
			CreatedAt:         s.CreatedAt,
			UpdatedAt:         s.UpdatedAt,
		})
	}
	return json.MarshalIndent(exportPayload{Works: works, Series: series}, "", "  ")
}
