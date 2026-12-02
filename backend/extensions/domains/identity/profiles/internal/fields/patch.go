package fields

import (
	"go.mongodb.org/mongo-driver/v2/bson"
	"math"
	"slices"
	"strconv"
	"strings"
)

func fieldSet(v string) []string { return strings.Fields(v) }

var profileStrings = fieldSet("username userNickname avatar userBannerImage signature gender userBirthday userProfileMarkdown")
var reviewStrings = fieldSet("username userNickname avatar userBannerImage signature userBirthday gender")
var platforms = fieldSet("platform.twitter platform.qq platform.wechat platform.bilibili platform.niconico platform.youtube platform.otomad_wiki platform.weibo platform.tieba platform.cloudmusic platform.discord platform.telegram platform.midishow platform.linkedin platform.facebook platform.instagram platform.douyin platform.tiktok platform.pixiv platform.github")
var privacyKeys = fieldSet("privary.birthday privary.age privary.follow privary.fans privary.favorites")

func StringFields(input, output map[string]any, keys []string) bool {
	for _, k := range keys {
		if v, ok := input[k]; ok {
			if v != nil {
				if _, ok = v.(string); !ok {
					return false
				}
			}
			output[k] = v
		}
	}
	return true
}

func BoolFields(input, output map[string]any, keys []string) bool {
	for _, k := range keys {
		v, ok := input[k]
		if !ok {
			continue
		}
		switch v {
		case nil:
			output[k] = nil
		case true, "true", "1", "yes", float64(1):
			output[k] = true
		case false, "false", "0", "no", float64(0):
			output[k] = false
		default:
			return false
		}
	}
	return true
}

// PrepareProfile returns a whitelisted patch, including newly allocated nested objects.
func PrepareProfile(input map[string]any, admin bool) (map[string]any, bool) {
	out := map[string]any{}
	if admin {
		return out, StringFields(input, out, reviewStrings) && BoolFields(input, out, []string{"isUpdatedAfterReview"})
	}
	if !StringFields(input, out, profileStrings) {
		return nil, false
	}
	if raw, ok := input["userWebsite"]; ok {
		if raw == nil {
			out["userWebsite"] = nil
		} else {
			obj, ok := raw.(map[string]any)
			if !ok {
				return nil, false
			}
			site := map[string]any{}
			if !StringFields(obj, site, []string{"websiteName", "websiteUrl"}) {
				return nil, false
			}
			out["userWebsite"] = site
		}
	}
	if !Array(input, out, "label") || !Array(input, out, "userLinkedAccounts") {
		return nil, false
	}
	return out, true
}

func Array(input, output map[string]any, name string) bool {
	raw, present := input[name]
	if !present {
		return true
	}
	if raw == nil {
		output[name] = nil
		return true
	}
	list, ok := raw.([]any)
	if !ok {
		return false
	}
	picked := make([]map[string]any, 0, len(list))
	for _, v := range list {
		item, ok := v.(map[string]any)
		if !ok {
			return false
		}
		dst := map[string]any{}
		switch name {
		case "label":
			if !StringFields(item, dst, []string{"labelName"}) {
				return false
			}
			if id, present := item["id"]; present {
				switch n := id.(type) {
				case float64:
					dst["id"] = n
				case string:
					number, err := strconv.ParseFloat(strings.TrimSpace(n), 64)
					if err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
						return false
					}
					dst["id"] = number
				default:
					return false
				}
			}
		case "userLinkedAccounts", "userLinkedAccountsVisibilitiesSetting":
			id, ok := item["platformId"].(string)
			if !ok || !slices.Contains(platforms, id) {
				return false
			}
			key := "accountUniqueId"
			if name == "userLinkedAccountsVisibilitiesSetting" {
				key = "visibilitiesType"
			}
			if !StringFields(item, dst, []string{"platformId", key}) {
				return false
			}
		case "userPrivaryVisibilitiesSetting":
			id, ok := item["privaryId"].(string)
			if !ok || !slices.Contains(privacyKeys, id) {
				return false
			}
			if !StringFields(item, dst, []string{"privaryId", "visibilitiesType"}) {
				return false
			}
		}
		if id, ok := item["_id"].(string); ok {
			obj, err := bson.ObjectIDFromHex(id)
			if err != nil {
				return false
			}
			dst["_id"] = obj
		}
		picked = append(picked, dst)
	}
	output[name] = picked
	return true
}

func WithIDs(patch map[string]any) map[string]any {
	stored := map[string]any{}
	for k, v := range patch {
		list, ok := v.([]map[string]any)
		if !ok {
			stored[k] = v
			continue
		}
		children := make([]map[string]any, 0, len(list))
		for _, child := range list {
			copy := map[string]any{}
			for k, v := range child {
				copy[k] = v
			}
			if _, ok := copy["_id"]; !ok {
				copy["_id"] = bson.NewObjectID()
			}
			children = append(children, copy)
		}
		stored[k] = children
	}
	return stored
}
