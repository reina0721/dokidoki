package httpapi

import (
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
)

type spaceCursor struct {
	T  int64  `json:"t"`
	ID string `json:"id"`
}

type WorkSummaryDTO struct {
	Kind            string `json:"kind"`
	ID              string `json:"id"`
	ShortCode       string `json:"shortCode,omitempty"`
	Title           string `json:"title"`
	Summary         string `json:"summary,omitempty"`
	CoverURL        string `json:"coverUrl,omitempty"`
	AuthorAccountID string `json:"authorAccountId"`
	AuthorUID       int64  `json:"authorUid"`
	Visibility      string `json:"visibility,omitempty"`
	AgeRating       string `json:"ageRating,omitempty"`
	YouthApproved   bool   `json:"youthApproved"`
	Popularity      int64  `json:"popularity"`
	CreatedAt       string `json:"createdAt"`
	UpdatedAt       string `json:"updatedAt,omitempty"`
}

type SpaceWorksData struct {
	TabCounts map[string]int64 `json:"tabCounts"`
	Items     []WorkSummaryDTO `json:"items"`
}

func formatMillis(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

func toWorkSummaryDTO(w content.WorkSummary) WorkSummaryDTO {
	return WorkSummaryDTO{
		Kind:            w.Kind,
		ID:              w.ID,
		ShortCode:       w.ShortCode,
		Title:           w.Title,
		Summary:         w.Summary,
		CoverURL:        w.CoverURL,
		AuthorAccountID: w.AuthorAccountID,
		AuthorUID:       w.AuthorUID,
		Visibility:      w.Visibility,
		AgeRating:       w.AgeRating,
		YouthApproved:   w.YouthApproved,
		Popularity:      w.Popularity,
		CreatedAt:       formatMillis(w.CreatedAt),
		UpdatedAt:       formatMillis(w.UpdatedAt),
	}
}
