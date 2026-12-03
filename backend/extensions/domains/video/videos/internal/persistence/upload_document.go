package persistence

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publication"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func NewPartID() string { return bson.NewObjectID().Hex() }

// P4 encoded embedded IDs using *bson.ObjectID with omitempty.
func embeddedID(hex string) (bson.D, error) {
	id, err := bson.ObjectIDFromHex(hex)
	if err != nil || id.IsZero() {
		return nil, err
	}
	return bson.D{{Key: "_id", Value: id}}, nil
}

func storedNames(names []publication.TagName) (bson.A, error) {
	rows := make(bson.A, 0, len(names))
	for _, name := range names {
		row, err := embeddedID(name.ID)
		if err != nil {
			return nil, err
		}
		row = append(row, bson.E{Key: "name", Value: name.Name})
		if name.IsDefault != nil {
			row = append(row, bson.E{Key: "isDefault", Value: *name.IsDefault})
		}
		if name.IsOriginalTagName != nil {
			row = append(row, bson.E{Key: "isOriginalTagName", Value: *name.IsOriginalTagName})
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func storedTag(tag publication.TagSnapshot) (bson.D, error) {
	doc, err := embeddedID(tag.ID)
	if err != nil {
		return nil, err
	}
	languages := make(bson.A, 0, len(tag.TagNameList))
	for _, language := range tag.TagNameList {
		row, err := embeddedID(language.ID)
		if err != nil {
			return nil, err
		}
		names, err := storedNames(language.TagName)
		if err != nil {
			return nil, err
		}
		row = append(row, bson.E{Key: "lang", Value: language.Lang}, bson.E{Key: "tagName", Value: names})
		languages = append(languages, row)
	}
	doc = append(doc, bson.E{Key: "tagId", Value: tag.TagID}, bson.E{Key: "tagNameList", Value: languages})
	if tag.EditDateTime != 0 {
		doc = append(doc, bson.E{Key: "editDateTime", Value: tag.EditDateTime})
	}
	return doc, nil
}

func uploadDocument(v publication.Submission) (bson.M, error) {
	parts := make(bson.A, 0, len(v.Parts))
	for _, part := range v.Parts {
		doc, err := embeddedID(part.ObjectID)
		if err != nil {
			return nil, err
		}
		doc = append(doc, bson.E{Key: "id", Value: part.ID}, bson.E{Key: "videoPartTitle", Value: part.Title}, bson.E{Key: "link", Value: part.Link}, bson.E{Key: "editDateTime", Value: v.Now})
		parts = append(parts, doc)
	}
	tags := make(bson.A, 0, len(v.Tags))
	for _, tag := range v.Tags {
		doc, err := storedTag(tag)
		if err != nil {
			return nil, err
		}
		tags = append(tags, doc)
	}
	doc := bson.M{"title": v.Title, "videoPart": parts, "image": v.Image, "duration": v.Duration, "description": v.Description, "videoCategory": v.Category, "copyright": v.Copyright, "pushToFeed": v.PushToFeed, "ensureOriginal": v.EnsureOriginal, "videoTagList": tags, "watchedCount": 0, "_publicDetailRevision": int64(1), "pendingReview": true, "editDateTime": v.Now, "uploadDate": v.Now, "__v": 0}
	if v.OriginalAuthor != nil {
		doc["originalAuthor"] = *v.OriginalAuthor
	}
	if v.OriginalLink != nil {
		doc["originalLink"] = *v.OriginalLink
	}
	return doc, nil
}

func (Writer) NewPartID() string { return NewPartID() }
