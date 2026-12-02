package httpapi

import (
	"encoding/json"
	"net/http"
)

func decodeGroupInput(fields map[string]json.RawMessage, action FeedGroupAction, input *FeedGroupInput, validation DTOValidator) bool {
	read := func(key string, dest any) bool {
		value, exists := fields[key]
		return !exists || json.Unmarshal(value, dest) == nil
	}
	switch action {
	case GroupCreate:
		return read("feedGroupName", &input.Name) && read("withUidList", &input.InitialIDs) && read("withCustomCoverUrl", &input.InitialCover) && input.Valid(action, validation)
	case GroupAdd, GroupRemove:
		return read("feedGroupUuid", &input.ID) && read("uidList", &input.MemberIDs) && input.Valid(action, validation)
	case GroupEdit:
		return read("feedGroupUuid", &input.ID) && read("feedGroupName", &input.Name) && read("feedGroupCustomCoverUrl", &input.Cover) && input.Valid(action, validation)
	default:
		return read("feedGroupUuid", &input.ID) && input.Valid(action, validation)
	}
}

func groupPreflight(codec JSON, action FeedGroupAction, validation DTOValidator) func(http.ResponseWriter, *http.Request) (FeedGroupInput, bool) {
	return func(w http.ResponseWriter, r *http.Request) (FeedGroupInput, bool) {
		var input FeedGroupInput
		if r.Method == http.MethodGet {
			return input, true
		}
		var fields map[string]json.RawMessage
		typed, ok := codec.Decode(w, r, &fields, true)
		if !ok {
			return input, false
		}
		if !typed || !decodeGroupInput(fields, action, &input, validation) {
			message := "失败，参数不合法"
			if action == GroupCreate || action == GroupAdd || action == GroupRemove {
				message += "。"
			}
			action.Reply(message, false).write(r.Context(), w, codec)
			return input, false
		}
		return input, true
	}
}
