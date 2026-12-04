package compat_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

const neutralityReader = "uid=7; uuid=reader; token=fixture-token; user-data-bootstrap-hint=hint"

type neutralityContentSite struct {
	ctx  context.Context
	db   *mongo.Database
	site *fixtures.Server
}

func newNeutralityContentSite(t *testing.T, settings map[string]string) neutralityContentSite {
	t.Helper()
	ctx, db := mongotest.MongoDatabase(t, time.Minute)
	var permissions []string
	for route := range frozenRouteOwners() {
		_, path, _ := strings.Cut(route, " ")
		if strings.HasPrefix(path, "/video") || strings.HasPrefix(path, "/favorites") || strings.HasPrefix(path, "/history") {
			permissions = append(permissions, path)
		}
	}
	insertContentRow(t, ctx, db, "user-auths", bson.M{"_id": "reader-account", "uid": int64(7), "UUID": "reader", "token": "fixture-token", "roles": bson.A{"member"}, "userDataBootstrapHint": "hint"})
	insertContentRow(t, ctx, db, "user-infos", bson.M{"_id": "reader-profile", "uid": int64(7), "UUID": "reader", "username": "Reader"})
	insertContentRow(t, ctx, db, "rbac-roles", bson.M{"roleName": "member", "apiPathPermissions": permissions})
	if settings == nil {
		settings = map[string]string{}
	}
	settings["ADMISSION_ALLOWED_ORIGINS"] = contentOrigin
	settings["CORS_ALLOWED_ORIGINS"] = contentOrigin
	return neutralityContentSite{ctx, db, fixtures.StartWithConfig(t, "dev", db, settings)}
}

func (s neutralityContentSite) request(t *testing.T, method, path, body string) contentWire {
	t.Helper()
	return requestContent(t, s.site, method, path, body, neutralityReader, contentOrigin, nil)
}

func checkNeutralityContent(t *testing.T, got contentWire, body string) {
	t.Helper()
	body += "\n"
	gotWire := stableWire(t, got.status, got.header, got.body)
	want := wireResponse{Status: 200, Body: body, Header: http.Header{"Content-Type": {contentJSONType}, "Cache-Control": {"no-store"}, "Content-Length": {strconv.Itoa(len(body))}, "Access-Control-Allow-Origin": {contentOrigin}, "Access-Control-Allow-Credentials": {"true"}, "Vary": {"Origin"}}}
	if !reflect.DeepEqual(gotWire, want) {
		t.Fatalf("got %#v\nwant %#v", gotWire, want)
	}
}

func (s neutralityContentSite) row(t *testing.T, collection string, filter bson.M) bson.M {
	t.Helper()
	countContentRows(t, s.ctx, s.db, collection, filter, 1)
	var row bson.M
	if err := s.db.Collection(collection).FindOne(s.ctx, filter).Decode(&row); err != nil {
		t.Fatal(err)
	}
	return row
}

func TestNeutralityLibraryContentWire(t *testing.T) {
	s := newNeutralityContentSite(t, nil)
	t.Run("favorites", func(t *testing.T) {
		got := s.request(t, "POST", "/favorites/create", `{"favoritesTitle":"星","favoritesBio":"介绍"}`)
		row := s.row(t, "favorites", bson.M{"creator": 7, "favoritesId": 1, "favoritesTitle": "星", "favoritesBio": "介绍", "favoritesVisibility": -1, "editor": bson.A{}, "__v": 0})
		id := row["_id"].(bson.ObjectID).Hex()
		at := row["favoritesCreateDateTime"].(int64)
		if at <= 0 || row["createDateTime"] != at || row["editDateTime"] != at {
			t.Fatal(row)
		}
		shared := fmt.Sprintf(`"favoritesBio":"介绍","favoritesCreateDateTime":%d,"favoritesId":1,"favoritesTitle":"星","favoritesVisibility":-1`, at)
		checkNeutralityContent(t, got, fmt.Sprintf(`{"success":true,"message":"创建收藏夹成功","result":{"__v":0,"_id":%q,"createDateTime":%d,"creator":7,"editDateTime":%d,"editor":[],%s}}`, id, at, at, shared))
		checkNeutralityContent(t, s.request(t, "GET", "/favorites", ""), fmt.Sprintf(`{"success":true,"message":"获取收藏夹列表成功","result":[{"_id":%q,"creator":7,"editor":[],%s}]}`, id, shared))
	})
	t.Run("history", func(t *testing.T) {
		insertContentRow(t, s.ctx, s.db, "videos", bson.M{"videoId": 12, "uploaderId": 7, "uploaderUUID": "reader", "title": "星", "pendingReview": false})
		got := s.request(t, "POST", "/history/merge", `{"uuid":"reader","category":"video","id":"12","anchor":"0:15"}`)
		row := s.row(t, "browsing-histories", bson.M{"UUID": "reader", "uid": 7, "category": "video", "id": "12", "anchor": "0:15", "__v": 0})
		id := row["_id"].(bson.ObjectID).Hex()
		at := row["lastUpdateDateTime"].(int64)
		if at <= 0 || row["editDateTime"] != at {
			t.Fatal(row)
		}
		checkNeutralityContent(t, got, fmt.Sprintf(`{"success":true,"message":"更新或创建用户浏览历史成功","result":{"UUID":"reader","__v":0,"_id":%q,"anchor":"0:15","category":"video","editDateTime":%d,"id":"12","lastUpdateDateTime":%d,"uid":7}}`, id, at, at))
		checkNeutralityContent(t, s.request(t, "GET", "/history/filter", ""), fmt.Sprintf(`{"success":true,"message":"获取用户浏览历史成功","result":[{"_id":%q,"anchor":"0:15","category":"video","id":12,"lastUpdateDateTime":%d,"title":"星","uid":7,"uploader":"Reader","uploaderId":7,"videoId":12}]}`, id, at))
	})
}

func TestNeutralityVideoInteractionWire(t *testing.T) {
	s := newNeutralityContentSite(t, nil)
	insertContentRow(t, s.ctx, s.db, "videos", bson.M{"_id": "movie", "videoId": 9, "uploaderUUID": "reader", "uploaderId": 7, "title": "星", "pendingReview": false})
	t.Run("votes", func(t *testing.T) {
		for _, v := range []struct{ direction, field, label string }{{"upvote", "videoUpvoteCount", "点赞"}, {"downvote", "videoDownvoteCount", "点踩"}} {
			path := "/video/" + v.direction
			for _, a := range []struct {
				method, suffix, prefix string
				count                  int64
			}{{"POST", "", "", 1}, {"DELETE", "/cancel", "取消", 0}} {
				got := s.request(t, a.method, path+a.suffix, `{"videoId":9}`)
				checkNeutralityContent(t, got, fmt.Sprintf(`{"success":true,"message":"%s视频%s成功","%s":%d}`, a.prefix, v.label, v.field, a.count))
				countContentRows(t, s.ctx, s.db, "video-"+v.direction+"s", bson.M{"videoId": 9, "uid": 7, "invalidFlag": false}, a.count)
			}
		}
	})
	t.Run("danmaku", func(t *testing.T) {
		const input = `{"videoId":9,"time":1.25,"text":"hello","color":"Aa09","fontSize":"small","mode":"rtl","enableRainbow":false}`
		got := s.request(t, "POST", "/video/danmaku/emit", input)
		row := s.row(t, "danmakus", bson.M{"videoId": 9, "uid": 7, "UUID": "reader", "text": "hello", "time": 1.25, "color": "Aa09", "fontSize": "small", "mode": "rtl", "enableRainbow": false})
		checkNeutralityContent(t, got, `{"success":true,"message":"弹幕发送成功！","danmaku":`+input+`}`)
		checkNeutralityContent(t, s.request(t, "GET", "/video/danmaku?videoId=9", ""), fmt.Sprintf(`{"success":true,"message":"获取弹幕列表成功","danmaku":[{"UUID":"reader","_id":%q,"color":"Aa09","editDateTime":%d,"enableRainbow":false,"fontSize":"small","isBlockedByOther":false,"mode":"rtl","text":"hello","time":1.25,"uid":7,"uuid":"reader","videoId":9}]}`, row["_id"].(bson.ObjectID).Hex(), row["editDateTime"]))
	})
	t.Run("unresolved comment sender", func(t *testing.T) {
		insertContentRow(t, s.ctx, s.db, "user-auths", bson.M{"_id": "orphan-account", "uid": 8, "UUID": "orphan", "email": "orphan@example.test", "emailLowerCase": "orphan@example.test", "token": "orphan-token", "roles": bson.A{"member"}})
		got := requestContent(t, s.site, "POST", "/video/comment/emit", `{"videoId":9,"text":"unresolved"}`, "uid=8; uuid=orphan; token=orphan-token", contentOrigin, nil)
		checkNeutralityContent(t, got, `{"success":false,"message":"视频评论发送成功，请尝试刷新页面"}`)
		countContentRows(t, s.ctx, s.db, "video-comments", bson.M{"text": "unresolved"}, 0)
		countContentRows(t, s.ctx, s.db, "sequence-values", bson.M{"_id": "KVID-9"}, 0)
	})
	t.Run("comment", func(t *testing.T) {
		for index, remove := range []string{"deleteSelfComment", "adminDeleteComment"} {
			floor := index + 1
			route := fmt.Sprintf("9.%d", floor)
			got := s.request(t, "POST", "/video/comment/emit", `{"videoId":9,"text":"hello"}`)
			row := s.row(t, "video-comments", bson.M{"uid": 7, "UUID": "reader", "videoId": 9, "commentRoute": route, "commentIndex": floor, "text": "hello", "upvoteCount": 0, "downvoteCount": 0})
			id := row["_id"].(bson.ObjectID).Hex()
			at := row["editDateTime"].(int64)
			if at <= 0 || row["emitTime"] != at {
				t.Fatal(row)
			}
			front := fmt.Sprintf(`{"UUID":"reader","_id":%q,"commentIndex":%d,"commentRoute":%q,"downvoteCount":0,"editDateTime":%d,"emitTime":%d,`, id, floor, route, at, at)
			tail := `"subCommentsCount":0,"text":"hello","uid":7,"upvoteCount":0,"userInfo":{"username":"Reader"},"videoId":9}`
			checkNeutralityContent(t, got, `{"success":true,"message":"视频评论发送成功！","videoComment":`+front+`"isDownvote":false,"isUpvote":false,"subComments":[],`+tail+`}`)
			checkNeutralityContent(t, s.request(t, "GET", "/video/comment?videoId=9&page=1", ""), `{"success":true,"message":"获取视频评论列表成功","videoCommentList":[`+front+`"isBlockedByOther":false,"isDownvote":false,"isUpvote":false,`+tail+`],"videoCommentCount":1}`)
			if index == 0 {
				payload := fmt.Sprintf(`{"videoId":9,"id":%q}`, id)
				for _, dir := range []string{"upvote", "downvote"} {
					for _, a := range []struct {
						method, suffix string
						count          int64
					}{{"POST", "", 1}, {"DELETE", "/cancel", 0}} {
						got := s.request(t, a.method, "/video/comment/"+dir+a.suffix, payload)
						checkNeutralityContent(t, got, `{"success":true,"message":"评论投票更新成功"}`)
						countContentRows(t, s.ctx, s.db, "video-comment-"+dir+"s", bson.M{"commentId": id, "uid": 7, "invalidFlag": false, "deleteFlag": false}, a.count)
						countContentRows(t, s.ctx, s.db, "video-comments", bson.M{"commentRoute": route, dir + "Count": a.count}, 1)
					}
				}
			}
			got = s.request(t, "DELETE", "/video/comment/"+remove, fmt.Sprintf(`{"videoId":9,"commentRoute":%q}`, route))
			label := ""
			if index == 1 {
				label = "管理员"
			}
			checkNeutralityContent(t, got, `{"success":true,"message":"`+label+`删除视频评论成功"}`)
			countContentRows(t, s.ctx, s.db, "video-comments", bson.M{"commentRoute": route}, 0)
			countContentRows(t, s.ctx, s.db, "removed-video-comments", bson.M{"commentRoute": route, "_operatorUUID_": "reader", "_operatorUid_": 7, "text": "hello"}, 1)
		}
	})
}

func TestNeutralityVideoReadWire(t *testing.T) {
	var searches atomic.Int32
	index := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		var query struct {
			Query struct {
				Term struct {
					Keyword string `json:"query"`
				} `json:"query_string"`
			} `json:"query"`
		}
		if err != nil || json.Unmarshal(raw, &query) != nil || r.Method != "POST" || r.URL.Path != "/videos/_search" {
			t.Error("invalid search request")
			http.Error(w, "invalid", 400)
			return
		}
		searches.Add(1)
		switch query.Query.Term.Keyword {
		case "star":
			io.WriteString(w, `{"hits":{"hits":[{"_source":{"kvid":9}}]}}`)
		case "offline":
			http.Error(w, "offline", 503)
		default:
			t.Error("unexpected keyword")
			http.Error(w, "invalid", 400)
		}
	}))
	t.Cleanup(index.Close)
	s := newNeutralityContentSite(t, map[string]string{"ELASTICSEARCH_CLUSTER_HOST": index.URL, "ELASTICSEARCH_ADMIN_USERNAME": "local", "ELASTICSEARCH_ADMIN_PASSWORD": "local", "ELASTICSEARCH_VIDEO_INDEX": "videos"})
	insertContentRow(t, s.ctx, s.db, "videos", bson.M{"_id": "public", "videoId": 9, "uploaderUUID": "reader", "uploaderId": 7, "title": "星", "pendingReview": false, "videoTagList": bson.A{bson.M{"tagId": 51}}})
	insertContentRow(t, s.ctx, s.db, "videos", bson.M{"_id": "pending", "videoId": 10, "uploaderUUID": "reader", "uploaderId": 7, "title": "待", "pendingReview": true})
	tagID, _ := bson.ObjectIDFromHex("123456789012345678901234")
	insertContentRow(t, s.ctx, s.db, "video-tags", bson.M{"_id": tagID, "tagId": 51, "tagNameList": bson.A{bson.M{"lang": "en", "tagName": bson.A{bson.M{"name": "star", "isDefault": true}}}}})
	const tag = `[{"_id":"123456789012345678901234","tagId":51,"tagNameList":[{"lang":"en","tagName":[{"name":"star","isDefault":true}]}]}]`
	for _, tc := range []struct{ method, path, input, expected string }{
		{"GET", "/video/exists?videoId=9", "", `{"success":true,"message":"视频存在","exist":true}`},
		{"GET", "/video/home", "", `{"success":true,"message":"获取首页视频成功","videosCount":1,"videos":[{"_id":"public","isBlockedByOther":false,"title":"星","uploader":"Reader","uploaderId":7,"videoId":9}]}`},
		{"GET", "/video/user?uid=7", "", `{"success":true,"message":"根据 UID 获取视频成功","videosCount":1,"videos":[{"_id":"public","title":"星","uploaderId":7,"videoId":9}],"isBlocked":false,"isBlockedByOther":false,"isHidden":false}`},
		{"GET", "/video/pending", "", `{"success":true,"message":"获取待审核视频成功","videosCount":1,"videos":[{"_id":"pending","id":"pending","title":"待","uploader":"Reader","uploaderId":7,"uploaderInfo":{"UUID":"reader","_id":"reader-profile","id":"reader-profile","uid":7,"username":"Reader"},"videoId":10}]}`},
		{"POST", "/video/search/tag", `{"tagId":[51]}`, `{"success":true,"message":"通过 TAG ID 搜索视频成功","videosCount":1,"videos":[{"_id":"public","title":"星","uploaderId":7,"uploaderInfo":{"UUID":"reader","_id":"reader-profile","uid":7,"username":"Reader"},"videoId":9,"videoTagList":[{"tagId":51}]}]}`},
		{"GET", "/video/search?keyword=star", "", `{"success":true,"message":"使用关键字搜索视频成功","videosCount":1,"videos":[{"title":"星","uploader":"Reader","uploaderId":7,"videoId":9}]}`},
		{"GET", "/video/search?keyword=offline", "", `{"success":false,"message":"使用关键字搜索视频失败，搜索失败","videosCount":0,"videos":[]}`},
		{"GET", "/video/tag/search?tagName=star", "", `{"success":true,"message":"搜索视频 TAG 成功","result":` + tag + `}`},
		{"POST", "/video/tag/get", `{"tagId":[51]}`, `{"success":true,"message":"获取视频 TAG 成功","result":` + tag + `}`},
	} {
		t.Run(tc.path, func(t *testing.T) { checkNeutralityContent(t, s.request(t, tc.method, tc.path, tc.input), tc.expected) })
	}
	if searches.Load() != 2 {
		t.Fatalf("upstream searches: %d", searches.Load())
	}
}
