package sqlite

import (
	"context"
	"database/sql"
	_ "modernc.org/sqlite"
	"path/filepath"
	"testing"
)

type tagHost struct{ db *sql.DB }

func (s tagHost) Runner(context.Context) (Runner, error) { return s.db, nil }
func TestBlockedTagDocumentsKeepFullWireAndUnkeyedMatches(t *testing.T) {
	ctx := t.Context()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "tags.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, stmt := range Schema() {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	_, err = db.Exec(`INSERT INTO video_tags(tag_id,doc_json) VALUES(12,'{"tagId":12,"extra":{"zeta":7,"alpha":null},"_id":9007199254740993}'),(12,'{"tagId":12,"_id":"second"}'),(NULL,'{"_id":"absent"}'),(NULL,'{"tagId":null,"_id":"null"}')`)
	if err != nil {
		t.Fatal(err)
	}
	reader := BlockDocuments{DB: tagHost{db}}

	got, err := reader.BlockTagDocuments(ctx, []int32{12, 99})
	if err != nil || len(got[12]) != 2 || len(got[99]) != 0 {
		t.Fatal(got, err)
	}
	if string(got[12][0]) != `{"_id":9007199254740993,"extra":{"alpha":null,"zeta":7},"tagId":12}` || string(got[12][1]) != `{"_id":"second","tagId":12}` {
		t.Fatalf("expanded wire %s", got[12])
	}
	missing, err := reader.UnkeyedBlockTagDocuments(ctx)
	if err != nil || len(missing) != 2 || string(missing[0]) != `{"_id":"absent"}` || string(missing[1]) != `{"_id":"null","tagId":null}` {
		t.Fatalf("unkeyed %s (%v)", missing, err)
	}
}
