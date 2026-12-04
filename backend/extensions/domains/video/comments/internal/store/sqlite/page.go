package sqlite

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
	"math"
	"time"
)

func project(id string, doc []byte) (api.Comment, error) {
	var v map[string]json.RawMessage
	if e := json.Unmarshal(doc, &v); e != nil {
		return api.Comment{}, e
	}
	wireID := v["_id"]
	if wireID == nil {
		wireID, _ = json.Marshal(id)
	}
	return api.Comment{ID: wireID, Author: v["UUID"], Index: v["commentIndex"], Route: v["commentRoute"], Content: v["content"], DownvoteCount: v["downvoteCount"], Edited: v["editDateTime"], Emitted: v["emitTime"], Children: v["subComments"], ChildCount: v["subCommentsCount"], Text: v["text"], UID: v["uid"], UpvoteCount: v["upvoteCount"], VideoID: v["videoId"]}, nil
}
func (s Store) Page(ctx context.Context, video, page, size int64, uuid, token string) ([]api.Comment, int64, error) {
	result := []api.Comment{}
	var count int64
	err := s.Tx.Within(ctx, func(tx context.Context) error {
		facts, e := s.Blocking.ForSession(tx, uuid, token)
		if e != nil {
			return e
		}
		match, e := s.Blocking.CompileContentText(facts)
		if e != nil {
			return e
		}
		if s.Observer != nil {
			start := time.Now()
			defer func() {
				telemetry.RecordWork(ctx, s.Observer, "page", telemetry.PageWindow(page, size, 100), time.Since(start))
			}()
		}
		var skip int64
		if page > 0 && size > 0 {
			if page-1 > math.MaxInt64/size {
				return errors.New("comment page offset exceeds int64")
			}
			skip = (page - 1) * size
		}
		authors, e := export(s.Profiles.PublicAuthorSourceV1())
		if e != nil {
			return e
		}
		r, e := s.DB.Runner(tx)
		if e != nil {
			return e
		}
		const author = "json_extract(c.doc_json,'$.UUID')"
		reverse := "0"
		args := []any{}
		if facts.Viewer != "" {
			incoming, e := export(s.Incoming.IncomingBlockSourceV1())
			if e != nil {
				return e
			}
			reverse = "EXISTS(SELECT 1 FROM " + incoming + " b WHERE b.owner_uuid=" + author + " AND b.target_uuid=?)"
			args = append(args, facts.Viewer)
		}
		votes := "0,0"
		if uuid != "" && token != "" {
			const has = `EXISTS(SELECT 1 FROM comment_ballots b WHERE b.comment_id=c.id AND b.uuid=? AND b.invalid=0 AND b.down=`
			votes = has + "0)," + has + "1)"
			args = append(args, uuid, uuid)
		}
		// Upstream $unwind expands duplicate authors before applying the page; a
		// physical comment is counted only once. Missing authors still emit one row.
		query := "SELECT c.id,c.doc_json,CASE WHEN json_type(c.doc_json,'$.UUID')='text' THEN " + author + " END,CASE WHEN json_type(c.doc_json,'$.text')='text' THEN json_extract(c.doc_json,'$.text') END,p.username_json,p.nickname_json,p.avatar_json,p.signature_json,p.gender_json," + reverse + "," + votes + " FROM video_comments c LEFT JOIN " + authors + " p ON p.uuid IS " + author + " WHERE c.video_id=? ORDER BY c.comment_index,c.rowid"
		args = append(args, video)
		// With no content filters the ordered join is limited in SQLite. The
		// separate count and window belong to this transaction's snapshot.
		nativeWindow := facts.Viewer == "" || (len(facts.Authors) == 0 && len(facts.Keywords) == 0 && len(facts.Expressions) == 0)
		if nativeWindow {
			if e = r.QueryRowContext(tx, "SELECT count(*) FROM video_comments WHERE video_id=?", video).Scan(&count); e != nil {
				return e
			}
			if page > 0 && size > 0 {
				query += " LIMIT ? OFFSET ?"
				args = append(args, size, skip)
			}
		}
		rows, e := r.QueryContext(tx, query, args...)
		if e != nil {
			return e
		}
		defer rows.Close()
		var previous string
		var started bool
		var at int64
		for rows.Next() {
			var id string
			var doc []byte
			var who, text *string
			var public [5]*string
			var blocked, up, down bool
			if e = rows.Scan(&id, &doc, &who, &text, &public[0], &public[1], &public[2], &public[3], &public[4], &blocked, &up, &down); e != nil {
				return e
			}
			visible, e := match(who, text)
			if e != nil {
				return e
			}
			if !visible {
				continue
			}
			if !nativeWindow && (!started || id != previous) {
				count++
				previous = id
				started = true
			}
			at++
			if !nativeWindow && (at <= skip || page > 0 && size > 0 && int64(len(result)) >= size) {
				continue
			}
			row, e := project(id, doc)
			if e != nil {
				return e
			}
			row.Children = nil
			user := map[string]json.RawMessage{}
			for i, k := range []string{"username", "userNickname", "avatar", "signature", "gender"} {
				if public[i] != nil {
					user[k] = json.RawMessage(*public[i])
				}
			}
			row.User, e = json.Marshal(user)
			if e != nil {
				return e
			}
			if facts.Viewer != "" {
				row.Blocked = &blocked
			}
			row.Upvoted = &up
			row.Downvoted = &down
			result = append(result, row)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, 0, err
	}
	return result, count, nil
}
