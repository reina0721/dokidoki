package sqlite

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/list"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/rules"
	"math"
	"regexp"
	"strconv"
	"time"
)

var sourceName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

func (s *Blocks) Page(ctx context.Context, q list.Window) (list.Entries, error) {
	if s.Observer != nil {
		start := time.Now()
		defer func() {
			telemetry.RecordWork(ctx, s.Observer, "page", telemetry.PageWindow(q.Page, q.Size, 100), time.Since(start))
		}()
	}
	var page list.Entries
	err := s.Tx.Within(ctx, func(tx context.Context) error { var err error; page, err = s.page(tx, q); return err })
	return page, err
}
func (s *Blocks) page(ctx context.Context, q list.Window) (list.Entries, error) {
	db, err := s.DB.Runner(ctx)
	if err != nil {
		return list.Entries{}, err
	}
	var out list.Entries
	err = db.QueryRowContext(ctx, `SELECT count(*) FROM block_rules WHERE owner_uuid=? AND kind=?`, q.Owner, q.Kind).Scan(&out.Count)
	if err != nil {
		return out, err
	}
	offset, size := int64(0), int64(-1)
	if q.Page > 0 && q.Size > 0 {
		if q.Page-1 > math.MaxInt64/q.Size {
			return out, errors.New("block list offset exceeds int64")
		}
		offset, size = (q.Page-1)*q.Size, q.Size
	}
	profiles := ""
	fields := "NULL,NULL,NULL,NULL"
	if q.Kind == string(rules.BlockUser) || q.Kind == string(rules.BlockHide) {
		name := s.Profiles.CommunityProfileSourceV1()
		if !sourceName.MatchString(name) {
			return out, errors.New("invalid community profile source")
		}
		profiles = ` LEFT JOIN "` + name + `" p ON p.uuid IS b.value`
		fields = "p.uid_json,p.username_json,p.nickname_json,p.avatar_json"
	}
	stmt := `WITH window AS MATERIALIZED (SELECT rule_key,wire_id,kind,value,value_json,created_json,created_ms FROM block_rules WHERE owner_uuid=? AND kind=? ORDER BY created_ms DESC,rule_key LIMIT ? OFFSET ?) SELECT b.wire_id,json_quote(b.kind),CASE WHEN b.value_json IS NOT NULL THEN b.value_json WHEN b.value IS NOT NULL THEN json_quote(b.value) END,coalesce(b.created_json,cast(b.created_ms as text)),` + fields + " FROM window b" + profiles + " ORDER BY b.created_ms DESC,b.rule_key"
	rows, err := db.QueryContext(ctx, stmt, q.Owner, q.Kind, size, offset)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	out.Items = make([]list.Entry, 0)
	var keys []*int32
	// A nil interface omits a missing field; a RawMessage containing "null" emits the historical explicit null.
	raw := func(v []byte) json.Marshaler {
		if v == nil {
			return nil
		}
		return json.RawMessage(v)
	}
	for rows.Next() {
		var id, kind, value, created, uid, name, nick, avatar []byte

		if err = rows.Scan(&id, &kind, &value, &created, &uid, &name, &nick, &avatar); err != nil {
			return out, err
		}
		out.Items = append(out.Items, list.Entry{ID: raw(id), Kind: raw(kind), Value: raw(value), Created: raw(created), UID: raw(uid), Username: raw(name), Nickname: raw(nick), Avatar: raw(avatar)})
		if q.Kind == string(rules.BlockTag) {
			key, err := tagKey(value)
			if err != nil {
				return out, err
			}
			keys = append(keys, key)
		}
	}
	if err = rows.Err(); err != nil {
		return out, err
	}
	if err = rows.Close(); err != nil {
		return out, err
	}
	if q.Kind == string(rules.BlockTag) {
		out.Items, err = list.EnrichTags(ctx, s.Tags, out.Items, keys)
	}
	return out, err
}

// A missing or explicit null block value joins tag documents with an absent or null identifier.
func tagKey(raw []byte) (*int32, error) {
	if raw == nil || string(raw) == "null" {
		return nil, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	var n int64
	switch v := value.(type) {
	case string:
		number, err := strconv.ParseInt(v, 10, 32)
		if err != nil {
			return nil, err
		}
		n = number
	case json.Number:
		num, err := v.Float64()
		if err != nil {
			return nil, err
		}
		num = math.Trunc(num)
		if num < math.MinInt32 || num > math.MaxInt32 {
			return nil, errors.New("tag identifier exceeds signed 32-bit range")
		}
		n = int64(num)
	case bool:
		if v {
			n = 1
		}
	default:
		return nil, errors.New("invalid block tag identifier")
	}
	key := int32(n)
	return &key, nil
}
