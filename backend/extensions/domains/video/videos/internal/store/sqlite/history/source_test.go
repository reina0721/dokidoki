package history

import (
	"database/sql"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store/sqlite/feed"
	_ "modernc.org/sqlite"
	"path/filepath"
	"testing"
)

func TestHistoryProjectionIncludesPendingCardsAndOnlyDeclaredFields(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "videos.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, q := range append(feed.Schema(), Schema()...) {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	_, err = db.Exec(`INSERT INTO videos(kvid,uploader_uuid,pending_review,compat_ordinal,doc_json) VALUES(9,'test',1,9,'{"videoId":9,"uploaderId":7,"title":"draft","unrelated":"sensitive"}'),(10,'test',0,10,'{"videoId":10}')`)
	if err != nil {
		t.Fatal(err)
	}
	var n int
	var title, uid string
	if err := db.QueryRow("SELECT count(*) FROM video_history_v1").Scan(&n); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	if err := db.QueryRow("SELECT title_json,uploader_id_json FROM video_history_v1 WHERE kvid=9").Scan(&title, &uid); err != nil || title != `"draft"` || uid != "7" {
		t.Fatal(title, uid, err)
	}
	for _, field := range []string{"doc_json", "pending_review", "uploader_uuid", "unrelated"} {
		if _, err = db.Exec("SELECT " + field + " FROM video_history_v1"); err == nil {
			t.Fatal("unexpected projection field", field)
		}
	}
}
