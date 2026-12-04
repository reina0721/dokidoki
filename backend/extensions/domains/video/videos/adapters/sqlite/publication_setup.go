package sqlite

import "github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store/sqlite/publication"

func RegisterPublicationSetup(sink SetupSink) error {
	return sink.AddSetup(Setup{ID: "videos-publication-v1", Version: 1, Statements: publication.Schema()})
}
