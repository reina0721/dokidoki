package httpapi

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publication"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// The wire accepts the driver's historical ObjectID JSON spelling, including embedded IDs from prior searches.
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
	ObjectID *bson.ObjectID `json:"_id"`
	ID       *float64       `json:"id"`
	Title    string         `json:"videoPartTitle"`
	Link     string         `json:"link"`
}
type tagInput struct {
	ID        *bson.ObjectID  `json:"_id"`
	TagID     *int64          `json:"tagId"`
	Languages []languageInput `json:"tagNameList"`
}
type languageInput struct {
	ID    *bson.ObjectID `json:"_id"`
	Lang  string         `json:"lang"`
	Names []nameInput    `json:"tagName"`
}
type nameInput struct {
	Name              string         `json:"name"`
	IsDefault         *bool          `json:"isDefault"`
	IsOriginalTagName *bool          `json:"isOriginalTagName"`
	ID                *bson.ObjectID `json:"_id"`
}

func hexInput(id *bson.ObjectID) string {
	if id == nil {
		return ""
	}
	return id.Hex()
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
