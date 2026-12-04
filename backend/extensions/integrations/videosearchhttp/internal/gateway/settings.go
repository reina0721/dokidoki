package gateway

import (
	"net/url"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
)

type credential struct{ user, password string }
type Settings struct {
	endpoints   []string
	target      string
	read, write credential
}

func Load(s config.Section) (Settings, error) {
	var out Settings
	get := func(k string) string { v, _ := s.Lookup(k); return v }
	raw := get("VIDEO_SEARCH_ENDPOINTS")
	out.target = get("VIDEO_SEARCH_TARGET")
	for _, v := range strings.Split(raw, ",") {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if !strings.Contains(v, "://") {
			v = "https://" + v
		}
		u, err := url.Parse(v)
		if err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http" || u.User != nil || u.Fragment != "" || u.RawQuery != "" {
			return Settings{}, config.InvalidField(s, "VIDEO_SEARCH_ENDPOINTS")
		}
		out.endpoints = append(out.endpoints, strings.TrimRight(u.String(), "/"))
	}
	if out.target == "." || out.target == ".." || strings.ContainsAny(out.target, "/?#") {
		return Settings{}, config.InvalidField(s, "VIDEO_SEARCH_TARGET")
	}
	out.read = credential{get("VIDEO_SEARCH_READ_USER"), get("VIDEO_SEARCH_READ_PASSWORD")}
	out.write = credential{get("VIDEO_SEARCH_WRITE_USER"), get("VIDEO_SEARCH_WRITE_PASSWORD")}
	if out.read == (credential{}) && out.write == (credential{}) {
		out.read = credential{get("VIDEO_SEARCH_SHARED_USER"), get("VIDEO_SEARCH_SHARED_PASSWORD")}
		out.write = out.read
	} else {
		for _, p := range []struct{ key, value string }{{"VIDEO_SEARCH_READ_USER", out.read.user}, {"VIDEO_SEARCH_READ_PASSWORD", out.read.password}, {"VIDEO_SEARCH_WRITE_USER", out.write.user}, {"VIDEO_SEARCH_WRITE_PASSWORD", out.write.password}} {
			if p.value == "" {
				return Settings{}, config.InvalidField(s, p.key)
			}
		}
	}
	return out, nil
}
