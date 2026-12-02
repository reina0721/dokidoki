package publication

import (
	"encoding/json"
	"testing"
)

type snapshotRecorder struct {
	seen     TagSnapshot
	assigned string
}

func (s *snapshotRecorder) Snapshot(value TagSnapshot) TagSnapshot {
	s.seen = value
	if value.ID == "" {
		value.ID = s.assigned
	}
	for i := range value.TagNameList {
		if value.TagNameList[i].ID == "" {
			value.TagNameList[i].ID = s.assigned
		}
		for j := range value.TagNameList[i].TagName {
			if value.TagNameList[i].TagName[j].ID == "" {
				value.TagNameList[i].TagName[j].ID = s.assigned
			}
		}
	}
	return value
}
func TestUploadCopiesSubmittedTagAndPartIdentity(t *testing.T) {
	const known = "00112233445566778899aabb"
	var in Input
	body := `{"videoPart":[{"_id":"00112233445566778899aabb","id":0},{"id":1}],"duration":1,"pushToFeed":false,"ensureOriginal":true,"originalAuthor":"source","originalLink":"url","videoTagList":[{"_id":"00112233445566778899aabb","tagId":99,"tagNameList":[{"lang":"ja","tagName":[{"name":"old","isDefault":false,"isOriginalTagName":false,"_id":"00112233445566778899aabb"},{"name":"new","isDefault":true}]}]}]}`
	if err := json.Unmarshal([]byte(body), &in); err != nil {
		t.Fatal(err)
	}
	snap := &snapshotRecorder{assigned: "ffeeddccbbaa009988776655"}
	const generatedPart = "111122223333444455556666"
	s := Service{Tags: snap, NewPartID: func() string { return generatedPart }}
	doc, ok := s.videoUploadData(in, 70)
	if !ok || *doc.OriginalAuthor != "source" || *doc.OriginalLink != "url" || doc.Now != 70 {
		t.Fatal(doc)
	}
	if snap.seen.ID != known || snap.seen.TagID != 99 || snap.seen.EditDateTime != 70 {
		t.Fatal(snap.seen)
	}
	if doc.Parts[0].ObjectID != known || doc.Parts[1].ObjectID != generatedPart || in.Parts[1].ObjectID != "" {
		t.Fatal(doc.Parts)
	}
	tag := doc.Tags[0]
	lang := tag.TagNameList[0]
	if tag.ID != known || lang.ID != snap.assigned || in.Tags[0].Names[0].ID != "" {
		t.Fatal(tag)
	}
	if lang.TagName[0].ID != known || *lang.TagName[0].IsOriginalTagName || *lang.TagName[0].IsDefault || lang.TagName[1].IsOriginalTagName != nil {
		t.Fatal(lang)
	}
	in.Tags = nil
	doc, ok = s.videoUploadData(in, 70)
	if !ok || doc.Tags == nil || len(doc.Tags) != 0 {
		t.Fatal(doc)
	}
}
