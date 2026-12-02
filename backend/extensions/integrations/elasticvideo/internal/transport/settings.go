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
	s.Hosts, _ = section.Lookup("ELASTICSEARCH_CLUSTER_HOST")
	s.User, _ = section.Lookup("ELASTICSEARCH_ADMIN_USERNAME")
	s.Password, _ = section.Lookup("ELASTICSEARCH_ADMIN_PASSWORD")
	s.Index, _ = section.Lookup("ELASTICSEARCH_VIDEO_INDEX")
	if strings.ContainsAny(s.Index, `*,/?#\ `) || strings.HasPrefix(s.Index, "_") || s.Index == "." || s.Index == ".." {
		return s, &configport.FieldError{Field: "ELASTICSEARCH_VIDEO_INDEX"}
	}
	return s, nil
}
