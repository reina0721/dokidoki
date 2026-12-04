package feed

import (
	"database/sql"
	_ "modernc.org/sqlite"
	"path/filepath"
	"testing"
)

func TestPublicFeedExportTracksApprovalAndHidesPrivateFields(t *testing.T) {
	db, e := sql.Open("sqlite", filepath.Join(t.TempDir(), "video.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	for _, ddl := range Schema() {
		if _, e := db.Exec(ddl); e != nil {
			t.Fatal(e)
		}
	}
	_, e = db.Exec(`INSERT INTO videos(kvid,uploader_uuid,pending_review,compat_ordinal,doc_json) VALUES
 (1,'u',1,10,'{"_id":"one","videoId":1,"title":"review","private":"fixture"}'),
 (2,'u',0,20,'{"_id":"two","videoId":2,"uploadDate":10,"image":null,"private":"fixture"}')`)
	if e != nil {
		t.Fatal(e)
	}
	var id, image string
	var title sql.NullString
	if e := db.QueryRow("SELECT id_json,image_json,title_json FROM video_feed_public_v1").Scan(&id, &image, &title); e != nil || id != `"two"` || image != "null" || title.Valid {
		t.Fatal(id, image, title, e)
	}
	if _, e := db.Exec("SELECT doc_json FROM video_feed_public_v1"); e == nil {
		t.Fatal("public projection exposed original document")
	}
	if _, e := db.Exec("UPDATE videos SET pending_review=0 WHERE kvid=1"); e != nil {
		t.Fatal(e)
	}
	var count int
	if e := db.QueryRow("SELECT count(*) FROM video_feed_public_v1").Scan(&count); e != nil || count != 2 {
		t.Fatal(count, e)
	}
	if _, e := db.Exec(`UPDATE videos SET doc_json=json_set(doc_json,'$.uploadDate','2025-01-01T00:00:00Z'),upload_sort_class=9,upload_sort_value=1735689600000 WHERE kvid=1`); e != nil {
		t.Fatal(e)
	}
	var rank int
	var key int64
	if e := db.QueryRow(`SELECT upload_sort_kind,upload_order FROM video_feed_public_v1 WHERE compat_ordinal=10`).Scan(&rank, &key); e != nil || rank != 9 || key != 1735689600000 {
		t.Fatal("lost original BSON date ordering", rank, key, e)
	}
	if _, e := db.Exec("DELETE FROM videos WHERE kvid=2"); e != nil {
		t.Fatal(e)
	}
	if e := db.QueryRow("SELECT count(*) FROM video_feed_public_v1").Scan(&count); e != nil || count != 1 {
		t.Fatal(count, e)
	}
}
