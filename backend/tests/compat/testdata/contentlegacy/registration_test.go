package contentlegacy_test

import (
	"fmt"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"net/http"
	"slices"
	"testing"
)

type publisher struct{ api.Publication }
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
	if err := videos.BindManagementRoutes(videos.ManagementInputs{Routes: routes, Guard: legacyManagementGuard{}, Writes: publisher{}}); err != nil {
		t.Fatal(err)
	}
	want := []string{"POST /video/upload", "GET /video/pending", "DELETE /video/delete", "POST /video/pending/approved"}
	if !slices.Equal(routes.ids, want) {
		t.Fatalf("routes = %v, want %v", routes.ids, want)
	}
}
