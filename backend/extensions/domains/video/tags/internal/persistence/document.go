package persistence

import (
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type Name struct {
	ID                *bson.ObjectID `bson:"_id,omitempty" json:"_id,omitempty"`
	Name              string         `bson:"name" json:"name" validate:"required"`
	IsDefault         *bool          `bson:"isDefault,omitempty" json:"isDefault,omitempty"`
	IsOriginalTagName *bool          `bson:"isOriginalTagName,omitempty" json:"isOriginalTagName,omitempty"`
}
type Language struct {
	ID      *bson.ObjectID `bson:"_id,omitempty" json:"_id,omitempty"`
	Lang    string         `bson:"lang" json:"lang" validate:"required"`
	TagName []Name         `bson:"tagName" json:"tagName" validate:"min=1,dive"`
}
type Document struct {
	ID           *bson.ObjectID `bson:"_id,omitempty" json:"_id,omitempty"`
	TagID        int64          `bson:"tagId" json:"tagId"`
	TagNameList  []Language     `bson:"tagNameList" json:"tagNameList"`
	EditDateTime int64          `bson:"editDateTime,omitempty" json:"editDateTime,omitempty"`
}

func hexID(id *bson.ObjectID) string {
	if id == nil {
		return ""
	}
	return id.Hex()
}

func (d Document) view() api.TagSnapshot {
	tag := api.TagSnapshot{ID: hexID(d.ID), TagID: d.TagID, EditDateTime: d.EditDateTime}
	if d.TagNameList != nil {
		tag.TagNameList = make([]api.TagLanguage, 0, len(d.TagNameList))
	}
	for _, lang := range d.TagNameList {
		language := api.TagLanguage{ID: hexID(lang.ID), Lang: lang.Lang}
		if lang.TagName != nil {
			language.TagName = make([]api.TagName, 0, len(lang.TagName))
		}
		for _, name := range lang.TagName {
			language.TagName = append(language.TagName, api.TagName{ID: hexID(name.ID), Name: name.Name,
				IsDefault: name.IsDefault, IsOriginalTagName: name.IsOriginalTagName})
		}
		tag.TagNameList = append(tag.TagNameList, language)
	}
	return tag
}

func storedTag(tag api.TagSnapshot) (Document, error) {
	id, err := bson.ObjectIDFromHex(tag.ID)
	if err != nil {
		return Document{}, err
	}
	doc := Document{ID: &id, TagID: tag.TagID, EditDateTime: tag.EditDateTime}
	if tag.TagNameList != nil {
		doc.TagNameList = make([]Language, 0, len(tag.TagNameList))
	}
	for _, lang := range tag.TagNameList {
		languageID, err := bson.ObjectIDFromHex(lang.ID)
		if err != nil {
			return Document{}, err
		}
		stored := Language{ID: &languageID, Lang: lang.Lang}
		if lang.TagName != nil {
			stored.TagName = make([]Name, 0, len(lang.TagName))
		}
		for _, n := range lang.TagName {
			if n.IsDefault == nil {
				return Document{}, errors.New("tag name needs default flag")
			}
			nameID, err := bson.ObjectIDFromHex(n.ID)
			if err != nil {
				return Document{}, err
			}
			stored.TagName = append(stored.TagName, Name{ID: &nameID, Name: n.Name, IsDefault: n.IsDefault, IsOriginalTagName: n.IsOriginalTagName})
		}
		doc.TagNameList = append(doc.TagNameList, stored)
	}
	return doc, nil
}
