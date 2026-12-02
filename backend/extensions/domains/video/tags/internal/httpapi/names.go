package httpapi

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// The old HTTP decoder accepted all ObjectID JSON forms recognized by the driver.
type objectID string

func (id *objectID) UnmarshalJSON(raw []byte) error {
	if string(raw) == "null" {
		*id = ""
		return nil
	}
	var parsed bson.ObjectID
	if err := parsed.UnmarshalJSON(raw); err != nil {
		return err
	}
	*id = objectID(parsed.Hex())
	return nil
}

type name struct {
	ID                objectID `json:"_id,omitempty"`
	Name              string   `json:"name" validate:"required"`
	IsDefault         *bool    `json:"isDefault,omitempty"`
	IsOriginalTagName *bool    `json:"isOriginalTagName,omitempty"`
}

type language struct {
	ID      objectID `json:"_id,omitempty"`
	Lang    string   `json:"lang" validate:"required"`
	TagName []name   `json:"tagName" validate:"min=1,dive"`
}

func languages(input []language) []api.TagLanguage {
	var result []api.TagLanguage
	for _, item := range input {
		row := api.TagLanguage{ID: string(item.ID), Lang: item.Lang}
		for _, n := range item.TagName {
			row.TagName = append(row.TagName, api.TagName{ID: string(n.ID), Name: n.Name, IsDefault: n.IsDefault, IsOriginalTagName: n.IsOriginalTagName})
		}
		result = append(result, row)
	}
	return result
}

func renderLanguages(input []api.TagLanguage) []language {
	if input == nil {
		return nil
	}
	result := make([]language, len(input))
	for i, item := range input {
		row := language{ID: objectID(item.ID), Lang: item.Lang}
		if item.TagName != nil {
			row.TagName = make([]name, len(item.TagName))
		}
		for j, n := range item.TagName {
			row.TagName[j] = name{ID: objectID(n.ID), Name: n.Name, IsDefault: n.IsDefault, IsOriginalTagName: n.IsOriginalTagName}
		}
		result[i] = row
	}
	return result
}
