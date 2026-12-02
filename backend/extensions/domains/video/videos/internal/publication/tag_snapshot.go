package publication

type TagName = struct {
	ID                string
	Name              string
	IsDefault         *bool
	IsOriginalTagName *bool
}
type TagLanguage = struct {
	ID      string
	Lang    string
	TagName []TagName
}
type TagSnapshot = struct {
	ID           string
	TagID        int64
	TagNameList  []TagLanguage
	EditDateTime int64
}
type Snapshots interface{ Snapshot(TagSnapshot) TagSnapshot }

type SubmittedName struct {
	ID                string `json:"_id"`
	Name              string `json:"name"`
	IsDefault         *bool  `json:"isDefault"`
	IsOriginalTagName *bool  `json:"isOriginalTagName"`
}
type SubmittedLanguage struct {
	ID    string          `json:"_id"`
	Lang  string          `json:"lang"`
	Names []SubmittedName `json:"tagName"`
}
type SubmittedTag struct {
	ID    string              `json:"_id"`
	TagID *int64              `json:"tagId"`
	Names []SubmittedLanguage `json:"tagNameList"`
}

func (tag SubmittedTag) snapshot(now int64) TagSnapshot {
	snapshot := TagSnapshot{ID: tag.ID, TagID: *tag.TagID, EditDateTime: now}
	for _, lang := range tag.Names {
		language := TagLanguage{ID: lang.ID, Lang: lang.Lang}
		for _, name := range lang.Names {
			language.TagName = append(language.TagName, TagName{ID: name.ID, Name: name.Name, IsDefault: name.IsDefault, IsOriginalTagName: name.IsOriginalTagName})
		}
		snapshot.TagNameList = append(snapshot.TagNameList, language)
	}
	return snapshot
}

func validSnapshot(tag TagSnapshot) bool {
	for _, lang := range tag.TagNameList {
		if lang.Lang == "" {
			return false
		}
		for _, name := range lang.TagName {
			if name.Name == "" || name.IsDefault == nil {
				return false
			}
		}
	}
	return true
}
