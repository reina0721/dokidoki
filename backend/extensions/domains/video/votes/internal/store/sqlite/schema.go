package sqlite

import (
	"context"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"strings"
)

const tableSQL = `CREATE TABLE IF NOT EXISTS video_votes (
 row_id INTEGER PRIMARY KEY,wire_id TEXT NOT NULL DEFAULT(json_quote(lower(hex(randomblob(12))))) CHECK(json_valid(wire_id)),
 direction INTEGER NOT NULL CHECK(direction IN (0,1)),video_id INTEGER,uuid TEXT,uid INTEGER,
 invalid INTEGER CHECK(invalid IN(0,1)),voted_ms INTEGER,edited_ms INTEGER,version INTEGER,UNIQUE(direction,wire_id)
) STRICT`

type index struct{ sense, name, ddl string }

var indexes = []index{
	{"identity", "vote_identity", "CREATE UNIQUE INDEX vote_identity ON video_votes(direction,ifnull(video_id,0),video_id IS NULL,ifnull(uuid,''),uuid IS NULL)"},
	{"actor", "vote_actor", "CREATE INDEX vote_actor ON video_votes(direction,uuid)"},
	{"video", "vote_video", "CREATE INDEX vote_video ON video_votes(direction,video_id,invalid,uid)"},
}

func Schema() []string {
	out := []string{tableSQL}
	for _, i := range indexes {
		out = append(out, i.ddl)
	}
	return out
}

// Inspect reports the actual index definitions and the two logical vote sets.
// A missing constraint can expose UID-less legacy rows to duplicate ownership.
func (s Reader) Inspect(ctx context.Context) ([]port.Finding, error) {
	r, err := s.DB.Runner(ctx)
	if err != nil {
		return nil, err
	}
	var present bool
	if err = r.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name='video_votes')").Scan(&present); err != nil {
		return nil, err
	}
	var documents, duplicates, excess [2]int64
	if present {
		for direction := range documents {
			if err = r.QueryRowContext(ctx, "SELECT count(*) FROM video_votes WHERE direction=?", direction).Scan(&documents[direction]); err != nil {
				return nil, err
			}
		}
	}
	var out []port.Finding
	for _, i := range indexes {
		var ddl string
		if err = r.QueryRowContext(ctx, "SELECT coalesce((SELECT sql FROM sqlite_schema WHERE type='index' AND tbl_name='video_votes' AND name=?),'')", i.name).Scan(&ddl); err != nil {
			return nil, err
		}
		good := strings.EqualFold(strings.Join(strings.Fields(ddl), " "), i.ddl)
		for direction, d := range []string{"up", "down"} {
			id := "votes." + d + "-" + i.sense
			add := func(class string, n int64) { out = append(out, port.Finding{ID: id, Class: class, Count: n}) }
			add("data.documents", documents[direction])
			if !present {
				add("collection.missing", 1)
			}
			if good {
				add("query.candidate", 1)
			} else {
				add("query.no-full-candidate", 1)
				if ddl == "" {
					add("index.missing-definition", 1)
				} else {
					add("index.incompatible-definition", 1)
				}
			}
			if i.sense != "identity" {
				continue
			}
			if good {
				add("constraint.full-unique", 1)
				add("data.unique-enforced", 1)
				continue
			}
			add("constraint.no-full-unique", 1)
			if present {
				err = r.QueryRowContext(ctx, `SELECT count(*),coalesce(sum(n-1),0) FROM (SELECT count(*) n FROM video_votes WHERE direction=? GROUP BY video_id,uuid HAVING count(*)>1)`, direction).Scan(&duplicates[direction], &excess[direction])
				if err != nil {
					return nil, err
				}
			}
			add("data.scalar-duplicate-groups", duplicates[direction])
			add("data.scalar-excess-documents", excess[direction])
		}
	}
	return out, nil
}
