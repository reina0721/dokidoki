package sqlite

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/internal/playback"
	"strings"
	"testing"
)

func TestSQLiteDanmakuPreservesUnknownFieldsAndVisibility(t *testing.T) {
	h := fixture(t)
	ctx := t.Context()
	p := visibility{viewer: "viewer"}
	s := Store{DB: h, Tx: h, Incoming: p, Blocking: p}
	_, e := h.db.Exec(`INSERT INTO fixture_incoming VALUES('author','viewer');INSERT INTO danmaku_messages(video_id,edited_ms,doc_json) VALUES(9,1,'{"UUID":"author","text":"old","_id":9007199254740993,"fontSize":"unknown","enableRainbow":null}'),(9,2,'{"text":"hidden"}')`)
	if e != nil {
		t.Fatal(e)
	}
	e = s.InsertDanmaku(ctx, "author", 5, playback.Input{Edited: 4, VideoID: new(9.0), Time: new(0.0), Rainbow: new(false), Text: "current", Mode: "rtl", FontSize: "large"})
	if e != nil {
		t.Fatal(e)
	}
	rows, e := s.Page(ctx, 9, 4, "hint")
	if e != nil || len(rows) != 2 || string(rows[0].ID) != "9007199254740993" || string(rows[0].Rainbow) != "null" || string(rows[0].FontSize) != `"medium"` || rows[0].Blocked == nil || !*rows[0].Blocked || rows[0].Time != nil || string(rows[1].Time) != "0" || string(rows[1].Rainbow) != "false" || string(rows[1].Edited) != "4" {
		t.Fatal(rows, e)
	}
	s.Blocking = visibility{}
	rows, e = s.Page(ctx, 9, 0, "")
	if e != nil || len(rows) != 3 || rows[0].Blocked != nil {
		t.Fatal(rows, e)
	}
	_, e = h.db.Exec(`CREATE TRIGGER stop BEFORE INSERT ON danmaku_messages BEGIN SELECT RAISE(ABORT,'forbidden'); END`)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.InsertDanmaku(ctx, "author", 5, playback.Input{VideoID: new(9.0)}); e == nil {
		t.Fatal("ignored storage failure")
	}
}

type unauthorizedView struct{}

func (unauthorizedView) IncomingBlockSourceV1() string { return "(SELECT value FROM raw_rules)" }
func TestDanmakuPageRequiresRegisteredIdentifier(t *testing.T) {
	h := fixture(t)
	p := visibility{viewer: "viewer"}
	s := Store{DB: h, Tx: h, Blocking: p, Incoming: unauthorizedView{}}
	rows, err := s.Page(t.Context(), 9, 1, "hint")
	if err == nil || !strings.Contains(err.Error(), "owner projection identifier") || rows != nil {
		t.Fatal(rows, err)
	}
}
