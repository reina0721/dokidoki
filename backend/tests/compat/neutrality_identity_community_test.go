package compat_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

const neutralityOwner = "uid=1; uuid=alice; token=active-alice"

type communitySite struct {
	db   *mongo.Database
	site *fixtures.Server
}

func newCommunitySite(t *testing.T, config map[string]string, permissions ...string) communitySite {
	t.Helper()
	ctx, db := mongotest.MongoDatabase(t, 0)
	for i, name := range []string{"alice", "bob"} {
		insertContentRow(t, ctx, db, "user-auths", bson.M{"_id": "account-" + name, "uid": i + 1, "UUID": name, "token": "active-" + name, "email": name + "@example.test", "emailLowerCase": name + "@example.test", "roles": bson.A{"member"}})
		insertContentRow(t, ctx, db, "user-infos", bson.M{"_id": "profile-" + name, "uid": i + 1, "UUID": name, "username": name})
	}
	if len(permissions) > 0 {
		insertContentRow(t, ctx, db, "rbac-roles", bson.M{"roleName": "member", "apiPathPermissions": permissions})
	}
	if config == nil {
		config = map[string]string{}
	}
	config["CORS_ALLOWED_ORIGINS"] = contentOrigin
	config["ADMISSION_ALLOWED_ORIGINS"] = contentOrigin
	return communitySite{db, fixtures.StartWithConfig(t, "dev", db, config)}
}

func (s communitySite) read(t *testing.T, method, path, body, cookie string) string {
	t.Helper()
	got := requestContent(t, s.site, method, path, body, cookie, contentOrigin, nil)
	checkNeutralityIdentityHeaders(t, got, nil)
	return got.body
}

// Date varies across requests. stableWire validates its presence and HTTP date syntax.
func checkNeutralityIdentityHeaders(t *testing.T, got contentWire, cookies []string) {
	t.Helper()
	observed := stableWire(t, got.status, got.header, got.body)
	want := http.Header{
		"Cache-Control": {"no-store"}, "Content-Type": {contentJSONType},
		"Content-Length": {strconv.Itoa(len(got.body))}, "Vary": {"Origin"},
		"Access-Control-Allow-Origin": {contentOrigin}, "Access-Control-Allow-Credentials": {"true"},
	}
	if len(cookies) != 0 {
		want["Set-Cookie"] = cookies
	}
	if got.status != 200 || !reflect.DeepEqual(observed.Header, want) {
		t.Fatalf("unexpected status or stable headers: status=%d", got.status)
	}
}

func (s communitySite) check(t *testing.T, method, path, body, cookie, want string) {
	t.Helper()
	checkAdminEntity(t, s.read(t, method, path, body, cookie), want)
}

func (s communitySite) row(t *testing.T, collection string, match bson.M, out any) {
	t.Helper()
	if err := s.db.Collection(collection).FindOne(t.Context(), match).Decode(out); err != nil {
		t.Fatalf("read committed %s: %v", collection, err)
	}
}

func TestNeutralityCommunityBlockingWire(t *testing.T) {
	s := newCommunitySite(t, nil)
	insertContentRow(t, t.Context(), s.db, "video-tags", bson.M{"_id": "wire-tag", "tagId": 3})
	for _, tc := range []struct{ path, kind, value, input, add, remove, duplicate, absent string }{
		{"user", "block", "bob", `{"blockUid":2}`, "屏蔽用户", "取消屏蔽用户", "该用户已经被你屏蔽", "用户未被屏蔽"},
		{"hideuser", "hide", "bob", `{"hideUid":2}`, "隐藏用户", "显示用户", "用户已被隐藏", "用户未被隐藏"},
		{"tag", "tag", "3", `{"tagId":3}`, "屏蔽标签", "取消屏蔽标签", "该标签已经被你屏蔽", "标签未被屏蔽"},
		{"keyword", "keyword", "old", `{"blockKeyword":"old"}`, "屏蔽关键词", "取消屏蔽关键词", "该关键词已经被你屏蔽", "关键词未被屏蔽"},
		{"regex", "regex", "^old", `{"blockRegex":"^old"}`, "添加正则表达式", "删除正则表达式", "正则表达式已存在", "正则表达式未被屏蔽"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			extra := ""
			if tc.kind == "regex" {
				extra = `,"unsafeRegex":false`
			}
			add := "/block/" + tc.path
			del := "/block/delete/" + tc.path
			s.check(t, "POST", add, tc.input, neutralityOwner, fmt.Sprintf(`{"success":true,"message":"%s成功"%s}`, tc.add, extra))
			s.check(t, "POST", add, tc.input, neutralityOwner, fmt.Sprintf(`{"success":false,"message":"%s失败，%s"%s}`, tc.add, tc.duplicate, extra))
			match := bson.M{"operatorUUID": "alice", "operatorUid": 1, "type": tc.kind, "value": tc.value}
			var record struct {
				ID      bson.ObjectID `bson:"_id"`
				Created int64         `bson:"createDateTime"`
			}
			s.row(t, "blocklists", match, &record)
			if record.Created <= 0 || record.ID.IsZero() {
				t.Fatal("missing committed rule identity or creation time")
			}
			row := fmt.Sprintf(`{"_id":"%s","createDateTime":%d`, record.ID.Hex(), record.Created)
			if tc.kind == "tag" {
				row += `,"tag":{"_id":"wire-tag","tagId":3}`
			}
			row += fmt.Sprintf(`,"type":"%s"`, tc.kind)
			if tc.kind == "block" || tc.kind == "hide" {
				row += `,"uid":2,"username":"bob"`
			}
			row += fmt.Sprintf(`,"value":"%s"}`, tc.value)
			s.check(t, "GET", "/block/list?type="+tc.kind+"&page=1&pageSize=1", "", neutralityOwner, `{"success":true,"message":"获取黑名单成功","blocklistCount":1,"result":[`+row+`]}`)
			s.check(t, "DELETE", del, tc.input, neutralityOwner, fmt.Sprintf(`{"success":true,"message":"%s成功"}`, tc.remove))
			s.check(t, "DELETE", del, tc.input, neutralityOwner, fmt.Sprintf(`{"success":false,"message":"%s失败，%s"}`, tc.remove, tc.absent))
			countContentRows(t, t.Context(), s.db, "blocklists", match, 0)
			match["_id"] = record.ID
			match["_operatorUUID_"] = "alice"
			countContentRows(t, t.Context(), s.db, "unblocklists", match, 1)
		})
	}
	insertContentRow(t, t.Context(), s.db, "blocklists", bson.M{"operatorUUID": "alice", "type": "tag", "value": "cannot-convert"})
	s.check(t, "GET", "/block/list?type=tag", "", neutralityOwner, `{"success":false,"message":"获取黑名单失败，查询数据失败"}`)
}

func TestNeutralityCommunityRelationshipsWire(t *testing.T) {
	s := newCommunitySite(t, nil, "/feed/following")
	const input = `{"followingUid":2}`
	const removal = `{"unfollowingUid":2}`
	s.check(t, "POST", "/feed/following", input, neutralityOwner, `{"success":true,"message":"关注用户成功！"}`)
	s.check(t, "POST", "/feed/following", input, neutralityOwner, `{"success":false,"message":"关注用户失败，用户已被关注。"}`)
	match := bson.M{"followerUuid": "alice", "followingUuid": "bob"}
	var row struct {
		ID      bson.ObjectID `bson:"_id"`
		Created int64         `bson:"followingCreateTime"`
	}
	s.row(t, "followings", match, &row)
	if row.ID.IsZero() || row.Created <= 0 {
		t.Fatal("missing committed edge")
	}
	for _, list := range []struct {
		path, label, name string
		uid               int
	}{
		{"/feed/following/list?targetUid=1&page=1", "关注", "bob", 2},
		{"/feed/follower/list?targetUid=2&page=1", "粉丝", "alice", 1},
	} {
		s.check(t, "GET", list.path, "", neutralityOwner, fmt.Sprintf(`{"success":true,"message":"获取%s列表成功","totalCount":1,"result":[{"_id":"%s","followingCreateTime":%d,"uid":%d,"username":"%s"}]}`, list.label, row.ID.Hex(), row.Created, list.uid, list.name))
	}
	s.check(t, "GET", "/feed/stats?targetUid=2", "", "", `{"success":true,"message":"获取关注统计成功","followingCount":0,"followerCount":1}`)
	// Force the archive insert to fail inside the transaction.
	insertContentRow(t, t.Context(), s.db, "unfollowings", bson.M{"_id": row.ID})
	s.check(t, "POST", "/feed/unfollowing", removal, neutralityOwner, `{"success":false,"message":"取消关注用户失败，记录处理失败。"}`)
	countContentRows(t, t.Context(), s.db, "followings", match, 1)
	if _, err := s.db.Collection("unfollowings").DeleteOne(t.Context(), bson.M{"_id": row.ID}); err != nil {
		t.Fatal(err)
	}
	s.check(t, "POST", "/feed/unfollowing", removal, neutralityOwner, `{"success":true,"message":"取消关注用户成功！"}`)
	s.check(t, "POST", "/feed/unfollowing", removal, neutralityOwner, `{"success":false,"message":"取消关注用户失败，读取关注数据失败。"}`)
	countContentRows(t, t.Context(), s.db, "followings", match, 0)
	match["_id"] = row.ID
	match["unfollowingReasonType"] = "normal"
	countContentRows(t, t.Context(), s.db, "unfollowings", match, 1)
}

func TestNeutralityCommunityFeedGroupsWire(t *testing.T) {
	signed := make(chan string, 1)
	signer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(4096); err != nil {
			t.Error(err)
			http.Error(w, "bad form", 400)
			return
		}
		select {
		case signed <- r.FormValue("id"):
		default:
			t.Error("duplicate group-cover signing request")
			http.Error(w, "duplicate", http.StatusConflict)
			return
		}
		fmt.Fprint(w, `{"success":true,"result":{"uploadURL":"https://upload.example.test/group"}}`)
	}))
	defer signer.Close()
	s := newCommunitySite(t, map[string]string{"CF_IMAGES_ENDPOINT_URL": signer.URL, "CF_IMAGES_TOKEN": "local"}, "/feed/createFeedGroup", "/feed/addNewUid2FeedGroup", "/feed/createOrEditFeedGroupInfo")
	const base = "/feed/"
	s.check(t, "POST", base+"createFeedGroup", `{"feedGroupName":"Test","withUidList":[2,2]}`, neutralityOwner, `{"success":true,"message":"创建动态分组成功。","tooManyUidInOnce":false}`)
	var group struct {
		ID      bson.ObjectID `bson:"_id"`
		UUID    string        `bson:"feedGroupUuid"`
		Created int64         `bson:"createDateTime"`
		Edited  int64         `bson:"editDateTime"`
		Name    string        `bson:"feedGroupName"`
		Members []string      `bson:"uuidList"`
	}
	match := bson.M{"feedGroupCreatorUuid": "alice", "feedGroupName": "Test"}
	s.row(t, "feed-groups", match, &group)
	if group.ID.IsZero() || len(group.UUID) != 36 || group.Created <= 0 {
		t.Fatal("missing committed group")
	}
	match = bson.M{"feedGroupUuid": group.UUID}
	groupBody := fmt.Sprintf(`{"feedGroupUuid":"%s"}`, group.UUID)
	groupJSON := func(name, members string, full bool) string {
		t.Helper()
		s.row(t, "feed-groups", match, &group)
		stored, err := json.Marshal(group.Members)
		if err != nil || string(stored) != members || group.Name != name {
			t.Fatal("committed feed group name or members differ")
		}
		ver, review := "", ""
		if full {
			ver = `"__v":0,`
			review = `,"isUpdatedAfterReview":true`
		}
		return fmt.Sprintf(`{%s"_id":"%s","createDateTime":%d,"customCover":"","editDateTime":%d,"feedGroupCreatorUuid":"alice","feedGroupName":"%s","feedGroupUuid":"%s"%s,"uuidList":%s}`, ver, group.ID.Hex(), group.Created, group.Edited, name, group.UUID, review, members)
	}
	s.check(t, "GET", base+"getFeedGroupList", "", neutralityOwner, `{"success":true,"message":"获取动态分组成功","result":[`+groupJSON("Test", `["bob"]`, false)+`]}`)
	for _, step := range []struct{ action, fields, body, name, members string }{
		{"addNewUid2FeedGroup", `"message":"向一个动态分组中添加新的 UID成功","tooManyUidInOnce":false,"isOverload":false`, `"uidList":[1]`, "Test", `["alice","bob"]`},
		{"removeUidFromFeedGroup", `"message":"从一个动态分组中移除 UID成功","tooManyUidInOnce":false`, `"uidList":[2]`, "Test", `["alice"]`},
		{"createOrEditFeedGroupInfo", `"message":"创建或更新动态分组信息成功"`, `"feedGroupName":"Reviewed"`, "Reviewed", `["alice"]`},
	} {
		raw := s.read(t, "POST", base+step.action, fmt.Sprintf(`{"feedGroupUuid":"%s",%s}`, group.UUID, step.body), neutralityOwner)
		checkAdminEntity(t, raw, `{"success":true,`+step.fields+`,"feedGroupResult":`+groupJSON(step.name, step.members, true)+`}`)
	}
	raw := s.read(t, "GET", base+"getFeedGroupCoverUploadSignedUrl", "", neutralityOwner)
	select {
	case id := <-signed:
		countContentRows(t, t.Context(), s.db, "media-asset-reservations", bson.M{"name": id, "owner": "alice", "purpose": "group-cover", "status": "issued"}, 1)
		if !strings.HasPrefix(id, "feed-group-cover-alice-") {
			t.Fatal("wrong signed group owner")
		}
		checkAdminEntity(t, raw, fmt.Sprintf(`{"success":true,"message":"获取用于上传动态分组封面图的预签名 URL 成功","result":{"fileName":"%s","signedUrl":"https://upload.example.test/group"}}`, id))
	default:
		t.Fatal("missing signing request")
	}
	s.check(t, "POST", base+"addNewUid2FeedGroup", `{"feedGroupUuid":"missing","uidList":[2]}`, neutralityOwner, `{"success":false,"message":"向一个动态分组中添加新的 UID失败，更新的动态列表不存在或者不是由当前用户创建","tooManyUidInOnce":false,"isOverload":false}`)
	s.check(t, "DELETE", base+"deleteFeedGroup", groupBody, neutralityOwner, `{"success":true,"message":"删除动态分组成功"}`)
	countContentRows(t, t.Context(), s.db, "feed-groups", match, 0)
}
