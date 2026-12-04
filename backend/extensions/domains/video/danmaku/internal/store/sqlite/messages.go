package sqlite

import (
	"context"
	"encoding/json"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/internal/playback"
)

func Schema() []string {
	return []string{`CREATE TABLE danmaku_messages(id TEXT PRIMARY KEY DEFAULT(lower(hex(randomblob(12)))),video_id ANY,edited_ms INTEGER,doc_json TEXT NOT NULL CHECK(json_valid(doc_json))) STRICT`, `CREATE INDEX danmaku_playback ON danmaku_messages(video_id,edited_ms)`}
}
func (s Store) InsertDanmaku(ctx context.Context, uuid string, uid int64, in playback.Input) error {
	doc, e := json.Marshal(map[string]any{"videoId": in.VideoID, "time": in.Time, "text": in.Text, "color": in.Color, "fontSize": in.FontSize, "mode": in.Mode, "enableRainbow": in.Rainbow, "UUID": uuid, "uid": uid, "editDateTime": in.Edited, "__v": 0})
	if e != nil {
		return e
	}
	r, e := s.DB.Runner(ctx)
	if e != nil {
		return e
	}
	_, e = r.ExecContext(ctx, `INSERT INTO danmaku_messages(video_id,edited_ms,doc_json) VALUES(?,?,?)`, in.VideoID, in.Edited, string(doc))
	return e
}
func (s Store) Page(ctx context.Context, video, uid int64, hint string) ([]api.Message, error) {
	out := []api.Message{}
	err := s.Tx.Within(ctx, func(tx context.Context) error {
		facts, e := s.Blocking.ForHint(tx, uid, hint)
		if e != nil {
			return e
		}
		match, e := s.Blocking.CompileContentText(facts)
		if e != nil {
			return e
		}
		r, e := s.DB.Runner(tx)
		if e != nil {
			return e
		}
		rev := "0"
		var args []any
		if facts.Viewer != "" {
			name, e := export(s.Incoming.IncomingBlockSourceV1())
			if e != nil {
				return e
			}
			rev = "EXISTS(SELECT 1 FROM " + name + " b WHERE b.owner_uuid=json_extract(d.doc_json,'$.UUID') AND b.target_uuid=?)"
			args = append(args, facts.Viewer)
		}
		rows, e := r.QueryContext(tx, "SELECT d.id,d.doc_json,"+rev+" FROM danmaku_messages d WHERE video_id=? ORDER BY edited_ms,d.rowid", append(args, video)...)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			var doc []byte
			var blocked bool
			if e = rows.Scan(&id, &doc, &blocked); e != nil {
				return e
			}
			var v map[string]json.RawMessage
			if e = json.Unmarshal(doc, &v); e != nil {
				return e
			}
			var author, text *string
			_ = json.Unmarshal(v["UUID"], &author)
			_ = json.Unmarshal(v["text"], &text)
			visible, e := match(author, text)
			if e != nil {
				return e
			}
			if !visible {
				continue
			}
			wireID := v["_id"]
			if wireID == nil {
				wireID, _ = json.Marshal(id)
			}
			var font string
			_ = json.Unmarshal(v["fontSize"], &font)
			if font != "small" && font != "medium" && font != "large" {
				font = "medium"
			}
			fontJSON, _ := json.Marshal(font)
			row := api.Message{ID: wireID, Author: v["UUID"], UUID: v["UUID"], UID: v["uid"], Color: v["color"], Edited: v["editDateTime"], Rainbow: v["enableRainbow"], FontSize: fontJSON, Mode: v["mode"], Text: v["text"], Time: v["time"], VideoID: v["videoId"]}
			if facts.Viewer != "" {
				row.Blocked = &blocked
			}
			out = append(out, row)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
