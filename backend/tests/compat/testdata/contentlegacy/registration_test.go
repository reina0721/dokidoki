package contentlegacy_test

import (
	"fmt"
	"net/http"
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos"
	videoapi "github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
)

// Pin the registration signatures exercised by these HTTP consumers.
var (
	_ func(blocking.ActionInputs) error                         = blocking.RegisterActions
	_ func(blocking.ListInputs) error                           = blocking.RegisterListHTTP
	_ func(favorites.RouteInputs) error                         = favorites.RegisterStoreHTTP
	_ func(favorites.StoreInputs) (favorites.Repository, error) = favorites.BindRepository
	_ func(feedgroups.RouteInputs) error                        = feedgroups.RegisterStoreHTTP
	_ func(history.MergeInputs) error                           = history.RegisterMerge
	_ func(history.ListInputs) error                            = history.RegisterFilter
	_ func(history.FilterSources) (history.Filtering, error)    = history.BindFilter
	_ func(relationships.HTTPInputs) error                      = relationships.RegisterMutations
	_ func(relationships.ListInputs) error                      = relationships.RegisterLists
	_ func(transport.Routes, videos.QueryDeps) error            = videos.RegisterReadHTTP
	_ func(
		transport.Routes, videoapi.Reader, videos.Subjects, videos.Following,
		videos.BlockRelations, videos.History, videos.Votes, videos.SearchIndex,
		videos.Cookies, videos.Codec, admission.Policy,
	) error = videos.BindReadHTTP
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
	routes := new(legacyManagementRoutes)
	writes, err := videos.BindWriter(videos.WriterInputs{})
	if err != nil {
		t.Fatal(err)
	}
	err = videos.BindManagementRoutes(videos.ManagementInputs{Routes: routes, Writes: writes, Guard: legacyManagementGuard{}})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"POST /video/upload", "GET /video/pending", "DELETE /video/delete", "POST /video/pending/approved"}
	if !slices.Equal(routes.ids, want) {
		t.Fatalf("routes = %v, want %v", routes.ids, want)
	}
}
