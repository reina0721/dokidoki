package persistence

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publication"
	"go.mongodb.org/mongo-driver/v2/bson"
	"slices"
	"testing"
)

func TestUploadBSONKeepsOrderedEmbeddedIDsAndFlags(t *testing.T) {
	const previous = "00112233445566778899aabb"
	f := false
	sub := publication.Submission{Now: 70, Parts: []publication.Part{{WireID: previous}, {Title: "new"}}, Tags: []publication.TagSnapshot{{ID: previous, TagID: 7, EditDateTime: 70, TagNameList: []publication.TagLanguage{{ID: previous, Lang: "ja", TagName: []publication.TagName{{ID: previous, Name: "old", IsDefault: &f, IsOriginalTagName: &f}, {ID: previous, Name: "two", IsDefault: &f}}}}}}}
	sub.Parts[1].WireID = bson.NewObjectID().Hex()
	doc, err := uploadDocument(sub)
	if err != nil {
		t.Fatal(err)
	}
	data, err := bson.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	raw := bson.Raw(data)
	check := func(doc bson.Raw, want ...string) {
		t.Helper()
		els, err := doc.Elements()
		if err != nil {
			t.Fatal(err)
		}
		var keys []string
		for _, e := range els {
			keys = append(keys, e.Key())
		}
		if !slices.Equal(keys, want) {
			t.Fatal(keys, want)
		}
	}
	parts := raw.Lookup("videoPart").Array()
	first := parts.Index(0).Document()
	check(first, "_id", "id", "videoPartTitle", "link", "editDateTime")
	if first.Lookup("_id").ObjectID().Hex() != previous || parts.Index(1).Document().Lookup("_id").ObjectID().IsZero() || parts.Index(1).Document().Lookup("_id").ObjectID().Hex() != sub.Parts[1].WireID {
		t.Fatal(parts)
	}
	tag := raw.Lookup("videoTagList").Array().Index(0).Document()
	check(tag, "_id", "tagId", "tagNameList", "editDateTime")
	lang := tag.Lookup("tagNameList").Array().Index(0).Document()
	check(lang, "_id", "lang", "tagName")
	names := lang.Lookup("tagName").Array()
	check(names.Index(0).Document(), "_id", "name", "isDefault", "isOriginalTagName")
	check(names.Index(1).Document(), "_id", "name", "isDefault")
	if names.Index(0).Document().Lookup("isOriginalTagName").Boolean() || tag.Lookup("_id").ObjectID().Hex() != previous {
		t.Fatal(tag)
	}
	sub.Parts[0].WireID = "bad"
	if _, err := uploadDocument(sub); err == nil {
		t.Fatal("accepted malformed ObjectID")
	}
}
