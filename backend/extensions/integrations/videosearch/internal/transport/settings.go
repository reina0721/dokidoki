package transport

import (
	"context"
	"strings"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
)

type Settings struct {
	Hosts    string
	User     string
	Password string
	Index    string
}

func Load(ctx context.Context, section configport.Section) (Settings, error) {
	if err := ctx.Err(); err != nil {
		return Settings{}, err
	}
	var s Settings
	s.Hosts, _ = section.Lookup("VIDEO_SEARCH_ENDPOINTS")
	s.User, _ = section.Lookup("VIDEO_SEARCH_SHARED_USER")
	s.Password, _ = section.Lookup("VIDEO_SEARCH_SHARED_PASSWORD")
	s.Index, _ = section.Lookup("VIDEO_SEARCH_TARGET")
	return s, ValidateIndex(s.Index)
}

func ValidateIndex(name string) error {
	if strings.ContainsAny(name, `*,/?#\ `) || strings.HasPrefix(name, "_") || name == "." || name == ".." {
		return &configport.FieldError{Field: "VIDEO_SEARCH_TARGET"}
	}
	return nil
}
