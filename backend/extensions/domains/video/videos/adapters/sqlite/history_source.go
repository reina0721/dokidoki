package sqlite

import (
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store/sqlite/history"
)

type HistorySource interface{ HistoryVideoSourceV1() string }

func BindHistorySource(db Database) (result HistorySource, err error) {
	if db == nil {
		return nil, errors.New("missing video history source")
	}
	return history.Source{}, nil
}
func RegisterHistorySetup(sink SetupSink) error {
	return sink.AddSetup(Setup{ID: "videos-history-v1", Version: 1, Statements: history.Schema()})
}
