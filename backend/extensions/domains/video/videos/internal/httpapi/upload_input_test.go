package httpapi

import (
	"encoding/json"
	"testing"
)

func TestUploadDecodesObjectIDsAndOptionalTagFlags(t *testing.T) {
	const known = "00112233445566778899aabb"
	var body uploadInput
	if err := json.Unmarshal([]byte(`{"videoPart":[{"_id":"00112233445566778899aabb","id":0},{"id":1}],"duration":1,"pushToFeed":false,"ensureOriginal":true,"originalAuthor":"source","originalLink":"url","videoTagList":[{"_id":"00112233445566778899aabb","tagId":99,"tagNameList":[{"lang":"ja","tagName":[{"name":"old","isDefault":false,"isOriginalTagName":false,"_id":"00112233445566778899aabb"},{"name":"new","isDefault":true}]}]}]}`), &body); err != nil {
		t.Fatal(err)
	}
	in := body.submission()
	if len(in.Parts) != 2 || in.Parts[0].ObjectID != known || *in.Parts[0].ID != 0 || in.Parts[1].ObjectID != "" || len(in.Tags) != 1 || in.Tags[0].ID != known || *in.Tags[0].TagID != 99 || *in.OriginalAuthor != "source" || *in.OriginalLink != "url" {
		t.Fatal(in)
	}
	names := in.Tags[0].Names[0].Names
	if in.Tags[0].Names[0].Lang != "ja" || len(names) != 2 || names[0].ID != known || names[0].IsOriginalTagName == nil || *names[0].IsOriginalTagName || *names[0].IsDefault || names[1].IsOriginalTagName != nil || !*names[1].IsDefault {
		t.Fatal(names)
	}
}
