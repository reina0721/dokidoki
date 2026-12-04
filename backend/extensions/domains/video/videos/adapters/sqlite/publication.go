package sqlite

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	records "github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store/sqlite/publication"
)

func BindRecords(database Database) (result api.Records, err error) {
	return records.Store{DB: database}, nil
}
func BindAuthoritative(database Database) (result api.AuthoritativeIndex, err error) {
	return records.Store{DB: database}, nil
}
