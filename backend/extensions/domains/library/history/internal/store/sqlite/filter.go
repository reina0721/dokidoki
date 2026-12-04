package sqlite

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/dlclark/regexp2/v2"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/api"
	"math"
	"regexp"
	"strconv"
	"time"
)

type Filter struct {
	Database Database
	Observer telemetry.Observer
	Profiles interface{ CommunityProfileSourceV1() string }
	Videos   interface{ HistoryVideoSourceV1() string }
}

var identifier = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

func (f Filter) FilterBrowsingHistory(ctx context.Context, uid int64, title string) (cards []api.Card, err error) {
	if f.Observer != nil {
		start := time.Now()
		defer func() { telemetry.RecordQueryWork(ctx, f.Observer, start, err) }()
	}
	pattern, err := regexp2.Compile(title, regexp2.IgnoreCase)
	if err != nil {
		return nil, err
	}
	pattern.MatchTimeout = 100 * time.Millisecond
	videos := f.Videos.HistoryVideoSourceV1()
	profiles := f.Profiles.CommunityProfileSourceV1()
	if !identifier.MatchString(videos) || !identifier.MatchString(profiles) {
		return nil, errors.New("invalid history source")
	}
	db, err := f.Database.Runner(ctx)
	if err != nil {
		return nil, err
	}
	// The outer joins keep unmatched history rows until their input IDs have
	// passed the historical signed 32-bit conversion. Missing owners or videos
	// are then discarded, after checking the title only on real video rows.
	stmt := `SELECT CASE WHEN h.entry_id_json IS NOT NULL THEN h.entry_id_json WHEN h.entry_id IS NOT NULL THEN json_quote(h.entry_id) END,h.wire_id,h.anchor_json,h.updated_ms,h.invalid_fields,
 v.kvid,v.video_id_json,v.title_json,v.image_json,v.uploaded_json,v.watched_json,v.duration_json,v.description_json,
 p.uid_json,p.username_json,p.matched IS NOT NULL
 FROM history_entries h LEFT JOIN "` + videos + `" v ON v.kvid=CAST(CASE WHEN h.entry_id_json IS NOT NULL THEN json_extract(h.entry_id_json,'$') ELSE h.entry_id END AS INTEGER)
 LEFT JOIN (SELECT 1 AS matched,uid_json,username_json,uuid FROM "` + profiles + `") p ON v.kvid IS NOT NULL
 AND (CASE json_type(nullif(v.uploader_id_json,'')) WHEN 'real' THEN 'integer' ELSE coalesce(json_type(nullif(v.uploader_id_json,'')),'null') END)=
 (CASE json_type(p.uid_json) WHEN 'real' THEN 'integer' ELSE coalesce(json_type(p.uid_json),'null') END)
 AND json_extract(nullif(v.uploader_id_json,''),'$') IS json_extract(p.uid_json,'$')
 WHERE h.uid=? AND h.category='video' ORDER BY h.updated_ms DESC,h.history_key`
	rows, err := db.QueryContext(ctx, stmt, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cards = make([]api.Card, 0)
	for rows.Next() {
		var entry []byte
		var updated, kvid *int64
		var id, anchor, idVideo, name, image, uploaded, watched, duration, description, owner, nameOwner, invalid []byte
		var matched bool
		if err = rows.Scan(&entry, &id, &anchor, &updated, &invalid, &kvid, &idVideo, &name, &image, &uploaded, &watched, &duration, &description, &owner, &nameOwner, &matched); err != nil {
			return nil, err
		}
		converted, err := historyNumber(entry)
		if err != nil {
			return nil, err
		}
		if kvid == nil {
			continue
		}
		var titles []string
		if len(name) > 0 && name[0] == '"' {
			var text string
			if err = json.Unmarshal(name, &text); err != nil {
				return nil, err
			}
			titles = []string{text}
		} else if len(name) > 0 && name[0] == '[' {
			var vals []any
			if err = json.Unmarshal(name, &vals); err != nil {
				return nil, err
			}
			for _, v := range vals {
				if text, ok := v.(string); ok {
					titles = append(titles, text)
				}
			}
		}
		yes := false
		for _, text := range titles {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			yes, err = pattern.MatchString(text)
			if err != nil {
				return nil, err
			}
			if yes {
				break
			}
		}
		if !yes || !matched {
			continue
		}
		var last []byte
		if updated != nil {
			last = []byte(strconv.FormatInt(*updated, 10))
		}
		row := api.Card{WireID: id, Anchor: anchor, Category: json.RawMessage(`"video"`), Description: description, Duration: duration, ID: converted, Image: image, LastUpdated: last, Title: name, UID: json.RawMessage(strconv.FormatInt(uid, 10)), UploadDate: uploaded, Uploader: nameOwner, UploaderID: owner, VideoID: idVideo, Watched: watched}
		var broken map[string]json.RawMessage
		if err = json.Unmarshal(invalid, &broken); err != nil {
			return nil, err
		}
		for field := range broken {
			switch field {
			case "_id":
				row.WireID = json.RawMessage{0xff}
			case "anchor":
				row.Anchor = json.RawMessage{0xff}
			case "lastUpdateDateTime":
				row.LastUpdated = json.RawMessage{0xff}
			}
		}
		cards = append(cards, row)
	}
	return cards, rows.Err()
}

// Historical string identifiers require a signed base-ten integer. Stored
// numeric/boolean/null values follow the original 32-bit conversion.
func historyNumber(raw []byte) (json.RawMessage, error) {
	if raw == nil || string(raw) == "null" {
		return nil, nil
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var value any
	if err := d.Decode(&value); err != nil {
		return nil, err
	}
	var id int64
	switch v := value.(type) {
	case string:
		n, err := strconv.ParseInt(v, 10, 32)
		if err != nil {
			return nil, err
		}
		id = n
	case json.Number:
		n, err := v.Float64()
		if err != nil {
			return nil, err
		}
		n = math.Trunc(n)
		if n < math.MinInt32 || n > math.MaxInt32 {
			return nil, errors.New("invalid history ID")
		}
		id = int64(n)
	case bool:
		if v {
			id = 1
		}
	default:
		return nil, errors.New("invalid history ID")
	}
	return json.RawMessage(strconv.FormatInt(id, 10)), nil
}
func canonical(raw []byte) (json.RawMessage, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var v any
	if err := d.Decode(&v); err != nil {
		return nil, err
	}
	return json.Marshal(v)
}
