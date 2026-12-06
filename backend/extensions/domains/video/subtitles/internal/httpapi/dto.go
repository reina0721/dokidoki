package httpapi

import (
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/subtitles/api"
)

type UploadSubtitleRequest struct {
	Language string `json:"language"`
	Label    string `json:"label"`
	Format   string `json:"format"`
	Content  string `json:"content"`
}

type SubmitSubtitleRequest struct {
	Language string `json:"language"`
	Label    string `json:"label"`
	Format   string `json:"format"`
	Content  string `json:"content"`
	Note     string `json:"note,omitempty"`
}

type ReviewSubmissionRequest struct {
	ReviewNote string `json:"reviewNote,omitempty"`
}

type TriggerASRRequest struct {
	LanguageHint    string `json:"languageHint,omitempty"`
	Label           string `json:"label,omitempty"`
	SourceObjectKey string `json:"sourceObjectKey,omitempty"`
}

type SubtitleData struct {
	SubtitleID           string `json:"subtitleId"`
	VideoUUID            string `json:"videoUuid"`
	PartID               string `json:"partId"`
	Language             string `json:"language"`
	Label                string `json:"label"`
	Format               string `json:"format"`
	Source               string `json:"source"`
	ContributorAccountID string `json:"contributorAccountId,omitempty"`
	ContributorUID       int64  `json:"contributorUid,omitempty"`
	RawURL               string `json:"rawUrl,omitempty"`
	VTTURL               string `json:"vttUrl,omitempty"`
	CueCount             int    `json:"cueCount"`
	CreatedAt            string `json:"createdAt"`
	UpdatedAt            string `json:"updatedAt"`
}

type SubmissionData struct {
	SubmissionID         string `json:"submissionId"`
	VideoUUID            string `json:"videoUuid"`
	PartID               string `json:"partId"`
	Language             string `json:"language"`
	Label                string `json:"label"`
	Format               string `json:"format"`
	ContributorAccountID string `json:"contributorAccountId"`
	ContributorUID       int64  `json:"contributorUid"`
	RawURL               string `json:"rawUrl,omitempty"`
	VTTURL               string `json:"vttUrl,omitempty"`
	CueCount             int    `json:"cueCount"`
	Note                 string `json:"note,omitempty"`
	Status               string `json:"status"`
	ReviewNote           string `json:"reviewNote,omitempty"`
	ReviewerAccountID    string `json:"reviewerAccountId,omitempty"`
	CreatedAt            string `json:"createdAt"`
	ReviewedAt           string `json:"reviewedAt,omitempty"`
}

type ApproveSubmissionData struct {
	Submission SubmissionData `json:"submission"`
	Subtitle   SubtitleData   `json:"subtitle"`
}

type TriggerASRData struct {
	JobID        string `json:"jobId"`
	VideoUUID    string `json:"videoUuid"`
	PartID       string `json:"partId"`
	LanguageHint string `json:"languageHint,omitempty"`
	Status       string `json:"status"`
}

func formatMillis(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

func toSubtitleData(s api.Subtitle, rawURL, vttURL string) SubtitleData {
	return SubtitleData{
		SubtitleID:           s.SubtitleID,
		VideoUUID:            s.VideoUUID,
		PartID:               s.PartID,
		Language:             s.Language,
		Label:                s.Label,
		Format:               s.Format,
		Source:               s.Source,
		ContributorAccountID: s.ContributorAccountID,
		ContributorUID:       s.ContributorUID,
		RawURL:               rawURL,
		VTTURL:               vttURL,
		CueCount:             s.CueCount,
		CreatedAt:            formatMillis(s.CreatedAt),
		UpdatedAt:            formatMillis(s.UpdatedAt),
	}
}

func toSubmissionData(s api.Submission, rawURL, vttURL string) SubmissionData {
	out := SubmissionData{
		SubmissionID:         s.SubmissionID,
		VideoUUID:            s.VideoUUID,
		PartID:               s.PartID,
		Language:             s.Language,
		Label:                s.Label,
		Format:               s.Format,
		ContributorAccountID: s.ContributorAccountID,
		ContributorUID:       s.ContributorUID,
		RawURL:               rawURL,
		VTTURL:               vttURL,
		CueCount:             s.CueCount,
		Note:                 s.Note,
		Status:               s.Status,
		ReviewNote:           s.ReviewNote,
		ReviewerAccountID:    s.ReviewerAccountID,
		CreatedAt:            formatMillis(s.CreatedAt),
	}
	if s.ReviewedAt != nil {
		out.ReviewedAt = formatMillis(*s.ReviewedAt)
	}
	return out
}
