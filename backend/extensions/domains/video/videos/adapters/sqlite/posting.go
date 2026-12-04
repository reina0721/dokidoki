package sqlite

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store/sqlite/posting"
)

func RegisterSubject(database Database) (result api.PostingAuthor, err error) {
	return posting.Authors{DB: database}, nil
}
func RegisterPostingSetup(sink SetupSink) error {
	return sink.AddSetup(Setup{ID: "videos-posting-v1", Version: 1, Statements: posting.Schema()})
}
