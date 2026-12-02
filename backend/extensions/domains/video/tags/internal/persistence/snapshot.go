package persistence

import (
	"slices"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type Snapshots struct{}

func snapshotID(id string) string {
	if id != "" {
		return id
	}
	return bson.NewObjectID().Hex()
}

func copyFlag(flag *bool) *bool {
	if flag == nil {
		return nil
	}
	value := *flag
	return &value
}

func (Snapshots) Snapshot(tag api.TagSnapshot) api.TagSnapshot {
	tag.ID = snapshotID(tag.ID)
	tag.TagNameList = slices.Clone(tag.TagNameList)
	for i := range tag.TagNameList {
		lang := &tag.TagNameList[i]
		lang.ID = snapshotID(lang.ID)
		lang.TagName = slices.Clone(lang.TagName)
		for j := range lang.TagName {
			name := &lang.TagName[j]
			name.ID = snapshotID(name.ID)
			name.IsDefault = copyFlag(name.IsDefault)
			name.IsOriginalTagName = copyFlag(name.IsOriginalTagName)
		}
	}
	return tag
}
