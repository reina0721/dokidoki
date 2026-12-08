package maintenance

import (
	"context"
	"errors"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
)

func Retention(st datastore.Store) port.Retention {
	return port.Retention{ID: "videos", Version: 1, Count: func(ctx context.Context, _ time.Time) ([]port.Tally, error) {
		if st == nil {
			return nil, errors.New("videos datastore unavailable")
		}
		var (
			records            int64
			numericID          int64
			operatorPresent    int64
			operatorUIDNumeric int64
			editTimeNumeric    int64
			contentPresent     int64
		)
		err := st.ScanCollection(ctx, "removed-videos", 256, func(batch []datastore.RawDoc) error {
			for _, raw := range batch {
				records++
				if isNumber(raw.Doc["videoId"]) {
					numericID++
				}
				if isNonEmptyString(raw.Doc["_operatorUUID_"]) {
					operatorPresent++
				}
				if isNumber(raw.Doc["_operatorUid_"]) {
					operatorUIDNumeric++
				}
				if isNumber(raw.Doc["editDateTime"]) {
					editTimeNumeric++
				}
				if isNonEmptyString(raw.Doc["title"]) {
					contentPresent++
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		const group = "retention-videos-archive"
		return []port.Tally{
			{Group: group, Class: "records", Count: records},
			{Group: group, Class: "numericId", Count: numericID},
			{Group: group, Class: "operatorPresent", Count: operatorPresent},
			{Group: group, Class: "operatorUidNumeric", Count: operatorUIDNumeric},
			{Group: group, Class: "editTimeNumeric", Count: editTimeNumeric},
			{Group: group, Class: "contentPresent", Count: contentPresent},
		}, nil
	}}
}

func isNumber(v any) bool {
	switch v.(type) {
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64:
		return true
	default:
		return false
	}
}

func isNonEmptyString(v any) bool {
	s, ok := v.(string)
	return ok && s != ""
}
