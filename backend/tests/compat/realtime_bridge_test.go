package compat_test

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
)

// TestRealtimeDanmakuEndToEndOverWebSocketAndSSE boots the full zero-config serverfull
// catalog and verifies that emitting a danmaku over HTTP publishes through
// platform/realtimehub -> system/eventbus -> domains/realtime/gateway to both live
// WebSocket and SSE clients, while enforcing atomic single-use realtime tickets.
func TestRealtimeDanmakuEndToEndOverWebSocketAndSSE(t *testing.T) {
	server := fixtures.StartZeroConfig(t, "dev", nil)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	ds := server.DataStore(t)
	user := seedUserWithSession(t, ctx, ds, 8801, []string{"user"})

	const (
		videoUUID = "0194a1b0-7c42-7000-8d40-000000008801"
		videoID   = int64(8801)
		room      = "video:" + videoUUID
	)
	now := time.Now().UnixMilli()
	if err := ds.Collection("videos").InsertOne(ctx, datastore.Document{
		"_id":            videoUUID,
		"videoUuid":      videoUUID,
		"videoId":        videoID,
		"status":         "published",
		"title":          "Realtime Bridge E2E Video",
		"uploaderId":     user.uid,
		"uploaderUUID":   user.accountID,
		"pendingReview":  false,
		"uploadDate":     now,
		"editDateTime":   now,
		"videoPartCount": 1,
		"videoPart": []datastore.Document{
			{"id": int64(1), "videoPartTitle": "Part 1", "link": "video-stream/part1.mp4"},
		},
	}); err != nil {
		t.Fatalf("seed video: %v", err)
	}

	issueTicket := func() string {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL+"/api/v1/realtime/tickets", strings.NewReader(`{"channels":["`+room+`"]}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", server.URL)
		fixtures.SetSession(req, user.token)
		resp, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("issue ticket status=%d", resp.StatusCode)
		}
		var env struct {
			Data struct {
				Ticket string `json:"ticket"`
			} `json:"data"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&env); err != nil || env.Data.Ticket == "" {
			t.Fatalf("decode ticket err=%v ticket=%q", err, env.Data.Ticket)
		}
		return env.Data.Ticket
	}

	wsTicket := issueTicket()
	sseTicket := issueTicket()

	wsURL := "wss" + strings.TrimPrefix(server.URL, "https") + "/api/v1/realtime/ws?ticket=" + wsTicket
	wsConn, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{
		HTTPClient: server.Client(),
		HTTPHeader: http.Header{"Origin": []string{server.URL}},
	})
	if err != nil {
		t.Fatalf("dial websocket: %v", err)
	}
	defer func() {
		// Closing test WebSocket connection during test teardown.
		_ = wsConn.CloseNow()
	}()

	// Replaying the consumed single-use ticket must be rejected with 401.
	replayReq, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/api/v1/realtime/sse?ticket="+wsTicket, nil)
	if err != nil {
		t.Fatal(err)
	}
	replayReq.Header.Set("Origin", server.URL)
	replayResp, err := server.Client().Do(replayReq)
	if err != nil {
		t.Fatal(err)
	}
	replayResp.Body.Close()
	if replayResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on replayed ticket, got %d", replayResp.StatusCode)
	}

	// Open live SSE subscription in parallel.
	sseReq, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/api/v1/realtime/sse?ticket="+sseTicket, nil)
	if err != nil {
		t.Fatal(err)
	}
	sseReq.Header.Set("Origin", server.URL)
	sseResp, err := server.Client().Do(sseReq)
	if err != nil {
		t.Fatalf("connect sse: %v", err)
	}
	defer sseResp.Body.Close()
	if sseResp.StatusCode != http.StatusOK {
		t.Fatalf("sse status=%d", sseResp.StatusCode)
	}

	sseLines := make(chan string, 32)
	go func() {
		scanner := bufio.NewScanner(sseResp.Body)
		for scanner.Scan() {
			select {
			case sseLines <- scanner.Text():
			case <-ctx.Done():
				return
			}
		}
	}()

	// Wait for SSE initial connected frame so both WS and SSE subscriptions are active before emitting danmaku.
	for {
		select {
		case line := <-sseLines:
			if strings.Contains(line, `"sessionId"`) {
				goto sseReady
			}
		case <-ctx.Done():
			t.Fatal("timed out waiting for SSE connected event")
		}
	}
sseReady:

	// Emit a real danmaku over HTTP POST.
	emitBody := `{"partId":1,"timeSeconds":4.2,"text":"bridge-live-danmaku","color":"#FFFFFF","mode":"scroll","fontSize":"medium"}`
	emitReq, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL+"/api/v1/videos/8801/danmaku", strings.NewReader(emitBody))
	if err != nil {
		t.Fatal(err)
	}
	emitReq.Header.Set("Content-Type", "application/json")
	emitReq.Header.Set("Origin", server.URL)
	fixtures.SetSession(emitReq, user.token)
	emitResp, err := server.Client().Do(emitReq)
	if err != nil {
		t.Fatalf("emit danmaku: %v", err)
	}
	emitResp.Body.Close()
	if emitResp.StatusCode != http.StatusCreated && emitResp.StatusCode != http.StatusOK {
		t.Fatalf("emit danmaku status=%d", emitResp.StatusCode)
	}

	// Verify WebSocket receives the live danmaku.new frame.
	gotWS := false
	for !gotWS {
		_, data, rErr := wsConn.Read(ctx)
		if rErr != nil {
			t.Fatalf("read ws frame: %v", rErr)
		}
		if strings.Contains(string(data), `"event":"danmaku.new"`) && strings.Contains(string(data), "bridge-live-danmaku") {
			gotWS = true
		}
	}

	// Verify SSE receives the live danmaku.new frame.
	gotSSE := false
	for !gotSSE {
		select {
		case line := <-sseLines:
			if strings.Contains(line, "bridge-live-danmaku") {
				gotSSE = true
			}
		case <-ctx.Done():
			t.Fatal("timed out waiting for live danmaku frame over SSE")
		}
	}
}
