package list

import (
	"context"
	"encoding/json"
	"testing"
)

type tagResults struct{ ids []int32 }

func (r *tagResults) BlockTagDocuments(_ context.Context, ids []int32) (map[int32][]json.RawMessage, error) {
	r.ids = ids
	return map[int32][]json.RawMessage{7: {json.RawMessage(`{"tagId":7,"extra":"a"}`), json.RawMessage(`{"tagId":7,"extra":"b"}`)}}, nil
}
func TestBlockListJoinUsesStoredTagID(t *testing.T) {
	tag := int32(7)
	other := int32(8)
	docs := new(tagResults)
	rows, err := EnrichTags(t.Context(), docs, []Entry{{}, {}, {}}, []*int32{&tag, &other, nil})
	if err != nil || len(docs.ids) != 2 || docs.ids[0] != 7 || docs.ids[1] != 8 || len(rows) != 4 || rows[2].Tag != nil || rows[3].Tag != nil {
		t.Fatal(rows, docs.ids, err)
	}
	first, _ := rows[0].Tag.MarshalJSON()
	second, _ := rows[1].Tag.MarshalJSON()
	if string(first) != `{"tagId":7,"extra":"a"}` || string(second) != `{"tagId":7,"extra":"b"}` {
		t.Fatal(string(first), string(second))
	}
}

func (r *tagResults) UnkeyedBlockTagDocuments(context.Context) ([]json.RawMessage, error) {
	return nil, nil
}
