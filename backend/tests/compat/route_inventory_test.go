package compat_test

import (
	"bytes"
	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/serverfull"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/composition/state"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestProductInventoryBeforeStartup(t *testing.T) {
	load := fixtureConfig("mongodb://127.0.0.1:1/", "unopened")
	catalog := serverfull.Catalog()
	if _, err := assemble.Build(t.Context(), catalog, load); err != nil {
		t.Fatal("complete inventory", err)
	}
	for _, unit := range []string{"domains.history.http", "domains.favorites.http", "domains.favorites.adapter.mongo.setup", "domains.videos.read-http", "domains.videos.management-http", "domains.videos.transfers", "domains.tags.http", "domains.votes.http", "domains.comments.http", "domains.danmaku.http", "domains.videos.adapter.mongo.setup", "domains.tags.adapter.mongo.setup", "domains.votes.adapter.mongo.setup", "domains.comments.adapter.mongo.setup", "system.mongo.pool", "system.http.accept"} {
		if !slices.Contains(catalog.Profile.Selected, unit) {
			t.Fatalf("product assembly omits its contract owner %s", unit)
		}
	}
	if !inFixture(t, false) {
		return
	}
	state.Mode = "without-history"
	if _, err := assemble.Build(t.Context(), catalog, load); err == nil || !strings.Contains(err.Error(), "unit domains.history.http did not contribute to transport.http.routes@1") {
		t.Fatalf("missing history routes: %v", err)
	}
	state.Mode = "without-favorites-setup"
	if _, err := assemble.Build(t.Context(), catalog, load); err == nil || !strings.Contains(err.Error(), "unit domains.favorites.adapter.mongo.setup did not contribute to mongo.setup@1") {
		t.Fatalf("missing index setup: %v", err)
	}
}

func TestIncompleteRouteOwnerStopsBeforeListening(t *testing.T) {
	if !inFixture(t, true) {
		return
	}
	ctx, db := mongotest.MongoDatabase(t, 20*time.Second)
	events := captureLog(t)
	load := fixtureConfig(os.Getenv("DOKIDOKI_TEST_MONGODB_URI"), db.Name())
	state.Mode = "incomplete-greeting"
	if _, err := assemble.Build(ctx, serverfull.Catalog(), load); err == nil || !strings.Contains(err.Error(), "domains.greeting.http") || !strings.Contains(err.Error(), "missing contribution transport.http.routes@1") {
		t.Fatal("incomplete greeting owner accepted", err)
	}
	state.Mode = "incomplete-business"
	_, err := assemble.Build(ctx, serverfull.Catalog(), load)
	if err == nil || !strings.Contains(err.Error(), "domains.votes.http") || !strings.Contains(err.Error(), "missing contribution transport.http.routes@1") {
		t.Fatalf("incomplete vote owner accepted before listening: %v", err)
	}
	if bytes.Contains(events(), []byte("HTTP listening")) {
		t.Fatal("HTTP started before validating the owner's complete route set")
	}
}

// Frozen route and operation owners from the P0 product inventory. The independently
// installed fixture contributes one additional operation to the isolated release.
func frozenRouteOwners() map[string]string {
	return map[string]string{
		"DELETE /block/delete/hideuser":                                        "block",
		"DELETE /block/delete/keyword":                                         "block",
		"DELETE /block/delete/regex":                                           "block",
		"DELETE /block/delete/tag":                                             "block",
		"DELETE /block/delete/user":                                            "block",
		"DELETE /feed/administratorDeleteFeedGroup":                            "feed-groups",
		"DELETE /feed/deleteFeedGroup":                                         "feed-groups",
		"DELETE /rbac/deleteRbacApiPath":                                       "rbac",
		"DELETE /rbac/deleteRbacRole":                                          "rbac",
		"DELETE /user/deleteTotpAuthenticatorByTotpVerificationCodeController": "factors",
		"DELETE /user/deleteUserEmailAuthenticator":                            "factors",
		"DELETE /video/comment/adminDeleteComment":                             "video-comment",
		"DELETE /video/comment/deleteSelfComment":                              "video-comment",
		"DELETE /video/comment/downvote/cancel":                                "video-comment",
		"DELETE /video/comment/upvote/cancel":                                  "video-comment",
		"DELETE /video/delete":                                                 "video-management",
		"DELETE /video/downvote/cancel":                                        "video-vote",
		"DELETE /video/upvote/cancel":                                          "video-vote",
		"GET /":                                                                "hello",
		"GET /02/koa/hello":                                                    "hello",
		"GET /block/list":                                                      "block",
		"GET /favorites":                                                       "favorites",
		"GET /feed/follower/list":                                              "feed",
		"GET /feed/following/list":                                             "feed",
		"GET /feed/getFeedContent":                                             "feed",
		"GET /feed/getFeedGroupCoverUploadSignedUrl":                           "feed-groups",
		"GET /feed/getFeedGroupList":                                           "feed-groups",
		"GET /feed/stats":                                                      "feed",
		"GET /healthz":                                                         "probes",
		"GET /history/filter":                                                  "history",
		"GET /rbac/adminGetUserRolesByUid":                                     "rbac",
		"GET /rbac/getRbacApiPath":                                             "rbac",
		"GET /rbac/getRbacRole":                                                "rbac",
		"GET /readyz":                                                          "probes",
		"GET /secret/getStgEnvBackEndSecret":                                   "secrets",
		"GET /user/adminGetUserInfo":                                           "profiles",
		"GET /user/avatar/preUpload":                                           "avatar",
		"GET /user/blocked/info":                                               "profiles",
		"GET /user/check":                                                      "accounts",
		"GET /user/checkUserHave2FAByEmail":                                    "factors",
		"GET /user/checkUserHave2FAByUUID":                                     "factors",
		"GET /user/checkUsername":                                              "profiles",
		"GET /user/exists":                                                     "profiles",
		"GET /user/existsCheck":                                                "accounts",
		"GET /user/getUserByInvitationCode":                                    "accounts",
		"GET /user/info":                                                       "profiles",
		"GET /user/logout":                                                     "accounts",
		"GET /user/myInvitationCode":                                           "accounts",
		"GET /video":                                                           "video-read",
		"GET /video/comment":                                                   "video-comment",
		"GET /video/cover/preUpload":                                           "video-transfer",
		"GET /video/danmaku":                                                   "danmaku",
		"GET /video/exists":                                                    "video-read",
		"GET /video/home":                                                      "video-read",
		"GET /video/pending":                                                   "video-management",
		"GET /video/search":                                                    "video-read",
		"GET /video/tag/search":                                                "video-tag",
		"GET /video/user":                                                      "video-read",
		"HEAD /":                                                               "hello",
		"HEAD /02/koa/hello":                                                   "hello",
		"POST /block/hideuser":                                                 "block",
		"POST /block/keyword":                                                  "block",
		"POST /block/regex":                                                    "block",
		"POST /block/tag":                                                      "block",
		"POST /block/user":                                                     "block",
		"POST /favorites/create":                                               "favorites",
		"POST /feed/addNewUid2FeedGroup":                                       "feed-groups",
		"POST /feed/administratorApproveFeedGroupInfoChange":                   "feed-groups",
		"POST /feed/createFeedGroup":                                           "feed-groups",
		"POST /feed/createOrEditFeedGroupInfo":                                 "feed-groups",
		"POST /feed/following":                                                 "feed",
		"POST /feed/removeUidFromFeedGroup":                                    "feed-groups",
		"POST /feed/unfollowing":                                               "feed",
		"POST /history/merge":                                                  "history",
		"POST /rbac/adminUpdateUserRole":                                       "rbac",
		"POST /rbac/createRbacApiPath":                                         "rbac",
		"POST /rbac/createRbacRole":                                            "rbac",
		"POST /rbac/updateApiPathPermissionsForRole":                           "rbac",
		"POST /user/adminClearUserInfo":                                        "profiles",
		"POST /user/adminEditUserInfo":                                         "profiles",
		"POST /user/adminRotationAllUserDataBootstrapHintController":           "profiles",
		"POST /user/approveUserInfo":                                           "profiles",
		"POST /user/checkInvitationCode":                                       "accounts",
		"POST /user/confirmUserTotpAuthenticator":                              "factors",
		"POST /user/createEmailAuthenticator":                                  "factors",
		"POST /user/createInvitationCode":                                      "accounts",
		"POST /user/createTotpAuthenticator":                                   "factors",
		"POST /user/forgot/password":                                           "accounts",
		"POST /user/getUserBootstrapDataByHintController":                      "profiles",
		"POST /user/login":                                                     "accounts",
		"POST /user/registering":                                               "accounts",
		"POST /user/self":                                                      "profiles",
		"POST /user/sendGeneral2FAEmailVerificationCode":                       "factors",
		"POST /user/sendGeneralEmailVerificationCode":                          "factors",
		"POST /user/settings":                                                  "profiles",
		"POST /user/settings/update":                                           "profiles",
		"POST /user/update/email":                                              "accounts",
		"POST /user/update/info":                                               "profiles",
		"POST /user/update/password":                                           "accounts",
		"POST /video/comment/downvote":                                         "video-comment",
		"POST /video/comment/emit":                                             "video-comment",
		"POST /video/comment/upvote":                                           "video-comment",
		"POST /video/danmaku/emit":                                             "danmaku",
		"POST /video/downvote":                                                 "video-vote",
		"POST /video/pending/approved":                                         "video-management",
		"POST /video/search/tag":                                               "video-read",
		"POST /video/tag/create":                                               "video-tag",
		"POST /video/tag/get":                                                  "video-tag",
		"POST /video/tus":                                                      "video-transfer",
		"POST /video/upload":                                                   "video-management",
		"POST /video/upvote":                                                   "video-vote",
	}
}

func verifyRouteInventory(t *testing.T, got []state.Route) {
	t.Helper()
	want := frozenRouteOwners()
	want["GET /test-extension"] = "test-extension"
	if len(got) != len(want) {
		t.Fatalf("bound %d routes, want %d", len(got), len(want))
	}
	for _, r := range got {
		owner, ok := want[r.Key]
		if !ok || r.ID != r.Key || r.Name != r.Key || r.OperationOwner != owner || r.Owner == "" {
			t.Fatalf("unexpected bound operation %+v, want %q", r, owner)
		}
		delete(want, r.Key)
	}
	if len(want) != 0 {
		t.Fatal("missing operations", want)
	}
}
