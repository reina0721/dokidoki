// Package api defines persistence and job contracts owned by domains.subtitles.
package api

import (
	"context"
	"errors"
)

const (
	FormatSRT = "srt"
	FormatASS = "ass"
	FormatVTT = "vtt"

	SourceAuthor = "author"
	SourceCrowd  = "crowd"
	SourceASR    = "asr"

	SubmissionPending  = "pending"
	SubmissionApproved = "approved"
	SubmissionRejected = "rejected"

	JobKindASR = "subtitles.asr"
)

var (
	ErrNotFound             = errors.New("subtitle record not found")
	ErrSubmissionNotPending = errors.New("subtitle submission is not pending")
	ErrStoreUnavailable     = errors.New("subtitles store unavailable")
)

type Subtitle struct {
	SubtitleID           string
	VideoUUID            string
	PartID               string
	Language             string
	Label                string
	Format               string
	Source               string
	ContributorAccountID string
	ContributorUID       int64
	RawObjectKey         string
	VTTObjectKey         string
	CueCount             int
	CreatedAt            int64
	UpdatedAt            int64
}

type Submission struct {
	SubmissionID         string
	VideoUUID            string
	PartID               string
	Language             string
	Label                string
	Format               string
	ContributorAccountID string
	ContributorUID       int64
	RawObjectKey         string
	VTTObjectKey         string
	CueCount             int
	Note                 string
	Status               string
	ReviewNote           string
	ReviewerAccountID    string
	CreatedAt            int64
	ReviewedAt           *int64
}

type ApproveInput struct {
	SubmissionID      string
	VideoUUID         string
	NewSubtitleID     string
	ReviewerAccountID string
	ReviewNote        string
	Now               int64
}

type RejectInput struct {
	SubmissionID      string
	VideoUUID         string
	ReviewerAccountID string
	ReviewNote        string
	Now               int64
}

// Store defines the persistence contract owned by domains.subtitles.
type Store interface {
	CreateSubtitle(ctx context.Context, sub Subtitle) error
	ListSubtitles(ctx context.Context, videoUUID, partID string) ([]Subtitle, error)
	FindSubtitle(ctx context.Context, videoUUID, subtitleID string) (Subtitle, bool, error)
	DeleteSubtitle(ctx context.Context, videoUUID, subtitleID string) (Subtitle, bool, error)

	CreateSubmission(ctx context.Context, sub Submission) error
	ListSubmissions(ctx context.Context, videoUUID, status string, page, pageSize int) ([]Submission, int64, error)
	ApproveSubmission(ctx context.Context, in ApproveInput) (Submission, Subtitle, error)
	RejectSubmission(ctx context.Context, in RejectInput) (Submission, error)
}
