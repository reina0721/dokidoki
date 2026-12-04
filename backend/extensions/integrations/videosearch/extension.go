package videosearch

import (
	"errors"
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"

	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch/internal/index"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch/internal/transport"
)

func bindIndex(s transport.Settings, client *http.Client, gate dependency.Gate) (*index.Index, error) {
	if client == nil {
		return nil, errors.New("video search HTTP client is not configured")
	}
	return index.NewGated(s.Index, transport.New(s.Hosts, s.User, s.Password, client.Transport), gate), nil
}
