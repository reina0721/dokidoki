package compat_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/datamaintain"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type seededUser struct {
	accountID string
	uid       int64
	username  string
	token     string
}

func sha256Hex(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func seedUserWithSession(t *testing.T, ctx context.Context, db *mongo.Database, uid int64, roles []string) seededUser {
	t.Helper()
	now := time.Now().UnixMilli()
	accountID := fmt.Sprintf("0194a1b0-7c42-7000-8a10-%012d", uid)
	username := fmt.Sprintf("user_%d", uid)
	email := fmt.Sprintf("user_%d@example.test", uid)
	rawToken := fmt.Sprintf("tok-%d-%d", uid, now)
	sessionID := fmt.Sprintf("0194a1b0-7c42-7000-8b20-%012d", uid)

	if roles == nil {
		roles = []string{"user"}
	}
	if _, err := db.Collection("user-auths").InsertOne(ctx, bson.M{
		"UUID":           accountID,
		"uid":            uid,
		"email":          email,
		"emailLowerCase": email,
		"passwordHash":   "$argon2id$v=19$m=65536,t=3,p=2$invalid$invalid",
		"roles":          roles,
		"createDateTime": now,
		"editDateTime":   now,
	}); err != nil {
		t.Fatalf("seed user-auths uid=%d: %v", uid, err)
	}
	if _, err := db.Collection("user-infos").InsertOne(ctx, bson.M{
		"UUID":           accountID,
		"uid":            uid,
		"username":       username,
		"userNickname":   "Nick " + username,
		"avatar":         "avatar-default",
		"createDateTime": now,
		"editDateTime":   now,
	}); err != nil {
		t.Fatalf("seed user-infos uid=%d: %v", uid, err)
	}
	if _, err := db.Collection("user-settings").InsertOne(ctx, bson.M{
		"UUID":           accountID,
		"uid":            uid,
		"locale":         "en",
		"timezone":       "UTC",
		"unitSystem":     "metric",
		"privacy":        bson.M{},
		"createDateTime": now,
		"editDateTime":   now,
	}); err != nil {
		t.Fatalf("seed user-settings uid=%d: %v", uid, err)
	}
	exp := time.Now().Add(24 * time.Hour)
	if _, err := db.Collection("user_sessions").InsertOne(ctx, bson.M{
		"sessionId":     sessionID,
		"accountId":     accountID,
		"uid":           uid,
		"tokenHash":     sha256Hex(rawToken),
		"userAgent":     "compat-test",
		"createdAt":     now,
		"lastSeenAt":    now,
		"expiresAt":     exp.UnixMilli(),
		"expiresAtDate": exp,
	}); err != nil {
		t.Fatalf("seed user_sessions uid=%d: %v", uid, err)
	}
	return seededUser{accountID: accountID, uid: uid, username: username, token: rawToken}
}

func seedPublishedVideo(t *testing.T, ctx context.Context, db *mongo.Database, author seededUser, videoID int64, title string, uploadedAt int64) string {
	t.Helper()
	videoUUID := fmt.Sprintf("0194a1b0-7c42-7000-8c30-%012d", videoID)
	if _, err := db.Collection("videos").InsertOne(ctx, bson.M{
		"videoUuid":     videoUUID,
		"videoId":       videoID,
		"pendingReview": false,
		"status":        "published",
		"title":         title,
		"description":   "description for " + title,
		"image":         "cover-key",
		"videoCategory": "tech",
		"copyright":     "original",
		"duration":      120.0,
		"tagIds":        bson.A{},
		"videoPart": bson.A{
			bson.M{"id": 1, "videoPartTitle": "P1", "link": "part-1", "duration": 120.0},
		},
		"uploaderUUID": author.accountID,
		"uploaderId":   author.uid,
		"watchedCount": int64(0),
		"uploadDate":   uploadedAt,
		"editDateTime": uploadedAt,
	}); err != nil {
		t.Fatalf("seed video %d: %v", videoID, err)
	}
	return videoUUID
}

func doJSON(t *testing.T, srv *fixtures.Server, method, path, bearer string, payload any, extraHeaders map[string]string) (int, http.Header, map[string]any) {
	t.Helper()
	var body io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(t.Context(), method, srv.URL+path, body)
	if err != nil {
		t.Fatal(err)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	for k, v := range extraHeaders {
		req.Header.Set(k, v)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("%s %s failed: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &parsed)
	}
	return resp.StatusCode, resp.Header, parsed
}

// TestPhase1ConcurrentCommentsFloorAndVoteCounters verifies lock-free comment floor
// allocation (zero WriteConflict storms), atomic non-negative video/comment vote
// counters matching detail counts, uploader comment delete, and danmaku deletion.
func TestPhase1ConcurrentCommentsFloorAndVoteCounters(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 60*time.Second)
	srv := fixtures.Start(t, "dev", db)

	author := seedUserWithSession(t, ctx, db, 100, nil)
	const workers = 50
	users := make([]seededUser, workers)
	for i := 0; i < workers; i++ {
		users[i] = seedUserWithSession(t, ctx, db, int64(200+i), nil)
	}
	videoUUID := seedPublishedVideo(t, ctx, db, author, 1001, "Hot Concurrent Video", time.Now().UnixMilli())

	// 1. 50 concurrent comment creations -> zero conflicts, 50 unique floors 1..50.
	start := make(chan struct{})
	var wg sync.WaitGroup
	var mu sync.Mutex
	floors := make([]int64, 0, workers)
	commentIDs := make([]string, 0, workers)
	var commentErrs []string

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(u seededUser, idx int) {
			defer wg.Done()
			<-start
			status, _, body := doJSON(t, srv, http.MethodPost, "/api/v1/videos/1001/comments", u.token, map[string]any{
				"text": fmt.Sprintf("concurrent comment #%d", idx),
			}, nil)
			mu.Lock()
			defer mu.Unlock()
			if status != http.StatusCreated {
				commentErrs = append(commentErrs, fmt.Sprintf("worker %d status=%d body=%v", idx, status, body))
				return
			}
			data := body["data"].(map[string]any)
			floors = append(floors, int64(data["floor"].(float64)))
			commentIDs = append(commentIDs, data["commentId"].(string))
		}(users[i], i)
	}
	close(start)
	wg.Wait()
	if len(commentErrs) > 0 {
		t.Fatalf("concurrent comments failed (%d): %v", len(commentErrs), commentErrs[:min(5, len(commentErrs))])
	}
	slices.Sort(floors)
	for i := 0; i < workers; i++ {
		if floors[i] != int64(i+1) {
			t.Fatalf("expected strict floors 1..%d, got mismatch at index %d: %v", workers, i, floors)
		}
	}

	// 2. 50 concurrent vote mutations (up, flip to down, remove) on video 1001 and comment #1.
	targetCommentID := commentIDs[0]
	voteStart := make(chan struct{})
	var voteErrs []string
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(u seededUser, idx int) {
			defer wg.Done()
			<-voteStart
			// Everyone casts initial upvote on video and comment.
			if st, _, body := doJSON(t, srv, http.MethodPut, "/api/v1/videos/1001/vote", u.token, map[string]string{"direction": "up"}, nil); st != http.StatusOK {
				mu.Lock()
				voteErrs = append(voteErrs, fmt.Sprintf("video up %d: %d %v", idx, st, body))
				mu.Unlock()
				return
			}
			if st, _, body := doJSON(t, srv, http.MethodPut, "/api/v1/comments/"+targetCommentID+"/vote", u.token, map[string]string{"direction": "up"}, nil); st != http.StatusOK {
				mu.Lock()
				voteErrs = append(voteErrs, fmt.Sprintf("comment up %d: %d %v", idx, st, body))
				mu.Unlock()
				return
			}
			switch idx % 3 {
			case 1:
				// Flip to downvote.
				if st, _, body := doJSON(t, srv, http.MethodPut, "/api/v1/videos/1001/vote", u.token, map[string]string{"direction": "down"}, nil); st != http.StatusOK {
					mu.Lock()
					voteErrs = append(voteErrs, fmt.Sprintf("video flip %d: %d %v", idx, st, body))
					mu.Unlock()
				}
				if st, _, body := doJSON(t, srv, http.MethodPut, "/api/v1/comments/"+targetCommentID+"/vote", u.token, map[string]string{"direction": "down"}, nil); st != http.StatusOK {
					mu.Lock()
					voteErrs = append(voteErrs, fmt.Sprintf("comment flip %d: %d %v", idx, st, body))
					mu.Unlock()
				}
			case 2:
				// Remove vote completely.
				if st, _, body := doJSON(t, srv, http.MethodDelete, "/api/v1/videos/1001/vote", u.token, nil, nil); st != http.StatusNoContent {
					mu.Lock()
					voteErrs = append(voteErrs, fmt.Sprintf("video del %d: %d %v", idx, st, body))
					mu.Unlock()
				}
				if st, _, body := doJSON(t, srv, http.MethodDelete, "/api/v1/comments/"+targetCommentID+"/vote", u.token, nil, nil); st != http.StatusNoContent {
					mu.Lock()
					voteErrs = append(voteErrs, fmt.Sprintf("comment del %d: %d %v", idx, st, body))
					mu.Unlock()
				}
			}
		}(users[i], i)
	}
	close(voteStart)
	wg.Wait()
	if len(voteErrs) > 0 {
		t.Fatalf("concurrent votes failed (%d): %v", len(voteErrs), voteErrs[:min(5, len(voteErrs))])
	}

	// Verify pre-aggregated video-vote-counters matches CountDocuments on video-votes.
	wantVideoUp, err := db.Collection("video-votes").CountDocuments(ctx, bson.M{"videoUuid": videoUUID, "direction": "up"})
	if err != nil {
		t.Fatal(err)
	}
	wantVideoDown, err := db.Collection("video-votes").CountDocuments(ctx, bson.M{"videoUuid": videoUUID, "direction": "down"})
	if err != nil {
		t.Fatal(err)
	}
	var videoCounter struct {
		Up   int64 `bson:"upvotes"`
		Down int64 `bson:"downvotes"`
	}
	if err := db.Collection("video-vote-counters").FindOne(ctx, bson.M{"_id": videoUUID}).Decode(&videoCounter); err != nil {
		t.Fatalf("read video-vote-counters: %v", err)
	}
	if videoCounter.Up != wantVideoUp || videoCounter.Down != wantVideoDown || videoCounter.Up < 0 || videoCounter.Down < 0 {
		t.Fatalf("video-vote-counters mismatch: got (%d,%d) want (%d,%d)", videoCounter.Up, videoCounter.Down, wantVideoUp, wantVideoDown)
	}

	// Verify comment vote counters match CountDocuments on video-comment-votes.
	wantCmtUp, err := db.Collection("video-comment-votes").CountDocuments(ctx, bson.M{"commentId": targetCommentID, "direction": "up"})
	if err != nil {
		t.Fatal(err)
	}
	wantCmtDown, err := db.Collection("video-comment-votes").CountDocuments(ctx, bson.M{"commentId": targetCommentID, "direction": "down"})
	if err != nil {
		t.Fatal(err)
	}
	var cmtDoc struct {
		Up   int64 `bson:"upvotes"`
		Down int64 `bson:"downvotes"`
	}
	if err := db.Collection("video-comments").FindOne(ctx, bson.M{"commentId": targetCommentID}).Decode(&cmtDoc); err != nil {
		t.Fatalf("read video-comments: %v", err)
	}
	if cmtDoc.Up != wantCmtUp || cmtDoc.Down != wantCmtDown || cmtDoc.Up < 0 || cmtDoc.Down < 0 {
		t.Fatalf("comment vote counter mismatch: got (%d,%d) want (%d,%d)", cmtDoc.Up, cmtDoc.Down, wantCmtUp, wantCmtDown)
	}

	// 3. Video uploader can delete another user's comment on their video.
	if st, _, body := doJSON(t, srv, http.MethodDelete, "/api/v1/comments/"+commentIDs[1], author.token, nil, nil); st != http.StatusNoContent {
		t.Fatalf("uploader delete comment failed: status=%d body=%v", st, body)
	}

	// 4. Danmaku post -> sender withdraw & uploader delete -> archived in removed-danmakus.
	st, _, dm1 := doJSON(t, srv, http.MethodPost, "/api/v1/videos/1001/danmaku", users[0].token, map[string]any{
		"timeSeconds": 12.5, "text": "hello danmaku 1", "color": "#FFFFFF", "mode": "scroll", "fontSize": "medium",
	}, nil)
	if st != http.StatusCreated {
		t.Fatalf("post danmaku 1 failed: %d %v", st, dm1)
	}
	dm1ID := dm1["data"].(map[string]any)["danmakuId"].(string)
	st, _, dm2 := doJSON(t, srv, http.MethodPost, "/api/v1/videos/1001/danmaku", users[0].token, map[string]any{
		"timeSeconds": 15.0, "text": "hello danmaku 2", "color": "#FFFFFF", "mode": "scroll", "fontSize": "medium",
	}, nil)
	if st != http.StatusCreated {
		t.Fatalf("post danmaku 2 failed: %d %v", st, dm2)
	}
	dm2ID := dm2["data"].(map[string]any)["danmakuId"].(string)

	// Unrelated user cannot delete dm2.
	if st, _, _ := doJSON(t, srv, http.MethodDelete, "/api/v1/danmaku/"+dm2ID, users[1].token, nil, nil); st != http.StatusForbidden {
		t.Fatalf("expected 403 for unrelated danmaku delete, got %d", st)
	}
	// Sender withdraws dm1; video uploader deletes dm2.
	if st, _, body := doJSON(t, srv, http.MethodDelete, "/api/v1/danmaku/"+dm1ID, users[0].token, nil, nil); st != http.StatusNoContent {
		t.Fatalf("sender withdraw danmaku failed: %d %v", st, body)
	}
	if st, _, body := doJSON(t, srv, http.MethodDelete, "/api/v1/danmaku/"+dm2ID, author.token, nil, nil); st != http.StatusNoContent {
		t.Fatalf("uploader delete danmaku failed: %d %v", st, body)
	}
	archived, err := db.Collection("removed-danmakus").CountDocuments(ctx, bson.M{"videoUuid": videoUUID})
	if err != nil || archived != 2 {
		t.Fatalf("expected 2 archived danmakus, got %d (err=%v)", archived, err)
	}
}

// TestPhase1HotCacheSingleflightIsolationViewsAndBlockingIndex verifies:
// - 200 concurrent video detail reads via hotcache with per-viewer state isolation;
// - immediate cache invalidation on PATCH /api/v1/videos/{videoUuid};
// - blocking keyword + regexp2 filtering on comments & danmaku, user block -> mutual unfollow,
//   and IXSCAN (zero COLLSCAN) via MongoDB explain on blocklists;
// - async coalesced view counting with authed/anon dedup and Quiesce graceful drain.
func TestPhase1HotCacheSingleflightIsolationViewsAndBlockingIndex(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 60*time.Second)
	srv, stop := fixtures.Open(t, "dev", db, map[string]string{
		"HOTCACHE_ENABLED":         "true",
		"VIDEOS_VIEW_DEDUP_WINDOW": "6h",
	})
	stopped := false
	defer func() {
		if !stopped {
			stop()
		}
	}()

	author := seedUserWithSession(t, ctx, db, 300, nil)
	viewerA := seedUserWithSession(t, ctx, db, 301, nil)
	viewerB := seedUserWithSession(t, ctx, db, 302, nil)
	videoUUID := seedPublishedVideo(t, ctx, db, author, 2001, "Initial Cached Title", time.Now().UnixMilli())

	// viewerA follows author and upvotes video 2001; viewerB does neither yet.
	if st, _, body := doJSON(t, srv, http.MethodPut, fmt.Sprintf("/api/v1/me/following/%d", author.uid), viewerA.token, nil, nil); st != http.StatusOK && st != http.StatusNoContent {
		t.Fatalf("viewerA follow author: %d %v", st, body)
	}
	if st, _, body := doJSON(t, srv, http.MethodPut, "/api/v1/videos/2001/vote", viewerA.token, map[string]string{"direction": "up"}, nil); st != http.StatusOK {
		t.Fatalf("viewerA vote: %d %v", st, body)
	}

	// 1. 200 concurrent video detail reads (100 viewerA + 100 viewerB) must keep per-viewer state strictly isolated.
	start := make(chan struct{})
	var wg sync.WaitGroup
	var mu sync.Mutex
	var detailErrs []string
	for i := 0; i < 200; i++ {
		isA := i%2 == 0
		tok := viewerB.token
		if isA {
			tok = viewerA.token
		}
		wg.Add(1)
		go func(expectA bool, token string) {
			defer wg.Done()
			<-start
			st, _, body := doJSON(t, srv, http.MethodGet, "/api/v1/videos/2001", token, nil, nil)
			if st != http.StatusOK {
				mu.Lock()
				detailErrs = append(detailErrs, fmt.Sprintf("status=%d body=%v", st, body))
				mu.Unlock()
				return
			}
			d := body["data"].(map[string]any)
			votes, _ := d["votes"].(map[string]any)
			viewerVote, _ := votes["viewerVote"].(string)
			isFollowing, _ := d["isFollowing"].(bool)
			if expectA && (viewerVote != "up" || !isFollowing) {
				mu.Lock()
				detailErrs = append(detailErrs, fmt.Sprintf("viewerA state leaked: vote=%q follow=%v", viewerVote, isFollowing))
				mu.Unlock()
			}
			if !expectA && (viewerVote != "" || isFollowing) {
				mu.Lock()
				detailErrs = append(detailErrs, fmt.Sprintf("viewerB state leaked: vote=%q follow=%v", viewerVote, isFollowing))
				mu.Unlock()
			}
		}(isA, tok)
	}
	close(start)
	wg.Wait()
	if len(detailErrs) > 0 {
		t.Fatalf("hotcache detail isolation failures (%d): %v", len(detailErrs), detailErrs[:min(5, len(detailErrs))])
	}

	// 2. Author updates video title via PATCH -> cache invalidates immediately.
	if st, _, body := doJSON(t, srv, http.MethodPatch, "/api/v1/videos/"+videoUUID, author.token, map[string]any{
		"title": "Updated Invalidated Title",
	}, nil); st != http.StatusOK {
		t.Fatalf("patch video failed: %d %v", st, body)
	}
	st, _, updated := doJSON(t, srv, http.MethodGet, "/api/v1/videos/2001", viewerB.token, nil, nil)
	if st != http.StatusOK || updated["data"].(map[string]any)["title"] != "Updated Invalidated Title" {
		t.Fatalf("expected invalidated title, got status=%d body=%v", st, updated)
	}

	// 3. Blocking keyword + regexp2 filtering on comments & danmaku.
	for _, txt := range []string{"clean message", "contains spoiler-secret text", "regex hit bad123word here"} {
		if st, _, body := doJSON(t, srv, http.MethodPost, "/api/v1/videos/2001/comments", author.token, map[string]any{"text": txt}, nil); st != http.StatusCreated {
			t.Fatalf("seed comment %q: %d %v", txt, st, body)
		}
		if st, _, body := doJSON(t, srv, http.MethodPost, "/api/v1/videos/2001/danmaku", author.token, map[string]any{
			"timeSeconds": 5.0, "text": txt, "color": "#FFFFFF", "mode": "scroll", "fontSize": "medium",
		}, nil); st != http.StatusCreated {
			t.Fatalf("seed danmaku %q: %d %v", txt, st, body)
		}
	}
	// viewerB creates keyword and regex block rules.
	if st, _, body := doJSON(t, srv, http.MethodPost, "/api/v1/me/blocks", viewerB.token, map[string]any{"kind": "keyword", "value": "spoiler-secret"}, nil); st != http.StatusCreated {
		t.Fatalf("create keyword block: %d %v", st, body)
	}
	if st, _, body := doJSON(t, srv, http.MethodPost, "/api/v1/me/blocks", viewerB.token, map[string]any{"kind": "regex", "value": `bad[0-9]{3}word`}, nil); st != http.StatusCreated {
		t.Fatalf("create regex block: %d %v", st, body)
	}

	st, _, cmtB := doJSON(t, srv, http.MethodGet, "/api/v1/videos/2001/comments", viewerB.token, nil, nil)
	if st != http.StatusOK || len(cmtB["data"].([]any)) != 1 {
		t.Fatalf("expected 1 filtered comment for viewerB, got status=%d body=%v", st, cmtB)
	}
	st, _, dmB := doJSON(t, srv, http.MethodGet, "/api/v1/videos/2001/danmaku", viewerB.token, nil, nil)
	if st != http.StatusOK || len(dmB["data"].([]any)) != 1 {
		t.Fatalf("expected 1 filtered danmaku for viewerB, got status=%d body=%v", st, dmB)
	}
	st, _, cmtA := doJSON(t, srv, http.MethodGet, "/api/v1/videos/2001/comments", viewerA.token, nil, nil)
	if st != http.StatusOK || len(cmtA["data"].([]any)) != 3 {
		t.Fatalf("expected all 3 comments for viewerA, got status=%d body=%v", st, cmtA)
	}

	// 4. viewerB follows author, then blocks author -> triggers automatic mutual unfollow & counter decrement.
	if st, _, body := doJSON(t, srv, http.MethodPut, fmt.Sprintf("/api/v1/me/following/%d", author.uid), viewerB.token, nil, nil); st != http.StatusOK && st != http.StatusNoContent {
		t.Fatalf("viewerB follow author: %d %v", st, body)
	}
	if st, _, body := doJSON(t, srv, http.MethodPost, "/api/v1/me/blocks", viewerB.token, map[string]any{"kind": "user", "targetUid": author.uid}, nil); st != http.StatusCreated {
		t.Fatalf("viewerB block author: %d %v", st, body)
	}
	nFollow, err := db.Collection("followings").CountDocuments(ctx, bson.M{"followerUuid": viewerB.accountID, "followingUuid": author.accountID})
	if err != nil || nFollow != 0 {
		t.Fatalf("expected user block to remove follow relationship, got count=%d err=%v", nFollow, err)
	}

	// 5. Verify MongoDB explain on blocklists uses IXSCAN (zero COLLSCAN).
	var explain bson.M
	err = db.RunCommand(ctx, bson.D{
		{Key: "explain", Value: bson.D{
			{Key: "find", Value: "blocklists"},
			{Key: "filter", Value: bson.D{
				{Key: "operatorUid", Value: viewerB.uid},
				{Key: "value", Value: strconv.FormatInt(author.uid, 10)},
				{Key: "type", Value: "block"},
			}},
		}},
		{Key: "verbosity", Value: "executionStats"},
	}).Decode(&explain)
	if err != nil {
		t.Fatalf("explain blocklists failed: %v", err)
	}
	rawExplain, _ := json.Marshal(explain)
	if !strings.Contains(string(rawExplain), `"IXSCAN"`) || strings.Contains(string(rawExplain), `"COLLSCAN"`) {
		t.Fatalf("expected IXSCAN without COLLSCAN on blocklists, got: %s", string(rawExplain))
	}

	// 6. Async view counting: viewerA posts twice (deduped to 1), anon posts twice with same UA (deduped to 1).
	for i := 0; i < 2; i++ {
		if st, _, body := doJSON(t, srv, http.MethodPost, "/api/v1/videos/2001/views", viewerA.token, map[string]any{"progressSeconds": 10}, nil); st != http.StatusNoContent && st != http.StatusOK {
			t.Fatalf("authed view %d failed: %d %v", i, st, body)
		}
		if st, _, body := doJSON(t, srv, http.MethodPost, "/api/v1/videos/2001/views", "", map[string]any{"progressSeconds": 10}, map[string]string{"User-Agent": "AnonBrowser/1.0"}); st != http.StatusNoContent && st != http.StatusOK {
			t.Fatalf("anon view %d failed: %d %v", i, st, body)
		}
	}
	// Stop host -> triggers Quiesce graceful drain of coalesced views BulkWrite.
	stop()
	stopped = true

	var vdoc struct {
		WatchedCount int64 `bson:"watchedCount"`
	}
	if err := db.Collection("videos").FindOne(ctx, bson.M{"videoUuid": videoUUID}).Decode(&vdoc); err != nil {
		t.Fatalf("read watchedCount: %v", err)
	}
	if vdoc.WatchedCount != 2 {
		t.Fatalf("expected watchedCount=2 after dedup + Quiesce flush, got %d", vdoc.WatchedCount)
	}
}

// TestPhase1MuteBanAdmissionRetryAfterAndFeedCursor verifies:
// - muted allows session/browse while RequireActiveSession blocks UGC writes (403);
// - banned immediately revokes all sessions while public browse degrades cleanly;
// - enforced admission returns 429 with real Retry-After >= 1 and separates account vs peer quotas;
// - feed cursor pagination walks all pages deterministically and deep offset > 10000 returns 422.
func TestPhase1MuteBanAdmissionRetryAfterAndFeedCursor(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 60*time.Second)
	srv := fixtures.StartWithConfig(t, "dev", db, map[string]string{
		"ADMISSION_DEFAULT_MODE":       "enforce",
		"ADMISSION_INTERACTION_POLICY": `{"mode":"enforce","peerRatePerSecond":100,"peerBurst":100,"accountRatePerSecond":0.2,"accountBurst":2,"maxKeys":1024,"idleTTL":"5m"}`,
	})

	// Seed admin role with admin.accounts.moderate permission.
	now := time.Now().UnixMilli()
	if _, err := db.Collection("rbac-roles").InsertOne(ctx, bson.M{
		"roleUuid":           "0194a1b0-7c42-7000-8d00-000000000001",
		"roleName":           "moderator",
		"apiPathPermissions": bson.A{"admin.accounts.moderate"},
		"creatorUuid":        "system",
		"lastEditorUuid":     "system",
		"createDateTime":     now,
		"editDateTime":       now,
	}); err != nil {
		t.Fatal(err)
	}
	admin := seedUserWithSession(t, ctx, db, 400, []string{"moderator"})
	target := seedUserWithSession(t, ctx, db, 401, nil)
	author := seedUserWithSession(t, ctx, db, 402, nil)
	voter := seedUserWithSession(t, ctx, db, 403, nil)

	for i := 0; i < 5; i++ {
		seedPublishedVideo(t, ctx, db, author, int64(3001+i), fmt.Sprintf("Feed Video %d", i+1), now+int64(i*1000))
	}

	// 1. Mute target -> session & public browse still work, UGC write (comment/vote) blocked with 403.
	if st, _, body := doJSON(t, srv, http.MethodPut, fmt.Sprintf("/api/v1/admin/users/%d/restriction", target.uid), admin.token, map[string]any{
		"state": "muted", "durationSeconds": 3600, "reason": "spam",
	}, nil); st != http.StatusOK {
		t.Fatalf("mute target failed: %d %v", st, body)
	}
	if st, _, body := doJSON(t, srv, http.MethodGet, "/api/v1/auth/session", target.token, nil, nil); st != http.StatusOK || body["data"].(map[string]any)["authenticated"] != true {
		t.Fatalf("muted user should keep session, got %d %v", st, body)
	}
	if st, _, _ := doJSON(t, srv, http.MethodGet, "/api/v1/videos/3001", target.token, nil, nil); st != http.StatusOK {
		t.Fatalf("muted user should browse videos, got %d", st)
	}
	if st, _, body := doJSON(t, srv, http.MethodPost, "/api/v1/videos/3001/comments", target.token, map[string]any{"text": "should fail"}, nil); st != http.StatusForbidden {
		t.Fatalf("expected 403 for muted user comment, got %d %v", st, body)
	}
	if st, _, body := doJSON(t, srv, http.MethodPut, "/api/v1/videos/3001/vote", target.token, map[string]string{"direction": "up"}, nil); st != http.StatusForbidden {
		t.Fatalf("expected 403 for muted user vote, got %d %v", st, body)
	}

	// 2. Ban target -> immediately revokes all sessions; optional public video GET degrades to guest 200.
	if st, _, body := doJSON(t, srv, http.MethodPut, fmt.Sprintf("/api/v1/admin/users/%d/restriction", target.uid), admin.token, map[string]any{
		"state": "banned", "reason": "abuse",
	}, nil); st != http.StatusOK {
		t.Fatalf("ban target failed: %d %v", st, body)
	}
	if st, _, body := doJSON(t, srv, http.MethodGet, "/api/v1/auth/session", target.token, nil, nil); st != http.StatusOK || body["data"].(map[string]any)["authenticated"] != false {
		t.Fatalf("banned user session must be revoked immediately, got %d %v", st, body)
	}
	if st, _, _ := doJSON(t, srv, http.MethodGet, "/api/v1/videos/3001", target.token, nil, nil); st != http.StatusOK {
		t.Fatalf("banned user optional public browse should degrade to guest 200, got %d", st)
	}

	// 3. Admission enforce triggers 429 with real Retry-After >= 1 on account burst overflow,
	// while another user on the same peer IP (peerBurst=100) still succeeds!
	for i := 0; i < 2; i++ {
		if st, _, body := doJSON(t, srv, http.MethodPut, "/api/v1/videos/3001/vote", voter.token, map[string]string{"direction": "up"}, nil); st != http.StatusOK {
			t.Fatalf("vote %d within burst failed: %d %v", i, st, body)
		}
	}
	st, hdr, body := doJSON(t, srv, http.MethodPut, "/api/v1/videos/3001/vote", voter.token, map[string]string{"direction": "down"}, nil)
	if st != http.StatusTooManyRequests {
		t.Fatalf("expected 429 after account burst exhaustion, got %d %v", st, body)
	}
	retryAfter, err := strconv.Atoi(hdr.Get("Retry-After"))
	if err != nil || retryAfter < 1 {
		t.Fatalf("expected integer Retry-After >= 1 on 429, got %q", hdr.Get("Retry-After"))
	}
	// Separate peer/account quota: author on the same localhost peer IP is not blocked by voter's account quota.
	if st, _, body := doJSON(t, srv, http.MethodPut, "/api/v1/videos/3001/vote", author.token, map[string]string{"direction": "up"}, nil); st != http.StatusOK {
		t.Fatalf("separate account quota on same peer should succeed, got %d %v", st, body)
	}

	// 4. Feed cursor pagination walks all 5 videos without duplication, and offset > 10000 returns 422.
	if st, _, body := doJSON(t, srv, http.MethodPut, fmt.Sprintf("/api/v1/me/following/%d", author.uid), voter.token, nil, nil); st != http.StatusOK && st != http.StatusNoContent {
		t.Fatalf("voter follow author failed: %d %v", st, body)
	}
	var seenIDs []int64
	cursor := ""
	for pages := 0; pages < 10; pages++ {
		path := "/api/v1/feed?limit=2"
		if cursor != "" {
			path += "&cursor=" + cursor
		}
		st, _, body := doJSON(t, srv, http.MethodGet, path, voter.token, nil, nil)
		if st != http.StatusOK {
			t.Fatalf("feed cursor page %d failed: %d %v", pages, st, body)
		}
		items := body["data"].([]any)
		for _, item := range items {
			seenIDs = append(seenIDs, int64(item.(map[string]any)["videoId"].(float64)))
		}
		pag := body["meta"].(map[string]any)["page"].(map[string]any)
		hasMore, _ := pag["hasMore"].(bool)
		nextCursor, _ := pag["nextCursor"].(string)
		if !hasMore {
			break
		}
		if nextCursor == "" {
			t.Fatalf("hasMore=true but empty nextCursor: %v", pag)
		}
		cursor = nextCursor
	}
	if len(seenIDs) != 5 {
		t.Fatalf("expected 5 feed items across cursor pages, got %d: %v", len(seenIDs), seenIDs)
	}
	slices.Sort(seenIDs)
	if len(slices.Compact(slices.Clone(seenIDs))) != 5 {
		t.Fatalf("duplicate feed items across cursor pages: %v", seenIDs)
	}
	if st, _, _ := doJSON(t, srv, http.MethodGet, "/api/v1/feed?page=500&pageSize=100", voter.token, nil, nil); st != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for deep offset > DefaultMaxOffsetWindow, got %d", st)
	}
}

// TestPhase1DataMaintainCounterAndFloorReconciliation runs the real datamaintain
// profile in-process to verify plan -> apply -> verify across all 4 Phase 1 repairs:
// relationships.counters, votes.counters, comments.uuidfloor, and comments.votecounters.
func TestPhase1DataMaintainCounterAndFloorReconciliation(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 60*time.Second)
	uri := os.Getenv("DOKIDOKI_TEST_MONGODB_URI")
	if uri == "" {
		t.Skip("DOKIDOKI_TEST_MONGODB_URI not set")
	}

	now := time.Now().UnixMilli()
	// Seed drifted followings vs relationship-counters.
	if _, err := db.Collection("followings").InsertMany(ctx, []any{
		bson.M{"followerUuid": "acc-1", "followingUuid": "acc-2", "followingType": "normal", "followingCreateTime": now},
		bson.M{"followerUuid": "acc-1", "followingUuid": "acc-3", "followingType": "normal", "followingCreateTime": now},
		bson.M{"followerUuid": "acc-2", "followingUuid": "acc-3", "followingType": "normal", "followingCreateTime": now},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("relationship-counters").InsertOne(ctx, bson.M{
		"_id": "acc-1", "followingCount": int64(99), "followersCount": int64(5), "updatedAt": now,
	}); err != nil {
		t.Fatal(err)
	}

	// Seed drifted video-votes vs video-vote-counters.
	if _, err := db.Collection("video-votes").InsertMany(ctx, []any{
		bson.M{"videoUuid": "vid-1", "accountId": "acc-1", "direction": "up", "editDateTime": now},
		bson.M{"videoUuid": "vid-1", "accountId": "acc-2", "direction": "up", "editDateTime": now},
		bson.M{"videoUuid": "vid-1", "accountId": "acc-3", "direction": "down", "editDateTime": now},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("video-vote-counters").InsertOne(ctx, bson.M{
		"_id": "vid-1", "upvotes": int64(0), "downvotes": int64(7), "updatedAt": now,
	}); err != nil {
		t.Fatal(err)
	}

	// Seed comments with stale sequence-values & drifted comment vote counts.
	if _, err := db.Collection("video-comments").InsertMany(ctx, []any{
		bson.M{"commentId": "cmt-1", "videoUuid": "vid-1", "floor": int64(7), "upvotes": int64(99), "downvotes": int64(99), "createDateTime": now},
		bson.M{"commentId": "cmt-2", "videoUuid": "vid-1", "floor": int64(12), "upvotes": int64(0), "downvotes": int64(0), "createDateTime": now},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("video-comment-votes").InsertMany(ctx, []any{
		bson.M{"commentId": "cmt-1", "accountId": "acc-1", "direction": "up"},
		bson.M{"commentId": "cmt-1", "accountId": "acc-2", "direction": "down"},
		bson.M{"commentId": "cmt-2", "accountId": "acc-1", "direction": "up"},
	}); err != nil {
		t.Fatal(err)
	}

	runMaintain := func(mode, repair string) error {
		inputs := map[string]string{
			"DATABASE_URI":       uri,
			"DATABASE_NAME":      db.Name(),
			"MAINTENANCE_MODE":   mode,
			"MAINTENANCE_REPAIR": repair,
		}
		plan, err := assemble.Build(ctx, datamaintain.Catalog(), func(_ context.Context, keys []string) (map[string]string, error) {
			out := make(map[string]string, len(keys))
			for _, k := range keys {
				if v, ok := inputs[k]; ok {
					out[k] = v
				}
			}
			return out, nil
		})
		if err != nil {
			return err
		}
		app, err := host.New(plan, host.Options{})
		if err != nil {
			return err
		}
		startErr := app.Start(ctx)
		stopErr := app.Stop(context.Background())
		if startErr != nil {
			return startErr
		}
		return stopErr
	}

	for _, repair := range []string{"relationships.counters", "votes.counters", "comments.uuidfloor", "comments.votecounters"} {
		if err := runMaintain("plan", repair); err != nil {
			t.Fatalf("plan %s failed: %v", repair, err)
		}
		if err := runMaintain("apply", repair); err != nil {
			t.Fatalf("apply %s failed: %v", repair, err)
		}
		if err := runMaintain("verify", repair); err != nil {
			t.Fatalf("verify %s failed: %v", repair, err)
		}
	}

	// Assert ground truth in MongoDB.
	var relCounter struct {
		Following int64 `bson:"followingCount"`
		Follower  int64 `bson:"followersCount"`
	}
	if err := db.Collection("relationship-counters").FindOne(ctx, bson.M{"_id": "acc-1"}).Decode(&relCounter); err != nil || relCounter.Following != 2 || relCounter.Follower != 0 {
		t.Fatalf("reconciled acc-1 relationship-counters mismatch: %+v (%v)", relCounter, err)
	}
	if err := db.Collection("relationship-counters").FindOne(ctx, bson.M{"_id": "acc-3"}).Decode(&relCounter); err != nil || relCounter.Following != 0 || relCounter.Follower != 2 {
		t.Fatalf("reconciled acc-3 relationship-counters mismatch: %+v (%v)", relCounter, err)
	}

	var voteCounter struct {
		Up   int64 `bson:"upvotes"`
		Down int64 `bson:"downvotes"`
	}
	if err := db.Collection("video-vote-counters").FindOne(ctx, bson.M{"_id": "vid-1"}).Decode(&voteCounter); err != nil || voteCounter.Up != 2 || voteCounter.Down != 1 {
		t.Fatalf("reconciled video-vote-counters mismatch: %+v (%v)", voteCounter, err)
	}

	var seqDoc struct {
		Val int64 `bson:"sequenceValue"`
	}
	if err := db.Collection("sequence-values").FindOne(ctx, bson.M{"_id": "video-comment:vid-1"}).Decode(&seqDoc); err != nil || seqDoc.Val != 12 {
		t.Fatalf("reconciled comments.uuidfloor mismatch: %+v (%v)", seqDoc, err)
	}

	var cmt1 struct {
		Up   int64 `bson:"upvotes"`
		Down int64 `bson:"downvotes"`
	}
	if err := db.Collection("video-comments").FindOne(ctx, bson.M{"commentId": "cmt-1"}).Decode(&cmt1); err != nil || cmt1.Up != 1 || cmt1.Down != 1 {
		t.Fatalf("reconciled cmt-1 vote counters mismatch: %+v (%v)", cmt1, err)
	}
}
