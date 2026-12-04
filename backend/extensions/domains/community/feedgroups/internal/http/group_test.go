package httpapi

import (
	"encoding/json"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/api"
)

func TestGroupReceiptProjectsHistoricalFieldsWithoutNumberConversion(t *testing.T) {
	raw := func(text string) json.RawMessage { return json.RawMessage(text) }
	group := api.Group{
		ID: raw("9007199254740993"), Members: raw("[]"), Cover: raw("null"),
		Extra: map[string]json.RawMessage{"_id": raw("1"), "future": raw(`{"pending":true}`)},
	}
	item, err := json.Marshal(presentGroup(&group))
	if err != nil || string(item) != `{"_id":9007199254740993,"customCover":null,"future":{"pending":true},"uuidList":[]}` {
		t.Fatalf("group response %s, %v", item, err)
	}
	if presentGroups(nil) != nil || presentGroups([]api.Group{}) == nil {
		t.Fatal("absent and empty groups merged")
	}
}
