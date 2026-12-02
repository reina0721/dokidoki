package read

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"time"
)

type Row = map[string]any

type Reply struct {
	Success     bool   `json:"success"`
	Message     string `json:"message"`
	VideosCount *int   `json:"videosCount,omitempty"`
	Videos      *[]Row `json:"videos,omitempty"`
	Video       Row    `json:"video,omitempty"`
	Exist       *bool  `json:"exist,omitempty"`
	*Visibility
}
type Viewer struct {
	UID           int64
	BootstrapHint string
}
type Subject = struct {
	UUID string
	UID  *int64
}
type Accounts interface {
	LookupAccount(context.Context, Subject, string) (uuid string, uid int64, found bool, err error)
}
type Following interface {
	IsFollowing(context.Context, string, string) (bool, error)
}
type BlockRelations interface {
	BlockRelations(context.Context, string, string, int64) (bool, bool, bool, error)
}
type History interface {
	RecordWatch(context.Context, string, int64, int64, time.Time) error
	RecordHistory(context.Context, string, int64, int64, time.Time) error
}
type Ballot = struct {
	Upvotes, Downvotes int64
	Upvoted, Downvoted bool
}
type Votes interface {
	Votes(context.Context, int64, string) (Ballot, error)
}
type SearchIndex interface {
	Enabled() bool
	Search(context.Context, string) ([]int64, error)
}
type Service struct {
	Clock       clock.Source
	Admission   admission.Policy
	Store       api.Reader
	Accounts    Accounts
	Following   Following
	Blocking    BlockRelations
	Votes       Votes
	History     History
	SearchIndex SearchIndex
}

func videoList(ctx context.Context, result transport.Result, message string, videos []Row) Reply {
	transport.ReportResult(ctx, result)
	if videos == nil {
		videos = []Row{}
	}
	n := len(videos)
	return Reply{Success: result == transport.Succeeded, Message: message, VideosCount: &n, Videos: &videos}
}
