package publication

import (
	"encoding/hex"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
)

// Embedded IDs historically omit the all-zero alias while keeping the numeric part ID.
func embed(row map[string]any, id, path string, aliases *[]string) error {
	b, e := hex.DecodeString(id)
	if e != nil || len(b) != 12 {
		return api.ErrVideoID
	}
	if id != strings.Repeat("0", 24) {
		row["_id"] = strings.ToLower(id)
		*aliases = append(*aliases, path)
	}
	return nil
}
func submission(id, uid int64, actor string, in api.Submission) (map[string]any, []string, error) {
	aliases := []string{""}
	parts := make([]map[string]any, 0, len(in.Parts))
	for i, p := range in.Parts {
		row := map[string]any{"id": p.ID, "videoPartTitle": p.Title, "link": p.Link, "editDateTime": in.Now}
		if err := embed(row, p.WireID, "videoPart."+strconv.Itoa(i), &aliases); err != nil {
			return nil, nil, err
		}
		parts = append(parts, row)
	}
	tags := make([]map[string]any, 0, len(in.Tags))
	for i, t := range in.Tags {
		path := "videoTagList." + strconv.Itoa(i)
		row := map[string]any{"tagId": t.TagID}
		if err := embed(row, t.ID, path, &aliases); err != nil {
			return nil, nil, err
		}
		langs := make([]map[string]any, 0, len(t.TagNameList))
		for j, l := range t.TagNameList {
			langPath := path + ".tagNameList." + strconv.Itoa(j)
			lang := map[string]any{"lang": l.Lang}
			if err := embed(lang, l.ID, langPath, &aliases); err != nil {
				return nil, nil, err
			}
			names := make([]map[string]any, 0, len(l.TagName))
			for n, v := range l.TagName {
				item := map[string]any{"name": v.Name}
				if err := embed(item, v.ID, langPath+".tagName."+strconv.Itoa(n), &aliases); err != nil {
					return nil, nil, err
				}
				if v.IsDefault != nil {
					item["isDefault"] = *v.IsDefault
				}
				if v.IsOriginalTagName != nil {
					item["isOriginalTagName"] = *v.IsOriginalTagName
				}
				names = append(names, item)
			}
			lang["tagName"] = names
			langs = append(langs, lang)
		}
		row["tagNameList"] = langs
		if t.EditDateTime != 0 {
			row["editDateTime"] = t.EditDateTime
		}
		tags = append(tags, row)
	}
	doc := map[string]any{"videoId": id, "uploaderId": uid, "uploaderUUID": actor, "title": in.Title, "videoPart": parts, "image": in.Image, "duration": in.Duration, "description": in.Description, "videoCategory": in.Category, "copyright": in.Copyright, "pushToFeed": in.PushToFeed, "ensureOriginal": in.EnsureOriginal, "videoTagList": tags, "watchedCount": 0, "_publicDetailRevision": 1, "pendingReview": true, "editDateTime": in.Now, "uploadDate": in.Now, "__v": 0}
	if in.OriginalAuthor != nil {
		doc["originalAuthor"] = *in.OriginalAuthor
	}
	if in.OriginalLink != nil {
		doc["originalLink"] = *in.OriginalLink
	}
	return doc, aliases, nil
}
