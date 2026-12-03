package api

import (
	"context"
	"encoding/json"
)

type OptionalText struct {
	Present bool
	Value   *string
}
type NewFolder struct {
	Title       string
	Creator, At int64
	Cover, Bio  OptionalText
	Visibility  *float64
}
type Folder struct {
	ID         json.RawMessage
	Revision   json.RawMessage
	Number     json.RawMessage
	Creator    json.RawMessage
	Editors    json.RawMessage
	Title      json.RawMessage
	Bio        json.RawMessage
	Cover      json.RawMessage
	Visibility json.RawMessage
	Opened     json.RawMessage
	Created    json.RawMessage
	Edited     json.RawMessage
}
type Repository interface {
	Save(context.Context, NewFolder) (*Folder, error)
	Folders(context.Context, int64) ([]Folder, error)
}
