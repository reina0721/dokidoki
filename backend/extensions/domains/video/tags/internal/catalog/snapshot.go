package catalog

import (
	"slices"

	"encoding/hex"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
	"io"
)

type Snapshots struct{ Entropy io.Reader }

func (s Snapshots) snapshotID(id string) string {
	if id != "" {
		return id
	}
	var data [12]byte
	if _, err := io.ReadFull(entropy.Reader(s.Entropy), data[:]); err != nil {
		return ""
	}
	return hex.EncodeToString(data[:])
}

func copyFlag(flag *bool) *bool {
	if flag == nil {
		return nil
	}
	value := *flag
	return &value
}

func (s Snapshots) Snapshot(tag api.TagSnapshot) api.TagSnapshot {
	tag.ID = s.snapshotID(tag.ID)
	tag.TagNameList = slices.Clone(tag.TagNameList)
	for i := range tag.TagNameList {
		lang := &tag.TagNameList[i]
		lang.ID = s.snapshotID(lang.ID)
		lang.TagName = slices.Clone(lang.TagName)
		for j := range lang.TagName {
			name := &lang.TagName[j]
			name.ID = s.snapshotID(name.ID)
			name.IsDefault = copyFlag(name.IsDefault)
			name.IsOriginalTagName = copyFlag(name.IsOriginalTagName)
		}
	}
	return tag
}
