package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/internal/source"
	_ "modernc.org/sqlite"
	"path/filepath"
	"testing"
)

type testDB struct{ *sql.DB }

func (d testDB) Runner(context.Context) (Runner, error) { return d.DB, nil }
func TestFeedWindowCountsOrphansBeforeExpandingProfiles(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "feed.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range []string{
		"CREATE TABLE selected_videos(compat_ordinal INTEGER,uploader_uuid TEXT,upload_sort_kind INTEGER,upload_order INTEGER,id_json TEXT,description_json TEXT,duration_json TEXT,edited_json TEXT,image_json TEXT,title_json TEXT,uploaded_json TEXT,uploader_id_json TEXT,video_id_json TEXT,watched_json TEXT)",
		"CREATE TABLE selected_profiles(uuid TEXT,username_json TEXT,nickname_json TEXT)",
		`INSERT INTO selected_profiles VALUES('u','"first"','null'),('u','"duplicate"',NULL)`,
		`INSERT INTO selected_videos(compat_ordinal,uploader_uuid,upload_sort_kind,upload_order,video_id_json,image_json) VALUES(1,'orphan',2,300,'1',NULL),(2,'u',2,10,'9007199254740993','null'),(3,'u',2,70,'3',NULL),(4,'u',2,400,'4',NULL)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	r := Reader{DB: testDB{db}, Names: source.Names{Videos: "selected_videos", Profiles: "selected_profiles"}}
	authors := []string{"u", "orphan", "u"}
	testPage := func(page, size int64, wantIDs ...string) {
		t.Helper()
		p, err := r.Page(t.Context(), authors, page, size)
		if err != nil || p.Count != 4 || len(p.Cards) != len(wantIDs) {
			t.Fatal(page, p, err)
		}
		for i, c := range p.Cards {
			raw, err := c.VideoID.MarshalJSON()
			if err != nil || string(raw) != wantIDs[i] {
				t.Fatal(i, string(raw), err)
			}
			if c.Description != nil {
				t.Fatal("missing field changed")
			}
			if wantIDs[i] == "9007199254740993" {
				raw, err := c.Image.MarshalJSON()
				if string(raw) != "null" || err != nil {
					t.Fatal("explicit null changed", c.Image, err)
				}
			}
		}
	}
	testPage(1, 1)
	testPage(1, 2, "9007199254740993", "9007199254740993")
	testPage(1, 3, "3", "3", "9007199254740993", "9007199254740993")
	testPage(2, 2, "4", "4", "3", "3")
	testPage(4, 4)
	if _, err := db.Exec("UPDATE selected_videos SET title_json='' WHERE compat_ordinal=4"); err != nil {
		t.Fatal(err)
	}
	p, err := r.Page(t.Context(), authors, 4, 1)
	if err != nil || len(p.Cards) != 2 {
		t.Fatal(p, err)
	}
	if _, err := json.Marshal(p.Cards); err == nil {
		t.Fatal("invalid historical field was silently omitted")
	}
}
