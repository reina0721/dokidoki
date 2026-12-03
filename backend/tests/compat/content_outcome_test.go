package compat_test

import (
	"maps"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestContentUseCaseOutcomeWire(t *testing.T) {
	routes, request, verify := contentOutcomeRequests(t)
	checkRouteWires(t, "content-outcomes", routes, request)
	verify()
}

func contentOutcomeRequests(t *testing.T) ([]string, func(*testing.T, string) wireResponse, func()) {
	t.Helper()
	ctx, db := mongotest.MongoDatabase(t, time.Minute)
	type request struct{ method, path, body string }
	cases := map[string]request{
		"blocking empty list":             {"GET", "/block/list?type=tag&page=1", ""},
		"blocking invalid regex":          {"POST", "/block/regex", `{"blockRegex":"["}`},
		"blocking unsafe regex":           {"POST", "/block/regex", `{"blockRegex":"(a+)+"}`},
		"blocking self":                   {"POST", "/block/user", `{"blockUid":7}`},
		"feed no following":               {"GET", "/feed/getFeedContent", ""},
		"feed absent group":               {"GET", "/feed/getFeedContent?feedGroupUuid=absent", ""},
		"groups empty":                    {"GET", "/feed/getFeedGroupList", ""},
		"groups over limit":               {"POST", "/feed/createFeedGroup", `{"feedGroupName":"full","withUidList":[` + strings.Repeat("7,", 50) + "7]}"},
		"groups unknown membership":       {"POST", "/feed/addNewUid2FeedGroup", `{"feedGroupUuid":"missing","uidList":[7]}`},
		"relations self":                  {"POST", "/feed/following", `{"followingUid":7}`},
		"relations missing follower page": {"GET", "/feed/follower/list?targetUid=88&page=1", ""},
		"relations zero stats":            {"GET", "/feed/stats?targetUid=7", ""},
		"favorites empty":                 {"GET", "/favorites", ""},
		"favorites bad optional field":    {"POST", "/favorites/create", `{"favoritesTitle":"a","favoritesVisibility":"1"}`},
		"history owner mismatch":          {"POST", "/history/merge", `{"uuid":"other","category":"video","id":"17"}`},
		"history empty":                   {"GET", "/history/filter", ""},
		"video absent":                    {"GET", "/video?videoId=7", ""},
		"video exists false":              {"GET", "/video/exists?videoId=7", ""},
		"video no visible tag matches":    {"POST", "/video/search/tag", `{"tagId":[1]}`},
		"video pending empty":             {"GET", "/video/pending", ""},
		"tags empty":                      {"POST", "/video/tag/get", `{"tagId":[8]}`},
		"comments no count":               {"GET", "/video/comment?videoId=7&page=1", ""},
		"comments invalid ballot":         {"POST", "/video/comment/upvote", `{"videoId":7,"id":"invalid"}`},
		"danmaku empty":                   {"GET", "/video/danmaku?videoId=7", ""},
		"votes absent cancel":             {"DELETE", "/video/downvote/cancel", `{"videoId":7}`},
	}
	var permissions []string
	for _, r := range cases {
		u, err := url.ParseRequestURI(r.path)
		if err != nil {
			t.Fatal(err)
		}
		permissions = append(permissions, u.Path)
	}
	insertContentRow(t, ctx, db, "user-auths", bson.M{"_id": "outcomes-account", "uid": int64(7), "UUID": "reader", "token": "fixture-token", "roles": bson.A{"member"}, "userDataBootstrapHint": "hint"})
	insertContentRow(t, ctx, db, "user-infos", bson.M{"_id": "outcomes-profile", "uid": int64(7), "UUID": "reader", "username": "reader"})
	insertContentRow(t, ctx, db, "rbac-roles", bson.M{"_id": "outcomes-role", "roleName": "member", "apiPathPermissions": permissions})
	site := fixtures.StartWithConfig(t, "dev", db, map[string]string{"ADMISSION_ALLOWED_ORIGINS": contentOrigin, "CORS_ALLOWED_ORIGINS": contentOrigin})
	verify := func() {
		for _, collection := range []string{"blocklists", "feed-groups", "followings", "favorites", "browsing-histories", "video-upvotes", "video-downvotes"} {
			countContentRows(t, ctx, db, collection, bson.M{}, 0)
		}
	}
	return slices.Sorted(maps.Keys(cases)), func(t *testing.T, key string) wireResponse {
		r := cases[key]
		got := requestContent(t, site, r.method, r.path, r.body, "uid=7; uuid=reader; token=fixture-token; user-data-bootstrap-hint=hint", contentOrigin, nil)
		return stableWire(t, got.status, got.header, got.body)
	}, verify
}
