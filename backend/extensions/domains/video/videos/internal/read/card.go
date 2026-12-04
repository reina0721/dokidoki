package read

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	search "github.com/reina0721/dokidoki/backend/contracts/infra/videosearch"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"time"
)

type Row = map[string]any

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
type KeywordQuery = search.Query
type Candidates = search.Candidates
type SearchIndex interface {
	Enabled() bool
	Candidates(context.Context, KeywordQuery) (Candidates, error)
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

type PageState uint8

const (
	HomeLoaded PageState = iota
	HomeFailed
	AuthorLoaded
	AuthorUnavailable
	AuthorBlocked
	TagIDsMissing
	TagReadFailed
	TagsLoaded
	SearchEmpty
	IndexUnavailable
	IndexFailed
	NoMatches
	MatchingVideosFailed
	NoPublicMatches
	MatchesLoaded
)

type Page struct {
	State      PageState
	Rows       []Row
	Visibility *Visibility
	Err        error
}
