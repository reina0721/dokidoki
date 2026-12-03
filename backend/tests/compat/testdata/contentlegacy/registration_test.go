package contentlegacy_test

import (
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups"
	groupapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments"
	commentapi "github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku"
	danmakuapi "github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos"
	videoapi "github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes"
	voteapi "github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/api"
)

// The source-less registration signatures were published for external embedding.
// These type assignments pin the historical argument types as well as their order.
var (
	_ func(transport.Routes, blocking.Dependencies) error = blocking.RegisterHTTP
	_ func(
		transport.Routes, blocking.Database, transaction.Transactor, blocking.Accounts,
		blocking.SessionLock, blocking.Profiles, blocking.Tags, blocking.Adapters,
		blocking.Patterns, blocking.Cookies, blocking.JSON, telemetry.Observer,
		admission.Policy,
	) error = blocking.BindHTTP
	_ func(comments.Database, comments.Documents, comments.CommentFilter, comments.ProfileLookup) (commentapi.Reader, error) = comments.RegisterRead
	_ func(transport.Routes, comments.Ports) error = comments.RegisterHTTP
	_ func(
		transport.Routes, comments.Database, comments.Documents, transaction.Transactor,
		comments.Sender, comments.Reader, comments.Accounts, comments.Videos,
		comments.Blocking, comments.Validator, comments.Guard, comments.Cookies,
		comments.JSON, admission.Policy,
	) error = comments.BindHTTP
	_ func(danmaku.Database, danmaku.Documents, danmaku.Visibility) (danmakuapi.Reader, error) = danmaku.RegisterRead
	_ func(transport.Routes, danmaku.Ports) error = danmaku.RegisterHTTP
	_ func(
		transport.Routes, favorites.Database, favorites.Documents, transaction.Transactor,
		favorites.Accounts, favorites.Cookies, favorites.JSON,
	) error = favorites.RegisterHTTP
	_ func(
		transport.Routes, favorites.Database, favorites.Documents, transaction.Transactor,
		favorites.Accounts, favorites.Cookies, favorites.JSON, admission.Policy,
	) error = favorites.BindPolicyHTTP
	_ func(feedgroups.Database) (groupapi.Authors, error) = feedgroups.RegisterAuthors
	_ func(transport.Routes, feedgroups.Ports) error = feedgroups.RegisterHTTP
	_ func(
		transport.Routes, feedgroups.Database, transaction.Transactor, feedgroups.Accounts,
		feedgroups.Signer, feedgroups.Guard, feedgroups.Cookies, feedgroups.JSON,
		feedgroups.Validator, audit.Recorder,
	) error = feedgroups.BindHTTP
	_ func(
		transport.Routes, feedgroups.Database, transaction.Transactor, feedgroups.Accounts,
		feedgroups.Signer, feedgroups.Guard, feedgroups.Cookies, feedgroups.JSON,
		feedgroups.Validator, audit.Recorder, admission.Policy,
	) error = feedgroups.BindAdmission
	_ func(
		transport.Routes, history.Database, history.Documents, history.Accounts,
		history.Profiles, history.Videos, history.Validator, history.Cookies,
		history.JSON,
	) error = history.RegisterHTTP
	_ func(
		transport.Routes, history.Database, history.Documents, history.Accounts,
		history.Profiles, history.Videos, history.Validator, history.Cookies,
		history.JSON, telemetry.Observer,
	) error = history.BindHTTP
	_ func(
		transport.Routes, history.Database, history.Documents, history.Accounts,
		history.Profiles, history.Videos, history.Validator, history.Cookies,
		history.JSON, telemetry.Observer, admission.Policy,
	) error = history.BindPolicyHTTP
	_ func(transport.Routes, relationships.Dependencies) error = relationships.RegisterHTTP
	_ func(
		transport.Routes, relationships.Database, transaction.Transactor, relationships.Accounts,
		relationships.SessionLock, relationships.Profiles, relationships.Privacy, relationships.Guard,
		relationships.Cookies, relationships.JSON, admission.Policy,
	) error = relationships.BindHTTP
	_ func(transport.Routes, tags.HTTPDeps) error = tags.RegisterHTTP
	_ func(
		tags.SearchSettings, transport.Routes, tags.Database, transaction.Transactor,
		tags.Guard, tags.Validator, tags.Patterns, tags.JSON,
		telemetry.Observer,
	) error = tags.BindHTTP
	_ func(transport.Routes, videos.QueryDeps) error = videos.RegisterReadHTTP
	_ func(
		transport.Routes, videoapi.Reader, videos.Subjects, videos.Following,
		videos.BlockRelations, videos.History, videos.Votes, videos.SearchIndex,
		videos.Cookies, videos.Codec, admission.Policy,
	) error = videos.BindReadHTTP
	_ func(transport.Routes, videos.ManagementDeps) error = videos.RegisterManagementHTTP
	_ func(
		transport.Routes, videos.Database, videos.Documents, transaction.Transactor,
		videos.Subjects, videos.UploaderProfiles, videos.Queue, videos.TagSnapshots,
		videos.IndexWriter, videos.Validator, *slog.Logger, videos.ManagementGuard,
		videos.Cookies, videos.Codec, audit.Recorder,
	) error = videos.BindManagementHTTP
	_ func(
		transport.Routes, videos.Database, videos.Documents, transaction.Transactor,
		videos.Subjects, videos.UploaderProfiles, videos.Queue, videos.TagSnapshots,
		videos.IndexWriter, videos.Validator, *slog.Logger, videos.ManagementGuard,
		videos.Cookies, videos.Codec, audit.Recorder, videos.Sequence,
		clock.Source,
	) error = videos.BindManagementSources
	_ func(votes.Database, votes.Accounts) (voteapi.Reader, error) = votes.RegisterSummary
	_ func(transport.Routes, votes.Ports) error = votes.RegisterHTTP
)

type legacyManagementGuard struct{}

func (legacyManagementGuard) Protect(bool, func(http.ResponseWriter), func(http.ResponseWriter, *http.Request, struct {
	UUID string
	UID  *int64
}) (func(), bool)) http.HandlerFunc {
	return http.NotFound
}

type legacyManagementRoutes struct{ ids []string }

func (r *legacyManagementRoutes) AddRoute(v transport.Route) error {
	if v.ID != v.Method+" "+v.Path || v.OperationName != v.ID || v.OperationOwner != "video-management" || v.Handle == nil {
		return fmt.Errorf("invalid management route %q", v.ID)
	}
	r.ids = append(r.ids, v.ID)
	return nil
}

func TestLegacyContentRegistrationEntrypoints(t *testing.T) {
	for _, tc := range []struct {
		name string
		bind func(transport.Routes) error
	}{
		{"RegisterManagementHTTP", func(routes transport.Routes) error {
			return videos.RegisterManagementHTTP(routes, videos.ManagementDeps{Guard: legacyManagementGuard{}})
		}},
		{"BindManagementHTTP", func(routes transport.Routes) error {
			return videos.BindManagementHTTP(
				routes, nil, nil, nil, nil, nil,
				nil, nil, nil, nil, nil, legacyManagementGuard{},
				nil, nil, nil,
			)
		}},
		{"BindManagementSources", func(routes transport.Routes) error {
			return videos.BindManagementSources(
				routes, nil, nil, nil, nil, nil,
				nil, nil, nil, nil, nil, legacyManagementGuard{},
				nil, nil, nil, nil, nil,
			)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			routes := new(legacyManagementRoutes)
			if err := tc.bind(routes); err != nil {
				t.Fatal(err)
			}
			want := []string{"POST /video/upload", "GET /video/pending", "DELETE /video/delete", "POST /video/pending/approved"}
			if !slices.Equal(routes.ids, want) {
				t.Fatalf("routes = %v, want %v", routes.ids, want)
			}
		})
	}
}
