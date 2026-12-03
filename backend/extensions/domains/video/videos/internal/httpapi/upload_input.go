package httpapi

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publication"
)

// The wire accepts the driver's historical ObjectID JSON spelling, including embedded IDs from prior searches.
type uploadID [12]byte

func (id *uploadID) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		return nil
	}
	var text string
	switch {
	case len(data) >= 2 && data[0] == '"':
		text = string(data[1 : len(data)-1])
		if text == "" {
			return nil
		}
	case len(data) == len(id):
		copy(id[:], data)
		return nil
	default:
		var extended struct {
			ID *string `json:"$oid"`
		}
		if err := json.Unmarshal(data, &extended); err != nil {
			return err
		}
		if extended.ID == nil {
			return errors.New("missing upload ID")
		}
		text = *extended.ID
	}
	if len(text) != 24 {
		return errors.New("invalid upload ID length")
	}
	var value uploadID
	if _, err := hex.Decode(value[:], []byte(text)); err != nil {
		return err
	}
	*id = value
	return nil
}

type uploadInput struct {
	Title          string      `json:"title"`
	Parts          []partInput `json:"videoPart"`
	Image          string      `json:"image"`
	UploaderID     *float64    `json:"uploaderId"`
	Duration       *float64    `json:"duration"`
	Description    string      `json:"description"`
	Category       string      `json:"videoCategory"`
	Copyright      string      `json:"copyright"`
	OriginalAuthor *string     `json:"originalAuthor"`
	OriginalLink   *string     `json:"originalLink"`
	PushToFeed     *bool       `json:"pushToFeed"`
	EnsureOriginal *bool       `json:"ensureOriginal"`
	Tags           []tagInput  `json:"videoTagList"`
}
type partInput struct {
	ObjectID *uploadID `json:"_id"`
	ID       *float64  `json:"id"`
	Title    string    `json:"videoPartTitle"`
	Link     string    `json:"link"`
}
type tagInput struct {
	ID        *uploadID       `json:"_id"`
	TagID     *int64          `json:"tagId"`
	Languages []languageInput `json:"tagNameList"`
}
type languageInput struct {
	ID    *uploadID   `json:"_id"`
	Lang  string      `json:"lang"`
	Names []nameInput `json:"tagName"`
}
type nameInput struct {
	Name              string    `json:"name"`
	IsDefault         *bool     `json:"isDefault"`
	IsOriginalTagName *bool     `json:"isOriginalTagName"`
	ID                *uploadID `json:"_id"`
}

func hexInput(id *uploadID) string {
	if id == nil {
		return ""
	}
	return hex.EncodeToString(id[:])
}
func (w uploadInput) submission() publication.Input {
	in := publication.Input{Title: w.Title, Image: w.Image, UploaderID: w.UploaderID, Duration: w.Duration,
		Description: w.Description, Category: w.Category, Copyright: w.Copyright,
		OriginalAuthor: w.OriginalAuthor, OriginalLink: w.OriginalLink, PushToFeed: w.PushToFeed, EnsureOriginal: w.EnsureOriginal}
	for _, p := range w.Parts {
		part := publication.Part{ObjectID: hexInput(p.ObjectID), ID: p.ID, Title: p.Title, Link: p.Link}
		in.Parts = append(in.Parts, part)
	}
	for _, t := range w.Tags {
		tag := publication.SubmittedTag{ID: hexInput(t.ID), TagID: t.TagID}
		for _, l := range t.Languages {
			lang := publication.SubmittedLanguage{ID: hexInput(l.ID), Lang: l.Lang}
			for _, n := range l.Names {
				name := publication.SubmittedName{ID: hexInput(n.ID), Name: n.Name, IsDefault: n.IsDefault, IsOriginalTagName: n.IsOriginalTagName}
				lang.Names = append(lang.Names, name)
			}
			tag.Names = append(tag.Names, lang)
		}
		in.Tags = append(in.Tags, tag)
	}
	return in
}
