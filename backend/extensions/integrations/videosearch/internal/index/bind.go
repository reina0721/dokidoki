package index

import (
	"errors"
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"

	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch/internal/transport"
)

func Bind(s transport.Settings, client *http.Client, gate dependency.Gate) (*Index, error) {
	if client == nil {
		return nil, errors.New("video search HTTP client is not configured")
	}
	return NewGated(s.Index, transport.New(s.Hosts, s.User, s.Password, client.Transport), gate), nil
}
