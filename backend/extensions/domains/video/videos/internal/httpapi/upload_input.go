package httpapi

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publication"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// The wire accepts the driver's historical ObjectID JSON spelling, including embedded IDs from prior searches.
type uploadInput struct {
	publication.Input
	Parts []partInput `json:"videoPart"`
	Tags  []tagInput  `json:"videoTagList"`
}
type partInput struct {
	publication.Part
	ObjectID *bson.ObjectID `json:"_id"`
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
	publication.SubmittedName
	ID *bson.ObjectID `json:"_id"`
}

func hexInput(id *bson.ObjectID) string {
	if id == nil {
		return ""
	}
	return id.Hex()
}
func (w uploadInput) submission() publication.Input {
	in := w.Input
	for _, p := range w.Parts {
		part := p.Part
		part.ObjectID = hexInput(p.ObjectID)
		in.Parts = append(in.Parts, part)
	}
	for _, t := range w.Tags {
		tag := publication.SubmittedTag{ID: hexInput(t.ID), TagID: t.TagID}
		for _, l := range t.Languages {
			lang := publication.SubmittedLanguage{ID: hexInput(l.ID), Lang: l.Lang}
			for _, n := range l.Names {
				name := n.SubmittedName
				name.ID = hexInput(n.ID)
				lang.Names = append(lang.Names, name)
			}
			tag.Names = append(tag.Names, lang)
		}
		in.Tags = append(in.Tags, tag)
	}
	return in
}
